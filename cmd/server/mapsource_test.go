package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"exodust/server/physics"
	"exodust/server/sim"
)

const testKey = "test-key"

// The two prefabs exodustWeb seeds (Data/DbInitializer.cs), as its answer
// carries them: the same ones the server has built in.
const (
	characterJSON = `{"name":"character","revision":1,"document":{"schemaVersion":1,
		"body":{"mode":"dynamic","mass":60,"gravity":true},
		"collider":{"shape":"capsule","radius":0.251,"height":0.522,"layer":"character",
		            "collidesWith":["character","npc","prop","projectile","zone"],
		            "friction":0,"restitution":0,"active":true,"zone":false},
		"control":{},
		"visual":{"model":"keshin-chibi","visible":true},
		"mover":{"speed":2,"acceleration":15,"deceleration":20,"airControl":0.3,"turnRate":720,
		         "jumpHeight":1,"jumpSpread":0.05,"jumpTilt":5,"airAim":60,"jumpBuffer":0.2,
		         "landing":"dynamic","landingTime":0.1,"landingGrip":0.2,"braceDecel":60}}}`
	gardenChairJSON = `{"name":"garden-chair","revision":4,"document":{"schemaVersion":1,
		"body":{"mode":"static","gravity":false},
		"collider":{"shape":"box","west":-0.288,"east":0.288,"south":-0.24,"north":0.363,"bottom":0,"top":0.992,
		            "layer":"prop","collidesWith":["character","npc","prop","projectile"],
		            "friction":0.5,"restitution":0,"active":true,"zone":false},
		"visual":{"model":"garden-chair","visible":true}}}`
)

// arenaJSON is a world map as exodustWeb sends it: the Z with 5 m cells
// (x = -7.5..7.5 m, y = -5..5 m), one spawn point in cell 0,0 facing east, and
// an invisible garden chair in cell 1,2. "objects" and "lights" are fields
// this server doesn't know: they must be skipped.
const arenaJSON = `{"id":7,"name":"Arena","revision":3,
	"document":{"schemaVersion":2,"cellSizeMm":5000,"width":3,"depth":2,"floor":["##.",".##"],"maxPlayers":12,
	            "spawns":[{"x":-5,"y":2.5,"heading":90}],
	            "entities":[{"prefab":"garden-chair","x":5,"y":-2.5,"z":0,"heading":180,"overrides":{"visible":false},"lights":[]}],
	            "objects":[]},
	"prefabs":[` + characterJSON + `,` + gardenChairJSON + `]}`

// fakeExodustWeb starts a local HTTP server that answers like exodustWeb's
// InternalMapsController for realm 1: it checks the key and, when etag is
// set, answers 304 to a request that already names it.
func fakeExodustWeb(t *testing.T, status int, etag, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/realms/1/world-map" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("X-Game-Server-Key") != testKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if etag != "" {
			w.Header().Set("ETag", etag)
			if r.Header.Get("If-None-Match") == etag {
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// mapJSON is a world map with the given document fields after the version
// and the cell size, carrying the players' prefab.
func mapJSON(fields string) string {
	return `{"id":1,"name":"X","revision":1,"document":{"schemaVersion":2,"cellSizeMm":5000,` + fields + `},
		"prefabs":[` + characterJSON + `]}`
}

func TestFetchTheWorldMap(t *testing.T) {
	srv := fakeExodustWeb(t, http.StatusOK, `"v3"`, arenaJSON)
	m, unchanged, err := newMapSource(srv.URL+"/", testKey, 1).fetch("") // the trailing slash must not matter
	if err != nil || unchanged {
		t.Fatalf("got unchanged = %v, err = %v", unchanged, err)
	}
	if m.id != 7 || m.name != "Arena" || m.revision != 3 || m.etag != `"v3"` || m.maxPlayers != 12 {
		t.Fatalf("got id %d, name %q, revision %d, etag %s, %d players", m.id, m.name, m.revision, m.etag, m.maxPlayers)
	}
	if want := []string{"character@1", "garden-chair@4"}; !reflect.DeepEqual(m.prefabs, want) {
		t.Fatalf("got prefab versions %v, want %v", m.prefabs, want)
	}
	c := m.content
	if rows := c.Level.Rows(); len(rows) != 2 || rows[0] != "##." || c.Level.CellMM() != 5000 {
		t.Fatalf("got rows %v with %d mm cells", rows, c.Level.CellMM())
	}
	wantSpawn := sim.Spawn{Pos: physics.Vec3{X: physics.FromMM(-5000), Y: physics.FromMM(2500)}, Heading: physics.QuarterTurn}
	if len(c.Spawns) != 1 || c.Spawns[0] != wantSpawn {
		t.Fatalf("got spawn points %+v, want only %+v", c.Spawns, wantSpawn)
	}
	wantChair := sim.Placement{
		Prefab:  2, // garden-chair, after character
		Pos:     physics.Vec3{X: physics.FromMM(5000), Y: physics.FromMM(-2500)},
		Heading: physics.HalfTurn,
		Visible: sim.Off,
	}
	if len(c.Placed) != 1 || c.Placed[0] != wantChair {
		t.Fatalf("got placed entities %+v, want only %+v", c.Placed, wantChair)
	}
}

func TestTheSeededPrefabsAreTheBuiltInOnes(t *testing.T) {
	// exodustWeb seeds the prefabs the server has built in. Read from its
	// JSON, they must give exactly the same prefabs.
	srv := fakeExodustWeb(t, http.StatusOK, "", arenaJSON)
	m, _, err := newMapSource(srv.URL, testKey, 1).fetch("")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := m.content.Prefabs, sim.DefaultContent().Prefabs; !reflect.DeepEqual(got, want) {
		t.Fatalf("the seeded prefabs read as\n%+v\nwant the built-in\n%+v", got, want)
	}
}

func TestFetchTheSameVersionIsUnchanged(t *testing.T) {
	srv := fakeExodustWeb(t, http.StatusOK, `"v3"`, arenaJSON)
	_, unchanged, err := newMapSource(srv.URL, testKey, 1).fetch(`"v3"`)
	if err != nil || !unchanged {
		t.Fatalf("got unchanged = %v, err = %v; want unchanged", unchanged, err)
	}
}

func TestFetchWhenTheRealmHasNoMap(t *testing.T) {
	srv := fakeExodustWeb(t, http.StatusNotFound, "", "")
	if _, _, err := newMapSource(srv.URL, testKey, 1).fetch(""); !errors.Is(err, errNoWorldMap) {
		t.Fatalf("got %v, want errNoWorldMap", err)
	}
}

func TestMissingSettingsTakeTheirDefaults(t *testing.T) {
	// A map without a player cap (saved before it existed), spawn points or
	// entities: 100 players, appearing in the middle of the floor cells.
	srv := fakeExodustWeb(t, http.StatusOK, "", mapJSON(`"width":2,"depth":1,"floor":["##"]`))
	m, _, err := newMapSource(srv.URL, testKey, 1).fetch("")
	if err != nil {
		t.Fatal(err)
	}
	if m.maxPlayers != defaultMaxPlayers || len(m.content.Spawns) != 2 || len(m.content.Placed) != 0 {
		t.Fatalf("got %d players, %d spawn points, %d entities; want %d, 2 and 0",
			m.maxPlayers, len(m.content.Spawns), len(m.content.Placed), defaultMaxPlayers)
	}
}

func TestAMapMayHoldTheMostPlayers(t *testing.T) {
	srv := fakeExodustWeb(t, http.StatusOK, "", mapJSON(fmt.Sprintf(`"width":1,"depth":1,"floor":["#"],"maxPlayers":%d`,
		sim.MaxPlayersPerInstance)))
	m, _, err := newMapSource(srv.URL, testKey, 1).fetch("")
	if err != nil {
		t.Fatal(err)
	}
	if m.maxPlayers != sim.MaxPlayersPerInstance {
		t.Fatalf("got %d players, want %d", m.maxPlayers, sim.MaxPlayersPerInstance)
	}
}

func TestFetchRefusesBadAnswers(t *testing.T) {
	oneCell := `"width":1,"depth":1,"floor":["#"]`
	cases := []struct {
		name   string
		status int
		body   string
		key    string
	}{
		{"wrong key", http.StatusOK, "{}", "not-the-key"},
		{"key not configured", http.StatusServiceUnavailable, "", testKey},
		{"server error", http.StatusInternalServerError, "", testKey},
		{"not JSON", http.StatusOK, "<html>", testKey},
		{"older document version", http.StatusOK,
			`{"name":"X","document":{"schemaVersion":1,"cellSizeMm":5000,"width":1,"depth":1,"floor":["#"]},"prefabs":[` + characterJSON + `]}`, testKey},
		{"newer document version", http.StatusOK,
			`{"name":"X","document":{"schemaVersion":4,"cellSizeMm":5000,"width":1,"depth":1,"floor":["#"]},"prefabs":[` + characterJSON + `]}`, testKey},
		{"a level that isn't one", http.StatusOK, mapJSON(oneCell + `,"levels":["?"]`), testKey},
		{"levels of another size", http.StatusOK, mapJSON(oneCell + `,"levels":["00"]`), testKey},
		{"a half cell, not played yet", http.StatusOK, mapJSON(`"width":1,"depth":1,"floor":["7"]`), testKey},
		{"a wall off the corners", http.StatusOK,
			mapJSON(oneCell + `,"walls":[{"x1":-2.5,"y1":1,"x2":2.5,"y2":1,"height":1}]`), testKey},
		{"a diagonal wall", http.StatusOK,
			mapJSON(oneCell + `,"walls":[{"x1":-2.5,"y1":2.5,"x2":2.5,"y2":-2.5,"height":1}]`), testKey},
		{"a wall without a height", http.StatusOK,
			mapJSON(oneCell + `,"walls":[{"x1":-2.5,"y1":2.5,"x2":2.5,"y2":2.5}]`), testKey},
		{"an area of no known kind", http.StatusOK,
			mapJSON(oneCell + `,"areas":[{"name":"a","kind":"lava","shape":"rect","x":0,"y":0,"width":1,"depth":1}]`), testKey},
		{"two areas with one name", http.StatusOK,
			mapJSON(oneCell + `,"areas":[{"name":"a","kind":"goal","shape":"circle","x":0,"y":0,"radius":1},` +
				`{"name":"a","kind":"goal","shape":"circle","x":1,"y":0,"radius":1}]`), testKey},
		{"size and floor disagree", http.StatusOK, mapJSON(`"width":2,"depth":1,"floor":["#"]`), testKey},
		{"broken grid", http.StatusOK, mapJSON(`"width":1,"depth":1,"floor":["x"]`), testKey},
		{"no seats", http.StatusOK, mapJSON(oneCell + `,"maxPlayers":0`), testKey},
		{"too many seats", http.StatusOK,
			mapJSON(fmt.Sprintf(oneCell+`,"maxPlayers":%d`, sim.MaxPlayersPerInstance+1)), testKey},
		{"no prefab for the players", http.StatusOK,
			`{"name":"X","document":{"schemaVersion":2,"cellSizeMm":5000,"width":1,"depth":1,"floor":["#"]},"prefabs":[]}`, testKey},
		{"a newer prefab version", http.StatusOK,
			strings.Replace(mapJSON(oneCell), `"schemaVersion":1`, `"schemaVersion":2`, 1), testKey},
		{"a fourth decimal", http.StatusOK, strings.Replace(mapJSON(oneCell), `"radius":0.251`, `"radius":0.2515`, 1), testKey},
		{"an exponent", http.StatusOK, strings.Replace(mapJSON(oneCell), `"mass":60`, `"mass":6e1`, 1), testKey},
		{"a spawn point over the void", http.StatusOK,
			mapJSON(`"width":2,"depth":1,"floor":["#."],"spawns":[{"x":2.5,"y":0,"heading":0}]`), testKey},
		{"an entity of a prefab not sent", http.StatusOK,
			mapJSON(oneCell + `,"entities":[{"prefab":"garden-chair","x":0,"y":0,"z":0,"heading":180}]`), testKey},
		{"a spawn point without a position", http.StatusOK, mapJSON(oneCell + `,"spawns":[{"heading":0}]`), testKey},
	}
	for _, tc := range cases {
		srv := fakeExodustWeb(t, tc.status, "", tc.body)
		_, _, err := newMapSource(srv.URL, tc.key, 1).fetch("")
		if err == nil || errors.Is(err, errNoWorldMap) {
			t.Errorf("%s: got %v, want a failed check (not \"no world map\")", tc.name, err)
		}
	}
}

// A version 3 map (2026-12-11, ../../MAPS.md): the Z with cell 0,1 raised 1 m
// (level 4), a 1.5 m wall run along y = 0 under cell 0,0, an endless one along
// x = 2.5 between cells 0,1 and 0,2, a goal area, a spawn point on the raised
// cell and a chair on it 0.5 m up: both stand on its floor.
func TestFetchAVersion3Map(t *testing.T) {
	body := `{"id":9,"name":"Steps","revision":1,
		"document":{"schemaVersion":3,"cellSizeMm":5000,"width":3,"depth":2,"floor":["##.",".##"],
		            "levels":["040","000"],
		            "walls":[{"x1":-7.5,"y1":0,"x2":-2.5,"y2":0,"height":1.5},
		                     {"x1":2.5,"y1":5,"x2":2.5,"y2":0,"endless":true}],
		            "areas":[{"name":"exit","kind":"goal","shape":"circle","x":5,"y":-2.5,"radius":2}],
		            "spawns":[{"x":0,"y":2.5,"heading":90}],
		            "entities":[{"prefab":"garden-chair","x":1,"y":2.5,"z":0.5,"heading":180}]},
		"prefabs":[` + characterJSON + `,` + gardenChairJSON + `]}`
	srv := fakeExodustWeb(t, http.StatusOK, "", body)
	m, _, err := newMapSource(srv.URL, testKey, 1).fetch("")
	if err != nil {
		t.Fatal(err)
	}
	c := m.content
	if got := c.Spawns[0].Pos.Z; got != physics.FromMM(1000) {
		t.Errorf("the spawn point on the raised cell stands at %d raw, want its floor at 1 m", got)
	}
	if got := c.Placed[0].Pos.Z; got != physics.FromMM(1500) {
		t.Errorf("the chair 0.5 m above the raised cell is at %d raw, want 1.5 m", got)
	}
	if len(c.Areas) != 1 || c.Areas[0].Name != "exit" || c.Areas[0].Kind != sim.AreaGoal || !c.Areas[0].Circle {
		t.Errorf("got areas %+v, want the goal circle \"exit\"", c.Areas)
	}
	// The welcome carries the levels and the wall runs, for drawing.
	welcome := string(m.mapJSON)
	for _, want := range []string{`"levels":["040","000"]`, `"walls":[[-7500,0,-2500,0,1500],[2500,5000,2500,0,0]]`} {
		if !strings.Contains(welcome, want) {
			t.Errorf("the welcome's map %s lacks %s", welcome, want)
		}
	}
}

func TestFetchNeedsItsSettings(t *testing.T) {
	if _, _, err := newMapSource("", testKey, 1).fetch(""); err == nil {
		t.Error("no URL: got a map, want an error")
	}
	if _, _, err := newMapSource("http://localhost", "", 1).fetch(""); err == nil {
		t.Error("no key: got a map, want an error")
	}
}

func TestNextMap(t *testing.T) {
	z := builtInMap()
	arena := playedMap{id: 7, name: "Arena", revision: 3, prefabs: []string{"character@1", "garden-chair@4"}, etag: `"v3"`}
	withPrefabs := func(rev int, prefabs ...string) playedMap {
		return playedMap{id: 7, revision: rev, prefabs: prefabs, etag: `"new"`}
	}
	failure := errors.New("connection refused")
	cases := []struct {
		name       string
		current    playedMap
		fetched    playedMap
		unchanged  bool
		err        error
		wantID     int // the map to play next
		wantChange bool
	}{
		{"nothing changed (304)", arena, playedMap{}, true, nil, 7, false},
		{"the same map saved again", arena, withPrefabs(4, "character@1", "garden-chair@4"), false, nil, 7, true},
		{"another map chosen", arena, playedMap{id: 8, revision: 1}, false, nil, 8, true},
		{"a prefab it uses saved again", arena, withPrefabs(3, "character@1", "garden-chair@5"), false, nil, 7, true},
		{"a prefab it uses no more", arena, withPrefabs(3, "character@1"), false, nil, 7, true},
		{"the same version under a new label (another prefab changed)", arena,
			withPrefabs(3, "character@1", "garden-chair@4"), false, nil, 7, false},
		{"the world map was taken away", arena, playedMap{}, false, errNoWorldMap, 0, true},
		{"still no world map", z, playedMap{}, false, errNoWorldMap, 0, false},
		{"exodustWeb down: keep playing", arena, playedMap{}, false, failure, 7, false},
		{"first real map after the built-in Z", z, arena, false, nil, 7, true},
	}
	for _, tc := range cases {
		next, change := nextMap(tc.current, tc.fetched, tc.unchanged, tc.err)
		if next.id != tc.wantID || change != tc.wantChange {
			t.Errorf("%s: got map %d, change %v; want map %d, change %v", tc.name, next.id, change, tc.wantID, tc.wantChange)
		}
	}
	// Under a new label, the label is the new one: asking with the old one
	// would get the whole map again every time.
	if next, _ := nextMap(arena, withPrefabs(3, "character@1", "garden-chair@4"), false, nil); next.etag != `"new"` {
		t.Errorf("kept the label %s, want the new one", next.etag)
	}
}
