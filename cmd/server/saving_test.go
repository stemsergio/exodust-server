package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"exodust/server/protocol"
	"exodust/server/sim"
)

// Tests of plan step 22's game-server side (../../GAMEPLAY.md, parts 1, 2
// and 4), written by Claude on 2026-12-28 for Sergio to run.

func TestTheJournalGivesBackWhatWasNeverConfirmed(t *testing.T) {
	dir := t.TempDir()
	lines := ""
	for seq := 1; seq <= 3; seq++ {
		line, _ := json.Marshal(result{Seq: uint64(seq), ID: newResultID(), Run: 12, Session: "s", Kind: "state"})
		lines += string(line) + "\n"
	}
	lines += `{"seq":4,"id":"cut sho` // a line a crash cut short: never flushed, never confirmed
	if err := os.WriteFile(filepath.Join(dir, "realm-1.jsonl"), []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "realm-1.ack"), []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	src := newMapSource("http://127.0.0.1:1", "key", 1)
	sv, err := newSaver(src, 1, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer sv.file.Close()
	if len(sv.pending) != 2 || sv.pending[0].Seq != 2 || sv.pending[1].Seq != 3 {
		t.Fatalf("pending after a restart: %+v, want results 2 and 3", sv.pending)
	}
	if sv.seq != 3 {
		t.Fatalf("the next result would be %d, want 4", sv.seq+1)
	}
}

func TestNothingIsSavedWithoutExodustWeb(t *testing.T) {
	sv, err := newSaver(newMapSource("", "", 1), 1, t.TempDir())
	if err != nil || sv != nil {
		t.Fatalf("got a saver %v (%v); want none", sv, err)
	}
	sv.submit(result{Run: 1, Kind: "state"}) // a nil saver takes it and does nothing
	sv.close(time.Second)
}

func TestScriptsAreReadAsWritten(t *testing.T) {
	var docs []scriptDoc
	if err := json.Unmarshal([]byte(`[
		{"when":"interact","do":[{"travel":{"map":12,"arrival":"from-town"}}]},
		{"when":"enter","who":"anyone","do":[{"travel":{"map":"next-story"}}]},
		{"when":"leave","do":[{"travel":{}}]}]`), &docs); err != nil {
		t.Fatal(err)
	}
	specs, err := scriptSpecs(docs, "test")
	if err != nil {
		t.Fatal(err)
	}
	if got := specs[0].Do[0].Travel; got.Map != 12 || got.Arrival != "from-town" || got.NextStory {
		t.Fatalf("a travel to map 12: %+v", got)
	}
	if got := specs[1].Do[0].Travel; !got.NextStory || specs[1].Who != "anyone" {
		t.Fatalf("a travel to the next story map: %+v, who %q", got, specs[1].Who)
	}
	if got := specs[2].Do[0].Travel; got.Map != 0 || got.NextStory {
		t.Fatalf("a teleport (no map): %+v", got)
	}
	if _, err := scriptSpecs([]scriptDoc{{When: "enter", Do: []actionDoc{{Travel: &travelDoc{Map: json.RawMessage(`"elsewhere"`)}}}}}, "test"); err == nil {
		t.Fatal("a travel to \"elsewhere\" was read")
	}
}

func TestATokenNamesTheRunAndItsSession(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": "ana", "run": 12, "session": "4f3c2b1a-0000-4000-8000-000000000001",
		"iss": protocol.TokenIssuer, "aud": protocol.TokenAudience, "exp": time.Now().Add(time.Minute).Unix(),
	})
	signed, err := token.SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := verifyToken(signed, secret)
	if err != nil {
		t.Fatal(err)
	}
	if claims.account != "ana" || claims.run != 12 || claims.session != "4f3c2b1a-0000-4000-8000-000000000001" {
		t.Fatalf("got %+v", claims)
	}
}

func TestASavedStateComesBackWhereItWas(t *testing.T) {
	c := sim.DefaultContent()
	spawn := c.Spawns[0]
	st := stateAt(7, spawn.Pos, spawn.Heading)
	sheet := runSheet{State: mustJSON(t, st)}
	back, ok := sheet.saved()
	if !ok || back != st {
		t.Fatalf("read back %+v (%v), want %+v", back, ok, st)
	}
	if at := back.spawnOf(); at != spawn {
		t.Fatalf("it comes back at %+v, want %+v", at, spawn)
	}
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
