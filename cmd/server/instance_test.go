package main

import (
	"testing"

	"exodust/server/sim"
)

// chairsOf returns a world with one chair for each of these players.
func chairsOf(players ...sim.PlayerID) sim.State {
	var s sim.State
	for _, p := range players {
		s.Chairs = append(s.Chairs, sim.Chair{Player: p})
	}
	return s
}

func TestHasRoom(t *testing.T) {
	full := chairsOf(1, 2) // two seats, both taken
	cases := []struct {
		name    string
		state   sim.State
		pending []sim.Input
		player  sim.PlayerID
		want    bool
	}{
		{"empty instance", sim.State{}, nil, 1, true},
		{"one seat left", chairsOf(1), nil, 2, true},
		{"full", full, nil, 3, false},
		{"full, but this player's chair is here", full, nil, 2, true},
		{"a join waiting for the next tick takes a seat", chairsOf(1), []sim.Input{{Kind: sim.Join, Player: 2}}, 3, false},
		{"a leave doesn't free the seat: the chair waits 60 s", full, []sim.Input{{Kind: sim.Leave, Player: 1}}, 3, false},
	}
	for _, tc := range cases {
		if got := hasRoom(tc.state, tc.pending, tc.player, 2); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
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
