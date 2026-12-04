// Package sim is the game as a pure function: Tick(level, state, inputs) ->
// state. It does no I/O and reads no clock; the caller decides when a tick
// happens, and which level (map) is played.
package sim

import (
	"cmp"
	"slices"
)

// TickRate is how many ticks happen per second. The server's loop ticks this
// often; inside sim, time is only ever counted in ticks.
const TickRate = 30

// PlayerID is one account inside the game. The server numbers accounts
// 1, 2, 3… as they first connect; the account's real id never enters sim.
type PlayerID uint32

// Keys is the set of arrows a player holds: one bit per arrow, in one byte.
// KeyUp|KeyRight (0b1001) means up and right are both held.
type Keys uint8

const (
	KeyUp    Keys = 1 << iota // 0b0001
	KeyDown                   // 0b0010
	KeyLeft                   // 0b0100
	KeyRight                  // 0b1000
)

// Chair is one player's chair. Flat data: numbers only, no pointers or strings.
//
// A key has two sides, and systems pick the one they need:
//   - Held: the key is down right now. A state, for things that last
//     (walking, blocking): they act every tick until the key is released.
//   - LastPress: the tick the key last went down, kept until a system uses
//     it (see buffer.go). An event, for things that happen once per press
//     (attacking, jumping): holding the key down does not repeat them.
type Chair struct {
	Player    PlayerID
	X, Y      Fixed    // where its origin is on the floor: X east, Y north (../COORDINATES.md)
	Held      Keys     // keys its player holds now
	LastPress [8]int64 // per key bit (KeyUp is 0): tick of its last unused press; 0 = none

	// DisconnectedAt is the tick its player's last tab closed; 0 = connected.
	// A disconnected chair stays in the world, still and vulnerable, for
	// ReconnectTicks: if the player comes back in time, they take it over
	// right where it is. Leaving mid-fight must not save anyone.
	DisconnectedAt int64
}

// ReconnectTicks is how long a disconnected chair waits for its player:
// 60 s. After that it is removed, and the player starts over at a spawn point.
const ReconnectTicks = 60 * TickRate

// State is the whole world at one tick.
type State struct {
	Counter int64   // ticks since the world started
	Chairs  []Chair // one per online player, always sorted by Player
}

// InputKind says what an Input is about. It starts at 1 so that the zero
// value of an Input (Kind 0) is not a valid input by accident.
type InputKind uint8

const (
	Join  InputKind = iota + 1 // the player connected: give them their chair back, or a new one
	Leave                      // the player's last connection closed: their chair waits for them
	Hold                       // the player now holds exactly Keys, and pressed Pressed
)

// Input is one thing that happened between two ticks.
type Input struct {
	Kind    InputKind
	Player  PlayerID
	Keys    Keys // Hold: the keys down now
	Pressed Keys // Hold: the keys that went down since the last tick, even if already released
}

// Tick advances the world by exactly one tick on level lv: first it applies
// the inputs, in order, then it moves every chair, then it removes the chairs
// whose player did not come back in time. The same level, state and inputs
// always give the same result.
func Tick(lv *Level, s State, inputs []Input) State {
	s.Counter++

	// s is a copy of the caller's State, but a copied slice still points to
	// the same array of chairs underneath. Cloning that array before changing
	// anything keeps the caller's State untouched.
	s.Chairs = slices.Clone(s.Chairs)

	for _, in := range inputs {
		s = apply(lv, s, in)
	}
	for i := range s.Chairs {
		moveChair(lv, &s.Chairs[i])
	}

	// Chairs disconnected for ReconnectTicks or more are gone for good.
	// Measured in ticks, never in seconds: sim has no clock.
	s.Chairs = slices.DeleteFunc(s.Chairs, func(c Chair) bool {
		return c.DisconnectedAt != 0 && s.Counter-c.DisconnectedAt >= ReconnectTicks
	})
	return s
}

// apply records one input in the state.
func apply(lv *Level, s State, in Input) State {
	// Chairs are sorted by player, so a binary search finds the player's chair
	// (found is true, at index i) or the index where it would go.
	i, found := slices.BinarySearchFunc(s.Chairs, in.Player, func(c Chair, p PlayerID) int {
		return cmp.Compare(c.Player, p)
	})

	switch in.Kind {
	case Join:
		if found {
			// Their chair is still here (they reconnected in time, or were
			// already connected): they take it over right where it is.
			s.Chairs[i].DisconnectedAt = 0
			return s
		}
		// New chairs take turns over the floor cells, so players who join one
		// after another don't start stacked on the same spot.
		spawn := lv.spawns[len(s.Chairs)%len(lv.spawns)]
		s.Chairs = slices.Insert(s.Chairs, i, Chair{Player: in.Player, X: spawn.X, Y: spawn.Y})
	case Leave:
		if found {
			// The chair stays in the world. Nobody is holding its keys anymore,
			// so it stops, and presses waiting in the buffer are dropped: a
			// disconnected player can't act.
			c := &s.Chairs[i]
			c.Held = 0
			c.LastPress = [8]int64{}
			c.DisconnectedAt = s.Counter
		}
	case Hold:
		if found {
			c := &s.Chairs[i]
			c.Held = in.Keys
			// Each key that went down is stamped with this tick, ready for the
			// input buffer. s.Counter was already advanced: this is "now".
			for bit := range len(c.LastPress) {
				if in.Pressed&(1<<bit) != 0 {
					c.LastPress[bit] = s.Counter
				}
			}
		}
	}
	// Anything else (a player without a chair, an unknown kind) changes
	// nothing: an input is a request, and the rules may turn it down.
	return s
}
