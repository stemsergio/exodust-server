package main

// The server's side of the protocol: turning sim's world into messages, and
// messages into sim's inputs. The messages themselves (their fields, the
// binary snapshot, the closing codes) are defined once, in package protocol
// (../../protocol), which the browser and the load bot read too. Since plan
// step 9 (2026-12-05): protocol version 4.

import (
	"encoding/json"

	"github.com/coder/websocket"

	"exodust/server/physics"
	"exodust/server/protocol"
	"exodust/server/sim"
)

// The closing codes, as the WebSocket library wants them. What each one
// means: package protocol.
const (
	closeReplaced   = websocket.StatusCode(protocol.CloseReplaced)   // the same account opened a newer tab
	closeMapChanged = websocket.StatusCode(protocol.CloseMapChanged) // the realm's map changed; the browser reconnects
	closeFull       = websocket.StatusCode(protocol.CloseFull)       // the instance has no room
	closeOldVersion = websocket.StatusCode(protocol.CloseOldVersion) // the page is from before an update; it must reload
)

// keysOf packs an input's four booleans into sim's one-byte form, one bit per key.
func keysOf(in protocol.Input) sim.Keys {
	var k sim.Keys
	if in.Forward {
		k |= sim.KeyForward
	}
	if in.Back {
		k |= sim.KeyBack
	}
	if in.Left {
		k |= sim.KeyLeft
	}
	if in.Right {
		k |= sim.KeyRight
	}
	return k
}

// encodeWelcome builds the welcome message for player id, playing map m.
func encodeWelcome(id sim.PlayerID, m playedMap) ([]byte, error) {
	c := m.content
	prefabs := make([]protocol.Prefab, 0, len(c.Prefabs))
	for i, p := range c.Prefabs {
		prefabs = append(prefabs, protocol.Prefab{ID: uint16(i + 1), Name: p.Name, Model: p.Model})
	}
	return json.Marshal(protocol.Welcome{
		V:            protocol.Version,
		Type:         "welcome",
		You:          uint32(id),
		TickRate:     sim.TickRate,
		SnapshotRate: sim.TickRate / snapshotEvery,
		Map:          protocol.Map{Name: m.name, CellMM: c.Level.CellMM(), Floor: c.Level.Rows()},
		Prefabs:      prefabs,
	})
}

// entityOf is what clients see of an entity: its position in whole
// millimetres and its heading in 65 536ths of a turn.
func entityOf(v sim.EntityView) protocol.Entity {
	return protocol.Entity{
		ID:      uint32(v.ID),
		Prefab:  uint16(v.Prefab),
		X:       millimetres(v.Pos.X),
		Y:       millimetres(v.Pos.Y),
		Z:       millimetres(v.Pos.Z),
		Heading: uint16(v.Heading >> 16),
		Player:  uint32(v.Player),
	}
}

// millimetres converts the simulation's fixed-point numbers to the whole
// millimetres snapshots carry, rounding toward zero. Positions stay within a
// few km of the origin, far inside an int32 (±2 147 km).
func millimetres(f physics.Fixed) int32 {
	return int32(int64(f) * 1000 / int64(physics.One))
}

// metres converts the simulation's fixed-point numbers to plain decimals, for
// the brains (brains.go). Floats are fine there: they never go back into sim.
// It is also exact: a float64 holds every Fixed value below 2^53 as it is.
func metres(f physics.Fixed) float64 {
	return float64(f) / float64(physics.One)
}
