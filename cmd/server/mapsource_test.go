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

// zSolidsJSON is the Z of 5 m cells as exodustWeb's builder builds it (x =
// -7.5..7.5 m, y = -5..5 m; sim's DefaultLevel is the same): a floor slab
// per row, and the eight runs of its edges, endless and not drawn. The kerbs
// the builder adds for drawing are left out.
const zSolidsJSON = `[{"look":"ground","box":[-7.5,2.5,0,5,-0.05,0]},
	{"look":"ground","box":[-2.5,7.5,-5,0,-0.05,0]},
	{"box":[-7.55,2.55,5,5.05,-11,1001]},{"box":[-7.55,-2.5,-0.05,0,-11,1001]},
	{"box":[-7.55,-7.5,0,5,-11,1001]},{"box":[2.5,2.55,0,5,-11,1001]},
	{"box":[2.5,7.55,0,0.05,-11,1001]},{"box":[-2.55,-2.5,-5,0,-11,1001]},
	{"box":[-2.55,7.55,-5.05,-5,-11,1001]},{"box":[7.5,7.55,-5,0,-11,1001]}]`

// zBoundsJSON is the Z's rectangle.
const zBoundsJSON = `{"west":-7.5,"east":7.5,"south":-5,"north":5}`

// arenaJSON is a world map as exodustWeb sends it, built: the Z, one spawn
// point in cell 0,0 facing east, and an invisible garden chair in cell 1,2.
// "objects" and "lights" are fields this server doesn't know: they must be
// skipped.
const arenaJSON = `{"id":7,"name":"Arena","revision":3,
	"map":{"schemaVersion":1,"bounds":` + zBoundsJSON + `,"maxPlayers":12,"solids":` + zSolidsJSON + `,
	       "spawns":[{"x":-5,"y":2.5,"z":0,"heading":90}],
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

// oneCellJSON is a built map of one 5 m cell, x and y from -2.5 to 2.5 m: its
// bounds, its floor and its four edges, and a spawn point in its middle.
const oneCellJSON = `"schemaVersion":1,"bounds":{"west":-2.5,"east":2.5,"south":-2.5,"north":2.5},
	"solids":[{"look":"ground","box":[-2.5,2.5,-2.5,2.5,-0.05,0]},
	          {"box":[-2.55,2.55,2.5,2.55,-11,1001]},{"box":[-2.55,2.55,-2.55,-2.5,-11,1001]},
	          {"box":[-2.55,-2.5,-2.5,2.5,-11,1001]},{"box":[2.5,2.55,-2.5,2.5,-11,1001]}],
	"spawns":[{"x":0,"y":0,"z":0,"heading":180}]`

// mapJSON is a world map of one cell, carrying the players' prefab, with the
// given fields added to its built map. A field it has already (solids,
// spawns) is replaced: in JSON the last one wins.
func mapJSON(fields string) string {
	return `{"id":1,"name":"X","revision":1,"map":{` + oneCellJSON + fields + `},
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
	if b := c.Level.Bounds(); b != (sim.Bounds{WestMM: -7500, EastMM: 7500, SouthMM: -5000, NorthMM: 5000}) || len(c.Level.Drawn()) != 2 {
		t.Fatalf("got bounds %+v and %d solids drawn, want the Z's and its two floors", b, len(c.Level.Drawn()))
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
	if len(c.Placed) != 1 || !reflect.DeepEqual(c.Placed[0], wantChair) {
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
	// A map without a player cap (saved before it existed) or entities: 100
	// players.
	srv := fakeExodustWeb(t, http.StatusOK, "", mapJSON(""))
	m, _, err := newMapSource(srv.URL, testKey, 1).fetch("")
	if err != nil {
		t.Fatal(err)
	}
	if m.maxPlayers != defaultMaxPlayers || len(m.content.Spawns) != 1 || len(m.content.Placed) != 0 {
		t.Fatalf("got %d players, %d spawn points, %d entities; want %d, 1 and 0",
			m.maxPlayers, len(m.content.Spawns), len(m.content.Placed), defaultMaxPlayers)
	}
}

func TestAMapMayHoldTheMostPlayers(t *testing.T) {
	srv := fakeExodustWeb(t, http.StatusOK, "", mapJSON(fmt.Sprintf(`,"maxPlayers":%d`, sim.MaxPlayersPerInstance)))
	m, _, err := newMapSource(srv.URL, testKey, 1).fetch("")
	if err != nil {
		t.Fatal(err)
	}
	if m.maxPlayers != sim.MaxPlayersPerInstance {
		t.Fatalf("got %d players, want %d", m.maxPlayers, sim.MaxPlayersPerInstance)
	}
}

func TestFetchRefusesBadAnswers(t *testing.T) {
	hull := func(corners, faces string) string {
		return `,"solids":[{"look":"ground","box":[-2.5,2.5,-2.5,2.5,-0.05,0]},{"look":"fence","corners":` + corners + `,"faces":` + faces + `}]`
	}
	tetra := `[[0,0,0],[1,0,0],[0,1,0],[0,0,1]]` // a tetrahedron's corners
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
		{"an exodustWeb from before the built map", http.StatusOK,
			`{"name":"X","document":{"schemaVersion":3,"cellSizeMm":5000,"width":1,"depth":1,"floor":["#"]},"prefabs":[` + characterJSON + `]}`, testKey},
		{"a newer built map", http.StatusOK,
			strings.Replace(mapJSON(""), `"schemaVersion":1,"bounds"`, `"schemaVersion":2,"bounds"`, 1), testKey},
		{"no bounds", http.StatusOK,
			strings.Replace(mapJSON(""), `"bounds":{"west":-2.5,"east":2.5,"south":-2.5,"north":2.5},`, "", 1), testKey},
		{"a box of five numbers", http.StatusOK, mapJSON(`,"solids":[{"look":"ground","box":[-2.5,2.5,-2.5,2.5,0]}]`), testKey},
		{"an empty box", http.StatusOK, mapJSON(`,"solids":[{"look":"ground","box":[0,0,-2.5,2.5,-0.05,0]}]`), testKey},
		{"nothing collides", http.StatusOK,
			mapJSON(`,"solids":[{"look":"ground","collides":false,"box":[-2.5,2.5,-2.5,2.5,-0.05,0]}]`), testKey},
		{"a hull of three faces", http.StatusOK, mapJSON(hull(tetra, `[[0,2,1],[0,1,3],[1,2,3]]`)), testKey},
		{"a hull's corner of two numbers", http.StatusOK,
			mapJSON(hull(`[[0,0],[1,0,0],[0,1,0],[0,0,1]]`, `[[0,2,1],[0,1,3],[1,2,3],[2,0,3]]`)), testKey},
		{"a hull turned inside out", http.StatusOK, mapJSON(hull(tetra, `[[0,1,2],[0,3,1],[1,3,2],[2,3,0]]`)), testKey},
		{"an area of no known kind", http.StatusOK,
			mapJSON(`,"areas":[{"name":"a","kind":"lava","shape":"rect","x":0,"y":0,"width":1,"depth":1}]`), testKey},
		{"two areas with one name", http.StatusOK,
			mapJSON(`,"areas":[{"name":"a","kind":"goal","shape":"circle","x":0,"y":0,"radius":1},` +
				`{"name":"a","kind":"goal","shape":"circle","x":1,"y":0,"radius":1}]`), testKey},
		{"no seats", http.StatusOK, mapJSON(`,"maxPlayers":0`), testKey},
		{"too many seats", http.StatusOK, mapJSON(fmt.Sprintf(`,"maxPlayers":%d`, sim.MaxPlayersPerInstance+1)), testKey},
		{"no prefab for the players", http.StatusOK, `{"name":"X","map":{` + oneCellJSON + `},"prefabs":[]}`, testKey},
		{"a newer prefab version", http.StatusOK,
			strings.Replace(mapJSON(""), `"document":{"schemaVersion":1`, `"document":{"schemaVersion":2`, 1), testKey},
		{"a fourth decimal", http.StatusOK, strings.Replace(mapJSON(""), `"radius":0.251`, `"radius":0.2515`, 1), testKey},
		{"an exponent", http.StatusOK, strings.Replace(mapJSON(""), `"mass":60`, `"mass":6e1`, 1), testKey},
		{"a spawn point outside the map", http.StatusOK, mapJSON(`,"spawns":[{"x":3,"y":0,"z":0,"heading":0}]`), testKey},
		{"no spawn point", http.StatusOK, mapJSON(`,"spawns":[]`), testKey},
		{"an entity of a prefab not sent", http.StatusOK,
			mapJSON(`,"entities":[{"prefab":"garden-chair","x":0,"y":0,"z":0,"heading":180}]`), testKey},
		{"a spawn point without a position", http.StatusOK, mapJSON(`,"spawns":[{"heading":0}]`), testKey},
	}
	for _, tc := range cases {
		srv := fakeExodustWeb(t, tc.status, "", tc.body)
		_, _, err := newMapSource(srv.URL, tc.key, 1).fetch("")
		if err == nil || errors.Is(err, errNoWorldMap) {
			t.Errorf("%s: got %v, want a failed check (not \"no world map\")", tc.name, err)
		}
	}
}

// A built map with heights and a hull (since 2026-12-15, ../../MAPS.md): the
// Z with cell 0,1 raised 1 m, its kerb along the north edge, a fence cut along
// a diagonal (a half block, 1 m high), a goal area, a spawn point on the
// raised cell and a chair 0.5 m above it: every height as the builder gives
// it.
func TestFetchABuiltMapWithHeightsAndAHull(t *testing.T) {
	body := `{"id":9,"name":"Steps","revision":1,
		"map":{"schemaVersion":1,"bounds":` + zBoundsJSON + `,
		       "solids":[{"look":"ground","box":[-2.5,2.5,0,5,-0.05,1]},
		                 {"look":"edge","collides":false,"box":[-7.55,2.55,5,5.05,-0.05,0.5]},
		                 {"look":"fence","corners":[[5,-4,-0.05],[5,-2,-0.05],[3,-2,-0.05],[5,-4,1],[5,-2,1],[3,-2,1]],
		                  "faces":[[0,2,1],[3,4,5],[0,1,4,3],[1,2,5,4],[2,0,3,5]]},` + `
		                 ` + strings.TrimSuffix(strings.TrimPrefix(zSolidsJSON, "["), "]") + `],
		       "areas":[{"name":"exit","kind":"goal","shape":"circle","x":5,"y":-2.5,"radius":2}],
		       "spawns":[{"x":0,"y":2.5,"z":1,"heading":90}],
		       "entities":[{"prefab":"garden-chair","x":1,"y":2.5,"z":1.5,"heading":180}]},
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
	// The welcome carries the bounds and the solids browsers draw, in mm; the
	// endless walls, which only collide, stay here.
	welcome := string(m.mapJSON)
	for _, want := range []string{
		`"bounds":[-7500,7500,-5000,5000]`,
		`{"look":"ground","box":[-2500,2500,0,5000,-50,1000]}`,
		`{"look":"edge","box":[-7550,2550,5000,5050,-50,500]}`,
		`"corners":[[5000,-4000,-50],[5000,-2000,-50],[3000,-2000,-50],`,
		`"faces":[[0,2,1],[3,4,5],[0,1,4,3],[1,2,5,4],[2,0,3,5]]`,
	} {
		if !strings.Contains(welcome, want) {
			t.Errorf("the welcome's map %s lacks %s", welcome, want)
		}
	}
	if strings.Contains(welcome, "1001000") {
		t.Errorf("the welcome's map %s carries the endless walls", welcome)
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
