package main

// Loading and watching the map this server's realm plays.
//
// Maps are made in exodustWeb's map editor and live in its database; which
// one each realm plays is chosen in its Options page, under Server (a page of
// its own until 2026-12-11). This server never reads
// that database: it asks exodustWeb over HTTP, once when it starts and then
// every mapCheckEvery, and keeps the map in memory.
//
// Every request carries the key both programs share, so only this server can
// read maps through that address:
//
//	GET {EXODUST_WEB_URL}/internal/realms/{REALM_ID}/world-map
//	X-Game-Server-Key: {GAME_SERVER_API_KEY}
//	If-None-Match: "realm1-map7-rev3"      (from the second request on)
//
// exodustWeb (InternalMapsController; "map" is the map built by
// MapBuilder.cs, BuiltMap.cs, each prefab's "document" PrefabDocument.cs;
// content.go reads them) answers:
//
//	200 + ETag: "realm1-map7-rev3-prefabs0a1b2c3d4e5f6a7b"
//	    {"id":7,"name":"Arena","revision":3,
//	     "map":{"schemaVersion":1,"bounds":{"west":-7.5,"east":7.5,"south":-5,"north":5},
//	            "maxPlayers":100,
//	            "solids":[{"look":"ground","box":[-7.5,2.5,0,5,-0.05,1]},
//	                      {"box":[-7.55,2.55,5,5.05,-11,1001]},
//	                      {"look":"edge","collides":false,"box":[-7.55,2.55,5,5.05,-0.05,1.5]}, ...],
//	            "areas":[{"name":"exit","kind":"goal","shape":"circle","x":5,"y":-2.5,"radius":2}],
//	            "spawns":[{"x":-5,"y":2.5,"z":1,"heading":180}],
//	            "entities":[{"prefab":"garden-chair","x":5,"y":-2.5,"z":0,"heading":180}],
//	            "pieces":[{"prefab":"stone-block","x":-5,"y":2.5,"z":1,"heading":90}]},
//	     "prefabs":[{"name":"character","revision":1,"document":{...}},
//	                {"name":"garden-chair","revision":4,"document":{...}},
//	                {"name":"stone-block","revision":2,"document":{...}}]}
//	    "prefabs" are the ones the map uses: the players' and those of the
//	    entities it places (since plan step 6, 2026-12-05) and of its pieces
//	    (since 2026-12-06).
//	304 when If-None-Match already names the current version: nothing changed,
//	    no body. That is the usual answer, so asking every few seconds is cheap.
//	404 when the realm has no world map.
//
// An ETag is HTTP's version label for a resource: a quoted string that changes
// whenever the resource does. Here it changes when another map is chosen, when
// the same map is saved again (its revision goes up), and when any prefab is
// created, saved or deleted: even one the map doesn't use, since telling
// which ones it uses would cost exodustWeb a read of the whole map on every
// ask. So a new label alone doesn't reload anything: nextMap compares the
// revisions of the map and of the prefabs it uses.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"exodust/server/protocol"
	"exodust/server/sim"
)

const (
	// defaultMaxPlayers is how many players an instance holds when its map
	// doesn't say (maps saved before the setting existed, and the built-in Z).
	defaultMaxPlayers = 100

	// mapCheckEvery is how often the server asks exodustWeb whether the map
	// changed: the longest a change takes to reach the players.
	mapCheckEvery = 5 * time.Second
)

// errNoWorldMap: exodustWeb answered, and the realm has no world map.
// Different from "couldn't ask": that keeps the current map.
var errNoWorldMap = errors.New("exodustWeb has no world map for this realm")

// errNoSuchMap: exodustWeb answered, and has no map with that id (since
// 2026-12-28: maps players travel to, GET /internal/maps/{id}).
var errNoSuchMap = errors.New("exodustWeb has no such map")

// worldMapResponse is exodustWeb's whole answer.
type worldMapResponse struct {
	ID       int           `json:"id"`
	Name     string        `json:"name"`
	Revision int           `json:"revision"`
	Map      *builtMap     `json:"map"` // nil: an exodustWeb from before 2026-12-15, which sent the editor's document
	Prefabs  []prefabEntry `json:"prefabs"`

	// Since 2026-12-28 (plan step 22): the map's kind ("story", "instance",
	// "pvp", "world" or "custom": which copy of it a traveller lands in,
	// realm.go) and the next story map after it (null: none), for scripts
	// that travel to "next-story".
	Kind      string `json:"kind"`
	NextStory *int64 `json:"nextStory"`

	// Since 2026-12-28 (plan step 22, parts 5 to 7): the game maker's stats, effects and items.
	Stats   []gameplayEntry[statDoc]   `json:"stats"`
	Effects []gameplayEntry[effectDoc] `json:"effects"`
	Items   []gameplayEntry[itemDoc]   `json:"items"`
}

// playedMap is a map ready to play: its content (the level, the prefabs, the
// spawn points and the placed entities) and its settings.
type playedMap struct {
	id         int // exodustWeb's id for it; 0 for the built-in Z
	name       string
	revision   int
	prefabs    []string // the revisions of the prefabs it uses, "name@revision", sorted; nil for the built-in Z
	etag       string   // exodustWeb's version label (see the top of this file); "" for the built-in Z
	maxPlayers int      // how many players one instance of it holds
	content    *sim.Content
	brains     []placedBrain   // what drives its NPCs (brains.go); nil for the built-in Z
	mapJSON    json.RawMessage // the welcome's "map", encoded once (protocol.go, encodeMap)
	kind       string          // the map's kind (since 2026-12-28); "": the built-in Z
	nextStory  int64           // the next story map's id; 0: none

	// What players' screens read of the stats and items (since 2026-12-28): the welcome sends
	// them, and the "you" messages name stats, statuses and items by these.
	stats []protocol.StatInfo
	items []protocol.ItemInfo
}

// sameVersion reports whether m and o play the same thing: the same map at
// the same revision, with the same prefabs at the same revisions.
func (m playedMap) sameVersion(o playedMap) bool {
	return m.id == o.id && m.revision == o.revision && slices.Equal(m.prefabs, o.prefabs)
}

// builtInMap is the Tetris Z with the built-in prefabs, played when exodustWeb
// has no map for us.
func builtInMap() playedMap {
	m := playedMap{name: "Z", maxPlayers: defaultMaxPlayers, content: sim.DefaultContent()}
	m.mapJSON, _ = encodeMap(m.name, m.content) // plain numbers and strings: it can't fail (encodeWelcome would retry)
	return m
}

func (m playedMap) builtIn() bool { return m.id == 0 }

// mapSource asks exodustWeb for the world map of one realm.
type mapSource struct {
	baseURL string
	key     string
	realmID int
	client  *http.Client
}

func newMapSource(baseURL, key string, realmID int) mapSource {
	return mapSource{
		baseURL: strings.TrimRight(baseURL, "/"),
		key:     key,
		realmID: realmID,
		client:  &http.Client{Timeout: 10 * time.Second},
	}
}

func (src mapSource) configured() bool { return src.baseURL != "" && src.key != "" }

// load gets the map to start with. If that fails for any reason (not
// configured, exodustWeb down, no world map, a broken map) it says why and
// returns the built-in Z, so the server always starts.
func (src mapSource) load() playedMap {
	if !src.configured() {
		log.Print("map: EXODUST_WEB_URL or GAME_SERVER_API_KEY is not set; playing the built-in Z, and maps chosen in exodustWeb won't be noticed")
		return builtInMap()
	}
	m, _, err := src.fetch("")
	if err != nil {
		log.Printf("map: %v; playing the built-in Z for now (asking again every %s)", err, mapCheckEvery)
		return builtInMap()
	}
	log.Printf("map: realm %d plays %q (id %d, revision %d)", src.realmID, m.name, m.id, m.revision)
	return m
}

// watch asks exodustWeb every mapCheckEvery whether the realm's map changed,
// and when it did, makes the realm swap its open world for the new map. It
// runs for as long as the server does, in its own goroutine. current is the
// map the realm is playing now.
func (src mapSource) watch(r *realm, current playedMap) {
	ticker := time.NewTicker(mapCheckEvery)
	defer ticker.Stop()
	lastProblem := "" // so a long outage is logged once, not every few seconds

	for range ticker.C {
		fetched, unchanged, err := src.fetch(current.etag)
		next, change := nextMap(current, fetched, unchanged, err)
		switch {
		case change:
			log.Printf("map: realm %d switches to %q (id %d, revision %d); everyone reconnects", src.realmID, next.name, next.id, next.revision)
			r.replace(next)
			lastProblem = ""
		case err != nil && err.Error() != lastProblem:
			log.Printf("map: %v; still playing %q", err, current.name)
			lastProblem = err.Error()
		case err == nil:
			lastProblem = ""
		}
		current = next
	}
}

// nextMap decides, after a check, which map the realm plays from now on, and
// whether that means replacing its open world (change). Kept apart from watch
// so the decision can be tested without servers or timers.
func nextMap(current, fetched playedMap, unchanged bool, err error) (next playedMap, change bool) {
	switch {
	case errors.Is(err, errNoWorldMap):
		// exodustWeb says there is no map: play the built-in Z (once).
		if current.builtIn() {
			return current, false
		}
		return builtInMap(), true
	case err != nil, unchanged:
		// Couldn't ask (exodustWeb restarting, network...), or nothing
		// changed: keep playing. An outage must not kick everyone.
		return current, false
	case fetched.sameVersion(current):
		// The same version under a new label (a prefab this map doesn't use
		// changed, say): nothing to reload.
		current.etag, current.nextStory = fetched.etag, fetched.nextStory
		return current, false
	default:
		return fetched, true
	}
}

// fetch asks exodustWeb for the realm's world map. With etag set, exodustWeb
// answers 304 if the map is still that version, and fetch reports unchanged.
// The answer is checked like any input from outside: the right status, the
// right versions, settings in range, solids that sim.NewLevel accepts, and
// prefabs, spawn points and entities that sim.NewContent accepts.
func (src mapSource) fetch(etag string) (m playedMap, unchanged bool, err error) {
	return src.fetchFrom(fmt.Sprintf("/internal/realms/%d/world-map", src.realmID), etag, errNoWorldMap)
}

// fetchMap asks exodustWeb for map id, the same way: a map players travel to
// (since 2026-12-28, realm.go). An unknown id is errNoSuchMap.
func (src mapSource) fetchMap(id int64, etag string) (m playedMap, unchanged bool, err error) {
	return src.fetchFrom(fmt.Sprintf("/internal/maps/%d", id), etag, errNoSuchMap)
}

// fetchFrom asks exodustWeb for the map at path; notFound is the error for
// its 404.
func (src mapSource) fetchFrom(path, etag string, notFound error) (m playedMap, unchanged bool, err error) {
	if !src.configured() {
		return playedMap{}, false, errors.New("EXODUST_WEB_URL or GAME_SERVER_API_KEY is not set")
	}
	req, err := http.NewRequest(http.MethodGet, src.baseURL+path, nil)
	if err != nil {
		return playedMap{}, false, err
	}
	req.Header.Set("X-Game-Server-Key", src.key)
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}

	resp, err := src.client.Do(req)
	if err != nil {
		return playedMap{}, false, fmt.Errorf("asking exodustWeb: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotModified:
		return playedMap{}, true, nil
	case http.StatusNotFound:
		return playedMap{}, false, notFound
	case http.StatusUnauthorized:
		return playedMap{}, false, errors.New("exodustWeb refused the key: GAME_SERVER_API_KEY differs from its GameServer:ApiKey")
	case http.StatusServiceUnavailable:
		return playedMap{}, false, errors.New("exodustWeb has no GameServer:ApiKey configured")
	default:
		return playedMap{}, false, fmt.Errorf("exodustWeb answered %s", resp.Status)
	}

	var answer worldMapResponse
	// A solid is some 60 bytes of JSON (a box; a hull more), and a built map
	// has a few thousand at most, though up to sim.MaxSolids (12 MB); then
	// some 100 bytes per placed entity (1 MB for 10 000) and per piece (5 MB
	// for 50 000). 32 MB is a generous ceiling that stops a broken answer from
	// eating all the memory.
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&answer); err != nil {
		return playedMap{}, false, fmt.Errorf("reading the map: %w", err)
	}
	m, err = answer.toPlayedMap()
	if err != nil {
		return playedMap{}, false, err
	}
	m.etag = resp.Header.Get("ETag")
	return m, false, nil
}

// toPlayedMap checks exodustWeb's answer and builds the map to play.
func (a worldMapResponse) toPlayedMap() (playedMap, error) {
	if a.Map == nil {
		return playedMap{}, fmt.Errorf("map %q came without its built map: exodustWeb is older than this server (before 2026-12-15); update it", a.Name)
	}
	doc := *a.Map
	if doc.SchemaVersion != builtMapSchemaVersion {
		return playedMap{}, fmt.Errorf("map %q is built in version %d; this server reads version %d",
			a.Name, doc.SchemaVersion, builtMapSchemaVersion)
	}

	maxPlayers := defaultMaxPlayers
	if doc.MaxPlayers != nil {
		maxPlayers = *doc.MaxPlayers
	}
	if maxPlayers < 1 || maxPlayers > sim.MaxPlayersPerInstance {
		return playedMap{}, fmt.Errorf("map %q holds %d players; it must hold 1 to %d",
			a.Name, maxPlayers, sim.MaxPlayersPerInstance)
	}

	cfg, err := doc.levelConfig()
	if err != nil {
		return playedMap{}, fmt.Errorf("map %q: %w", a.Name, err)
	}
	level, err := sim.NewLevel(cfg)
	if err != nil {
		return playedMap{}, fmt.Errorf("map %q: %w", a.Name, err)
	}
	spec, err := a.contentSpec(level)
	if err != nil {
		return playedMap{}, fmt.Errorf("map %q: %w", a.Name, err)
	}
	content, err := sim.NewContent(spec)
	if err != nil {
		return playedMap{}, fmt.Errorf("map %q: %w", a.Name, err)
	}
	brains, err := brainsOf(doc, content)
	if err != nil {
		return playedMap{}, fmt.Errorf("map %q: %w", a.Name, err)
	}

	mapJSON, err := encodeMap(a.Name, content)
	if err != nil {
		return playedMap{}, fmt.Errorf("map %q: %w", a.Name, err)
	}

	prefabs := make([]string, 0, len(a.Prefabs))
	for _, p := range a.Prefabs {
		prefabs = append(prefabs, fmt.Sprintf("%s@%d", p.Name, p.Revision))
	}
	slices.Sort(prefabs)
	m := playedMap{
		id:         a.ID,
		name:       a.Name,
		revision:   a.Revision,
		prefabs:    prefabs,
		maxPlayers: maxPlayers,
		content:    content,
		brains:     brains,
		mapJSON:    mapJSON,
		kind:       a.Kind,
	}
	if a.NextStory != nil {
		m.nextStory = *a.NextStory
	}
	for _, s := range content.Stats { // in the content's order (by name): the "you" messages' order
		for _, e := range a.Stats {
			if e.Name == s.Name {
				m.stats = append(m.stats, protocol.StatInfo{Name: e.Name, DisplayName: e.Document.DisplayName, Bar: e.Document.Kind == "bar", Shown: e.Document.Shown})
			}
		}
	}
	for _, it := range content.Items {
		for _, e := range a.Items {
			if e.Name == it.Name {
				info := protocol.ItemInfo{Name: e.Name, DisplayName: e.Document.DisplayName, Rarity: e.Document.Rarity, MaxStack: int(e.Document.MaxStack)}
				if e.Document.Model != nil {
					info.Model = *e.Document.Model
				}
				m.items = append(m.items, info)
			}
		}
	}
	return m, nil
}
