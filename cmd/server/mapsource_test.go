package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

const testKey = "test-key"

// arenaJSON is a world map as exodustWeb sends it. "objects" is a field this
// server doesn't know yet: it must be skipped.
const arenaJSON = `{"id":7,"name":"Arena","revision":3,
	"document":{"schemaVersion":1,"cellSizeMm":5000,"width":3,"depth":2,"floor":["##.",".##"],
	            "maxPlayers":12,"collisions":false,"objects":[]}}`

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

func TestFetchTheWorldMap(t *testing.T) {
	srv := fakeExodustWeb(t, http.StatusOK, `"v3"`, arenaJSON)
	m, unchanged, err := newMapSource(srv.URL+"/", testKey, 1).fetch("") // the trailing slash must not matter
	if err != nil || unchanged {
		t.Fatalf("got unchanged = %v, err = %v", unchanged, err)
	}
	if m.id != 7 || m.name != "Arena" || m.revision != 3 || m.etag != `"v3"` {
		t.Fatalf("got id %d, name %q, revision %d, etag %s", m.id, m.name, m.revision, m.etag)
	}
	if m.maxPlayers != 12 || m.level.Collisions() {
		t.Fatalf("got %d players and collisions %v, want 12 and false", m.maxPlayers, m.level.Collisions())
	}
	if rows := m.level.Rows(); len(rows) != 2 || rows[0] != "##." || m.level.CellMM() != 5000 {
		t.Fatalf("got rows %v with %d mm cells", rows, m.level.CellMM())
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
	// A map saved before maxPlayers and collisions existed.
	srv := fakeExodustWeb(t, http.StatusOK, "", `{"id":1,"name":"Old","revision":1,
		"document":{"schemaVersion":1,"cellSizeMm":5000,"width":1,"depth":1,"floor":["#"]}}`)
	m, _, err := newMapSource(srv.URL, testKey, 1).fetch("")
	if err != nil {
		t.Fatal(err)
	}
	if m.maxPlayers != defaultMaxPlayers || !m.level.Collisions() {
		t.Fatalf("got %d players and collisions %v, want %d and true", m.maxPlayers, m.level.Collisions(), defaultMaxPlayers)
	}
}

func TestFetchRefusesBadAnswers(t *testing.T) {
	doc := func(fields string) string {
		return `{"name":"X","document":{"schemaVersion":1,"cellSizeMm":5000,` + fields + `}}`
	}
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
		{"newer document version", http.StatusOK,
			`{"name":"X","document":{"schemaVersion":2,"cellSizeMm":5000,"width":1,"depth":1,"floor":["#"]}}`, testKey},
		{"size and floor disagree", http.StatusOK, doc(`"width":2,"depth":1,"floor":["#"]`), testKey},
		{"broken grid", http.StatusOK, doc(`"width":1,"depth":1,"floor":["x"]`), testKey},
		{"no seats", http.StatusOK, doc(`"width":1,"depth":1,"floor":["#"],"maxPlayers":0`), testKey},
	}
	for _, tc := range cases {
		srv := fakeExodustWeb(t, tc.status, "", tc.body)
		_, _, err := newMapSource(srv.URL, tc.key, 1).fetch("")
		if err == nil || errors.Is(err, errNoWorldMap) {
			t.Errorf("%s: got %v, want a failed check (not \"no world map\")", tc.name, err)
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
	arena := playedMap{id: 7, name: "Arena", revision: 3, etag: `"v3"`}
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
		{"the same map saved again", arena, playedMap{id: 7, revision: 4}, false, nil, 7, true},
		{"another map chosen", arena, playedMap{id: 8, revision: 1}, false, nil, 8, true},
		{"the same version under a new label", arena, playedMap{id: 7, revision: 3, etag: `"x"`}, false, nil, 7, false},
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
}
