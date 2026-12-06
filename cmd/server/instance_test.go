package main

import (
	"testing"

	"exodust/server/physics"
	"exodust/server/sim"
)

// testContent is the built-in Z with the built-in prefabs, as the server plays
// it without exodustWeb.
var testContent = sim.DefaultContent()

// seated returns a world where these players have joined: one Character each.
func seated(players ...sim.PlayerID) *sim.State {
	s := sim.NewState(testContent)
	var joins []sim.Input
	for _, p := range players {
		joins = append(joins, sim.Input{Kind: sim.Join, Player: p})
	}
	sim.Tick(testContent, s, joins)
	return s
}

func TestHasRoom(t *testing.T) {
	full := seated(1, 2) // two seats, both taken
	cases := []struct {
		name    string
		state   *sim.State
		pending []sim.Input
		player  sim.PlayerID
		want    bool
	}{
		{"empty instance", seated(), nil, 1, true},
		{"one seat left", seated(1), nil, 2, true},
		{"full", full, nil, 3, false},
		{"full, but this player's Character is here", full, nil, 2, true},
		{"a join waiting for the next tick takes a seat", seated(1), []sim.Input{{Kind: sim.Join, Player: 2}}, 3, false},
		{"the player's own join is waiting", seated(1), []sim.Input{{Kind: sim.Join, Player: 2}}, 2, true},
		{"a leave doesn't free the seat: the Character waits 60 s", full, []sim.Input{{Kind: sim.Leave, Player: 1}}, 3, false},
	}
	for _, tc := range cases {
		if got := hasRoom(tc.state, tc.pending, tc.player, 2); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestHeldChangesCombineTabs(t *testing.T) {
	// Player 1 with two tabs for a moment (the older one is closing): keys
	// from both, the yaw from the newer one, whichever Go visits first.
	older, newer := &client{player: 1, tab: 1}, &client{player: 1, tab: 2}
	older.keys.Store(uint32(sim.KeyForward))
	older.yaw.Store(uint32(physics.HalfTurn))
	newer.keys.Store(uint32(sim.KeyRight))
	newer.yaw.Store(uint32(physics.QuarterTurn))
	clients := map[*client]bool{older: true, newer: true}
	sent := map[sim.PlayerID]intent{}

	got := appendHeldChanges(nil, clients, sent)
	want := sim.Input{Kind: sim.Hold, Player: 1, Keys: sim.KeyForward | sim.KeyRight, Yaw: physics.QuarterTurn}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v, want [%+v]", got, want)
	}
	if again := appendHeldChanges(nil, clients, sent); len(again) != 0 {
		t.Fatalf("nothing changed, but got %+v", again)
	}
	newer.yaw.Store(uint32(physics.QuarterTurn + 1)) // the mouse moved a hair
	if moved := appendHeldChanges(nil, clients, sent); len(moved) != 1 || moved[0].Yaw != physics.QuarterTurn+1 {
		t.Fatalf("the yaw changed, but got %+v", moved)
	}
}

func TestAccountsKeepTheirNumber(t *testing.T) {
	a := newAccounts()
	first := &client{userID: "ana"}
	a.connect(first)
	a.disconnect(first)

	again := &client{userID: "ana"}
	other := &client{userID: "bob"}
	a.connect(again)
	a.connect(other)
	if again.player != first.player {
		t.Fatalf("ana came back as player %d, was %d", again.player, first.player)
	}
	if other.player == first.player {
		t.Fatal("two accounts got the same number")
	}
}

func TestANewTabReplacesTheOldOne(t *testing.T) {
	a := newAccounts()
	old := &client{userID: "ana"}
	if replaced := a.connect(old); replaced != nil {
		t.Fatal("the first tab replaced something")
	}
	tab := &client{userID: "ana"}
	if replaced := a.connect(tab); replaced != old {
		t.Fatal("the second tab didn't replace the first")
	}
	// The old tab finishes closing after the new one arrived: that must not
	// forget the new one, or a third tab wouldn't know whom to replace.
	a.disconnect(old)
	if replaced := a.connect(&client{userID: "ana"}); replaced != tab {
		t.Fatal("the third tab didn't replace the second")
	}
}
