package main

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"exodust/server/protocol"
)

func TestDeltasThatAddUp(t *testing.T) {
	var seen tracked
	steps := []protocol.Snapshot{
		{Keyframe: true, Entered: []protocol.Entity{{ID: 1, X: 10}, {ID: 2}}},
		{Changed: []protocol.Change{{ID: 1, Fields: protocol.ChangedXY, X: 20, Y: 5}}},
		{Left: []uint32{2}, Entered: []protocol.Entity{{ID: 3}}},
		{Keyframe: true, Entered: []protocol.Entity{{ID: 1, X: 30}}}, // a fresh start
	}
	for i, s := range steps {
		if err := seen.apply(s); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	if len(seen.entities) != 1 || seen.entities[1].X != 30 {
		t.Fatalf("ended with %+v, want only entity 1 at x = 30", seen.entities)
	}
}

func TestDeltasThatDontAddUp(t *testing.T) {
	cases := map[string][]protocol.Snapshot{
		"no keyframe first":       {{Entered: []protocol.Entity{{ID: 1}}}},
		"entered twice":           {{Keyframe: true, Entered: []protocol.Entity{{ID: 1}}}, {Entered: []protocol.Entity{{ID: 1}}}},
		"changed before entering": {{Keyframe: true}, {Changed: []protocol.Change{{ID: 1, Fields: protocol.ChangedZ}}}},
		"left before entering":    {{Keyframe: true}, {Left: []uint32{1}}},
	}
	for name, steps := range cases {
		var seen tracked
		var err error
		for _, s := range steps {
			if err = seen.apply(s); err != nil {
				break
			}
		}
		if err == nil {
			t.Errorf("%s: added up, want an error", name)
		}
	}
}

func TestTokensAreWhatTheServerAccepts(t *testing.T) {
	// The checks of the server's verifyToken (cmd/server/auth.go).
	secret := []byte("a test key, never a real one")
	signed, err := mintToken(secret, "loadbot-7", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	token, err := jwt.Parse(signed,
		func(*jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithIssuer(protocol.TokenIssuer),
		jwt.WithAudience(protocol.TokenAudience),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		t.Fatal(err)
	}
	if sub, _ := token.Claims.GetSubject(); sub != "loadbot-7" {
		t.Fatalf("subject %q, want loadbot-7", sub)
	}
}
