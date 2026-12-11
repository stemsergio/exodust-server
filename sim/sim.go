// Package sim is the game: entities made from prefabs, their components,
// and the systems that run on them one tick at a time. Tick(content, state,
// inputs) changes the state in place; it does no I/O and reads no clock. The
// caller decides when a tick happens, and which content (map and prefabs) is
// played. The design: ../ARCHITECTURE.md.
package sim

import "exodust/server/physics"

// TickRate is how many ticks happen per second. The server's loop ticks this
// often; inside sim, time is only ever counted in ticks.
const TickRate = 30

// PerTick turns an amount per second (a speed in m/s) into the amount per
// tick the simulation works with, rounding toward zero.
// 2 m/s at 30 ticks per second: 131 072 / 30 = 4 369.07 -> 4 369 (0.0667 m).
func PerTick(perSecond physics.Fixed) physics.Fixed {
	return perSecond / TickRate
}

// MaxPlayersPerInstance is the most players one instance may hold (Sergio,
// 2026-12-04). Each map sets its own cap, up to this; exodustWeb's
// MapRules.MaxPlayersLimit is the same number. The ghost rule will keep one
// bit per player (a 1024-bit set each), so raising it is a design change,
// not a tweak.
const MaxPlayersPerInstance = 1024

// PlayerID is one account inside the game. The server numbers accounts
// 1, 2, 3… as they first connect; the account's real id never enters sim.
type PlayerID uint32

// Keys is the set of keys a player holds, one bit each, in one byte: forward,
// back, left and right, relative to where the player looks (W, S, A and D on
// a keyboard), jump (Space) and brace (Ctrl or C, since 2026-12-11).
// KeyForward|KeyRight (0b1001) means both are held.
type Keys uint8

const (
	KeyForward Keys = 1 << iota // 0b000001
	KeyBack                     // 0b000010
	KeyLeft                     // 0b000100
	KeyRight                    // 0b001000
	KeyJump                     // 0b010000: an event, used once per press (buffer.go)
	KeyBrace                    // 0b100000: held: plant the feet and brake hard (the Dynamic landing, move.go)
)

// ReconnectTicks is how long a disconnected Character waits for its player:
// 60 s. After that it is removed, and the player starts over at a spawn point.
const ReconnectTicks = 60 * TickRate

// InputKind says what an Input is about. It starts at 1 so that the zero
// value of an Input (Kind 0) is not a valid input by accident.
type InputKind uint8

const (
	Join  InputKind = iota + 1 // the player connected: give them their Character back, or a new one
	Leave                      // the player's last connection closed: their Character waits for them
	Hold                       // the driver (a player, or a brain) now holds exactly Keys, pressed Pressed, and looks along Yaw
)

// Input is one thing that happened between two ticks. Players and brains
// (plan step 7) send the same inputs by the same path, and a Hold does the
// same whoever sends it. Only its address differs: a player's names the
// player, whose Character it drives; a brain's names the entity it drives
// (Sergio's choice of 2026-12-05), which must be one no player drives.
type Input struct {
	Kind    InputKind
	Player  PlayerID      // Join, Leave, and a player's Hold: whose Character
	Entity  EntityID      // a brain's Hold (Player 0): the entity it drives
	Keys    Keys          // Hold: the keys down now
	Pressed Keys          // Hold: the keys that went down since the last tick, even if already released
	Yaw     physics.Angle // Hold: where the driver looks, a compass heading: "forward" points there
}

// Tick advances the world s by exactly one tick, in place, running the same
// phases in the same order every time (../ARCHITECTURE.md, section 8):
//
//  1. Inputs -> Control: joins, leaves, held keys, presses, where each looks.
//  2. Intent -> velocity: the character controller walks each driven body
//     where its keys and its yaw ask, and turns it to face that way.
//  3. Physics: the engine moves every body: gravity, the ground, the walls,
//     and bodies pushing each other.
//  4. Contacts -> game rules: none yet (damage comes with physics M7).
//  5. World rules: the world edge (rules.go).
//  6. Life cycle: Characters whose player didn't come back in time go.
//
// The same content, state and inputs always give the same result. It changes
// s, so only the instance's loop goroutine may call it; tests that need the
// state from before take a Clone first.
func Tick(c *Content, s *State, inputs []Input) {
	s.Counter++
	for _, in := range inputs {
		apply(c, s, in)
	}
	steer(s)
	move(c, s)
	worldEdge(c, s)
	expire(s)
}

// apply is phase 1 for one input: it lands in the Control of the player's
// Character. Anything else (a player without a Character, an unknown kind)
// changes nothing: an input is a request, and the rules may turn it down.
func apply(c *Content, s *State, in Input) {
	id, found := s.players[in.Player]
	switch in.Kind {
	case Join:
		if found {
			// Their Character is still here (they reconnected in time, or were
			// already connected): they take it over right where it is.
			if ctl := component(s, &s.controls, controlKind, id); ctl != nil {
				ctl.DisconnectedAt = 0
			}
			return
		}
		// New Characters take turns over the spawn points (on a map without
		// any, the middle of each floor cell, facing south), so players who
		// join one after another don't start stacked on the same spot. They
		// start facing the way the spawn point says, then face where they walk.
		spawn := c.Spawns[len(s.players)%len(c.Spawns)]
		id = s.spawn(c, c.Character, spawn.Pos, spawn.Heading)
		ctl := component(s, &s.controls, controlKind, id)
		if ctl == nil {
			// No free slot, or a Character prefab nobody can drive: the
			// player stays out.
			s.despawn(id)
			return
		}
		ctl.Player = in.Player
		if s.players == nil {
			s.players = map[PlayerID]EntityID{}
		}
		s.players[in.Player] = id

	case Leave:
		if !found {
			return
		}
		if ctl := component(s, &s.controls, controlKind, id); ctl != nil {
			// The Character stays in the world. Nobody holds its keys anymore,
			// so it stops, and presses waiting in the buffer are dropped: a
			// disconnected player can't act.
			ctl.Held = 0
			ctl.LastPress = [8]int64{}
			ctl.DisconnectedAt = s.Counter
		}

	case Hold:
		var ctl *Control
		switch {
		case in.Player != 0 && found:
			ctl = component(s, &s.controls, controlKind, id)
		case in.Player == 0:
			ctl = s.brainControl(in.Entity)
		}
		if ctl == nil {
			return
		}
		ctl.Held = in.Keys
		ctl.Yaw = in.Yaw
		// Each key that went down is stamped with this tick, ready for the
		// input buffer. s.Counter was already advanced: this is "now".
		for bit := range len(ctl.LastPress) {
			if in.Pressed&(1<<bit) != 0 {
				ctl.LastPress[bit] = s.Counter
			}
		}
	}
}

// brainControl returns the Control of entity id if a brain may drive it: it
// has a Control, and no player drives it. So a brain can never take over a
// player's Character, not even while its player is away.
func (s *State) brainControl(id EntityID) *Control {
	ctl := component(s, &s.controls, controlKind, id)
	if ctl == nil || ctl.Player != 0 {
		return nil
	}
	return ctl
}

// expire is phase 6: Characters whose player has been gone for
// ReconnectTicks or more are removed for good, and their player starts over.
// Measured in ticks, never in seconds: sim has no clock.
func expire(s *State) {
	var gone []EntityID // collected first: removing moves rows around under the loop
	for r := range s.controls.rows {
		ctl := &s.controls.rows[r]
		if ctl.DisconnectedAt != 0 && s.Counter-ctl.DisconnectedAt >= ReconnectTicks {
			i := s.controls.owners[r]
			gone = append(gone, makeID(i, s.slots[i].gen))
		}
	}
	for _, id := range gone {
		if ctl := component(s, &s.controls, controlKind, id); ctl != nil {
			delete(s.players, ctl.Player)
		}
		s.despawn(id)
	}
}
