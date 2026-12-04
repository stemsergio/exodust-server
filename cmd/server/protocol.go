package main

// The messages between the browser and this server, as WebSocket text frames.
// The browser's side of the same contract is wwwroot/game/net.js in
// exodustWeb: change both together.
//
// Browser -> server
//
//	first message  the token from exodustWeb, as plain text (see auth.go)
//	then           {"type":"input","up":true,"down":false,"left":false,"right":true}
//	               every time the held arrows change. A missing field means false.
//	               Anything else is ignored: input is a request, never a decision.
//
// Server -> browser
//
//	{"type":"welcome","you":3,"tickRate":30,
//	 "map":{"name":"Arena","cellMm":5000,"floor":["##.",".##"]}}
//	               once, after the token is accepted. "you" is your player number;
//	               "map" is the grid being played, for the browser to draw
//	               (row 0 is the north edge; "#" floor, "." empty).
//	{"type":"snapshot","tick":1234,"chairs":[{"id":3,"x":-1.5,"y":0.25}]}
//	               every tick: every chair, positions in metres; x east, y north
//	               (../../COORDINATES.md).
//
// Closing codes (the WebSocket close frame), besides the standard ones:
//
//	4000           closeReplaced: the same account opened the game in another
//	               tab, and only one tab per player may play. Don't reconnect.
//	4001           closeMapChanged: the realm switched to another map (or a new
//	               version of it). The new one is already running: reconnect.
//	4002           closeFull: the instance has no room. Don't reconnect at once.

import (
	"encoding/json"

	"github.com/coder/websocket"

	"exodust/server/sim"
)

// Closing codes of our own; 4000-4999 are free for each application to define.
const (
	closeReplaced   websocket.StatusCode = 4000 // the same account opened a newer tab
	closeMapChanged websocket.StatusCode = 4001 // the realm's map changed; the browser reconnects
	closeFull       websocket.StatusCode = 4002 // the instance has no room
)

// inputMsg is what the browser sends when its held arrows change. The json
// tags give each field's name in the JSON text.
type inputMsg struct {
	Type  string `json:"type"`
	Up    bool   `json:"up"`
	Down  bool   `json:"down"`
	Left  bool   `json:"left"`
	Right bool   `json:"right"`
}

// keys packs the four booleans into sim's one-byte form, one bit per arrow.
func (m inputMsg) keys() sim.Keys {
	var k sim.Keys
	if m.Up {
		k |= sim.KeyUp
	}
	if m.Down {
		k |= sim.KeyDown
	}
	if m.Left {
		k |= sim.KeyLeft
	}
	if m.Right {
		k |= sim.KeyRight
	}
	return k
}

type welcomeMsg struct {
	Type     string       `json:"type"`
	You      sim.PlayerID `json:"you"`
	TickRate int          `json:"tickRate"`
	Map      mapMsg       `json:"map"`
}

// mapMsg is the map being played, for the browser to draw: the same grid the
// server collides against, so what you see is what stops you.
type mapMsg struct {
	Name   string   `json:"name"`
	CellMM int64    `json:"cellMm"`
	Floor  []string `json:"floor"`
}

type chairMsg struct {
	ID sim.PlayerID `json:"id"`
	X  float64      `json:"x"`
	Y  float64      `json:"y"`
}

type snapshotMsg struct {
	Type   string     `json:"type"`
	Tick   int64      `json:"tick"`
	Chairs []chairMsg `json:"chairs"`
}

// encodeWelcome builds the welcome message for player id, playing map m.
func encodeWelcome(id sim.PlayerID, m playedMap) (string, error) {
	b, err := json.Marshal(welcomeMsg{
		Type:     "welcome",
		You:      id,
		TickRate: sim.TickRate,
		Map:      mapMsg{Name: m.name, CellMM: m.level.CellMM(), Floor: m.level.Rows()},
	})
	return string(b), err
}

// encodeSnapshot builds the message every browser receives after a tick.
func encodeSnapshot(state sim.State) (string, error) {
	msg := snapshotMsg{
		Type:   "snapshot",
		Tick:   state.Counter,
		Chairs: make([]chairMsg, 0, len(state.Chairs)), // empty, not nil: JSON [] rather than null
	}
	for _, c := range state.Chairs {
		msg.Chairs = append(msg.Chairs, chairMsg{ID: c.Player, X: metres(c.X), Y: metres(c.Y)})
	}
	b, err := json.Marshal(msg)
	return string(b), err
}

// metres converts sim's fixed-point numbers to plain decimals for the browser.
// Floats are fine here: this is only for drawing and never goes back into sim.
// It is also exact: a float64 holds every Fixed value below 2^53 as it is.
func metres(f sim.Fixed) float64 {
	return float64(f) / float64(sim.One)
}
