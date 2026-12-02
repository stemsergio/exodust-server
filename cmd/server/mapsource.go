package main

// Loading the map this server plays.
//
// Maps are made in exodustWeb's map editor and live in its database. This
// server never reads that database: it asks exodustWeb for the active map over
// HTTP, once, when it starts, and keeps it in memory. To play another map,
// activate it in the editor and restart this server.
//
// The request carries the key both programs share, so only this server can
// read maps through that address:
//
//	GET {EXODUST_WEB_URL}/internal/maps/active
//	X-Game-Server-Key: {GAME_SERVER_API_KEY}
//
// The answer (exodustWeb: InternalMapsController; "document" is MapDocument.cs):
//
//	{"id":1,"name":"Arena","revision":4,
//	 "document":{"schemaVersion":1,"cellSizeMm":5000,"width":3,"depth":2,"floor":["##.",".##"]}}

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"exodust/server/sim"
)

// supportedSchemaVersion is the map document version this server understands.
// A newer one means exodustWeb changed the format: update this file first.
const supportedSchemaVersion = 1

// mapDocument mirrors MapDocument.cs in exodustWeb. Fields this server does not
// use yet (objects, conditions...) are simply skipped by the JSON decoder.
type mapDocument struct {
	SchemaVersion int      `json:"schemaVersion"`
	CellSizeMM    int64    `json:"cellSizeMm"`
	Width         int      `json:"width"`
	Depth         int      `json:"depth"`
	Floor         []string `json:"floor"`
}

// activeMapResponse is exodustWeb's whole answer.
type activeMapResponse struct {
	ID       int         `json:"id"`
	Name     string      `json:"name"`
	Revision int         `json:"revision"`
	Document mapDocument `json:"document"`
}

// playedMap is the map this server plays.
type playedMap struct {
	id       int // exodustWeb's id for it; 0 for the built-in map
	name     string
	revision int
	level    *sim.Level
}

// loadMap asks exodustWeb for the active map. If that fails for any reason
// (not configured, exodustWeb down, no active map, a broken map) it logs why
// and falls back to the built-in Z, so the server always starts.
func loadMap() playedMap {
	m, err := fetchActiveMap(os.Getenv("EXODUST_WEB_URL"), os.Getenv("GAME_SERVER_API_KEY"))
	if err != nil {
		log.Printf("map: %v; playing the built-in Z instead", err)
		return playedMap{name: "Z", level: sim.DefaultLevel()}
	}
	log.Printf("map: playing %q (id %d, revision %d)", m.name, m.id, m.revision)
	return m
}

// fetchActiveMap does the request and checks the answer like any input from
// outside: the right status, the right version, a grid that NewLevel accepts.
func fetchActiveMap(baseURL, key string) (playedMap, error) {
	if baseURL == "" || key == "" {
		return playedMap{}, errors.New("EXODUST_WEB_URL or GAME_SERVER_API_KEY is not set")
	}
	req, err := http.NewRequest(http.MethodGet, strings.TrimRight(baseURL, "/")+"/internal/maps/active", nil)
	if err != nil {
		return playedMap{}, err
	}
	req.Header.Set("X-Game-Server-Key", key)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return playedMap{}, fmt.Errorf("asking exodustWeb: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return playedMap{}, errors.New("exodustWeb has no active map")
	case http.StatusUnauthorized:
		return playedMap{}, errors.New("exodustWeb refused the key: GAME_SERVER_API_KEY differs from its GameServer:ApiKey")
	case http.StatusServiceUnavailable:
		return playedMap{}, errors.New("exodustWeb has no GameServer:ApiKey configured")
	default:
		return playedMap{}, fmt.Errorf("exodustWeb answered %s", resp.Status)
	}

	var answer activeMapResponse
	// A 1 km map is about 40 KB of JSON; 16 MB is a generous ceiling that
	// stops a broken answer from eating all the memory.
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&answer); err != nil {
		return playedMap{}, fmt.Errorf("reading the map: %w", err)
	}

	doc := answer.Document
	if doc.SchemaVersion != supportedSchemaVersion {
		return playedMap{}, fmt.Errorf("map %q has document version %d; this server reads version %d",
			answer.Name, doc.SchemaVersion, supportedSchemaVersion)
	}
	if len(doc.Floor) != doc.Depth || len(doc.Floor) == 0 || len(doc.Floor[0]) != doc.Width {
		return playedMap{}, fmt.Errorf("map %q says it is %d x %d cells, but its floor isn't", answer.Name, doc.Width, doc.Depth)
	}
	level, err := sim.NewLevel(doc.Floor, doc.CellSizeMM)
	if err != nil {
		return playedMap{}, fmt.Errorf("map %q: %w", answer.Name, err)
	}
	return playedMap{id: answer.ID, name: answer.Name, revision: answer.Revision, level: level}, nil
}
