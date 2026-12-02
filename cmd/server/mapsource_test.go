package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

const testKey = "test-key"

// fakeExodustWeb starts a local HTTP server that answers like exodustWeb's
// InternalMapsController: it checks the key, then sends status and body.
func fakeExodustWeb(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/maps/active" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("X-Game-Server-Key") != testKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchActiveMap(t *testing.T) {
	// "objects" is a field this server doesn't know yet: it must be skipped.
	srv := fakeExodustWeb(t, http.StatusOK, `{"id":7,"name":"Arena","revision":3,
		"document":{"schemaVersion":1,"cellSizeMm":5000,"width":3,"depth":2,"floor":["##.",".##"],"objects":[]}}`)
	m, err := fetchActiveMap(srv.URL+"/", testKey) // the trailing slash must not matter
	if err != nil {
		t.Fatal(err)
	}
	if m.id != 7 || m.name != "Arena" || m.revision != 3 {
		t.Fatalf("got id %d, name %q, revision %d", m.id, m.name, m.revision)
	}
	if rows := m.level.Rows(); len(rows) != 2 || rows[0] != "##." || m.level.CellMM() != 5000 {
		t.Fatalf("got rows %v with %d mm cells", rows, m.level.CellMM())
	}
}

func TestFetchActiveMapRefusesBadAnswers(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		key    string
	}{
		{"no active map", http.StatusNotFound, "", testKey},
		{"wrong key", http.StatusOK, "{}", "not-the-key"},
		{"key not configured", http.StatusServiceUnavailable, "", testKey},
		{"not JSON", http.StatusOK, "<html>", testKey},
		{"newer document version", http.StatusOK,
			`{"name":"X","document":{"schemaVersion":2,"cellSizeMm":5000,"width":1,"depth":1,"floor":["#"]}}`, testKey},
		{"size and floor disagree", http.StatusOK,
			`{"name":"X","document":{"schemaVersion":1,"cellSizeMm":5000,"width":2,"depth":1,"floor":["#"]}}`, testKey},
		{"broken grid", http.StatusOK,
			`{"name":"X","document":{"schemaVersion":1,"cellSizeMm":5000,"width":1,"depth":1,"floor":["x"]}}`, testKey},
	}
	for _, tc := range cases {
		srv := fakeExodustWeb(t, tc.status, tc.body)
		if _, err := fetchActiveMap(srv.URL, tc.key); err == nil {
			t.Errorf("%s: got a map, want an error", tc.name)
		}
	}
}

func TestFetchActiveMapNeedsItsSettings(t *testing.T) {
	if _, err := fetchActiveMap("", testKey); err == nil {
		t.Error("no URL: got a map, want an error")
	}
	if _, err := fetchActiveMap("http://localhost", ""); err == nil {
		t.Error("no key: got a map, want an error")
	}
}
