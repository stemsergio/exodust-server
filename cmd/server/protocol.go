package main

// The server's side of the protocol: turning sim's world into messages, and
// messages into sim's inputs. The messages themselves (their fields, the
// binary snapshot, the closing codes) are defined once, in package protocol
// (../../protocol), which the browser and the load bot read too. Since
// 2026-12-10 (the jump, plan step 12): protocol version 6; since 2026-12-11
// (known bugs 3 and 4): version 7, the same messages with new meanings;
// version 8 the map's levels and walls, version 9 the brace, version 10
// (2026-12-15) the map as built, and version 11 (2026-12-28, plan step 22)
// the interact key, prompts, and the travel and "try again" closing codes.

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
	closeReplaced    = websocket.StatusCode(protocol.CloseReplaced)    // the same account opened a newer tab
	closeMapChanged  = websocket.StatusCode(protocol.CloseMapChanged)  // the realm's map changed; the browser reconnects
	closeFull        = websocket.StatusCode(protocol.CloseFull)        // the instance has no room
	closeOldVersion  = websocket.StatusCode(protocol.CloseOldVersion)  // the page is from before an update; it must reload
	closeTravel      = websocket.StatusCode(protocol.CloseTravel)      // its Character went to another map; the browser reconnects at once
	closeUnavailable = websocket.StatusCode(protocol.CloseUnavailable) // its character can't be loaded now; the browser tries again soon
)

// keysOf packs an input's booleans into sim's Keys, one bit per key.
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
	if in.Jump {
		k |= sim.KeyJump
	}
	if in.Brace {
		k |= sim.KeyBrace
	}
	if in.Interact {
		k |= sim.KeyInteract
	}
	return k
}

// welcomeMessage is protocol.Welcome as this server writes it: the same
// fields, with the map already encoded. A map with thousands of pieces is
// over a megabyte of JSON, and the instance's loop writes a welcome for every
// player who joins (all of them at once after a map change): encoding it once
// per map (encodeMap) keeps that off the tick. A test checks that clients
// read it as a protocol.Welcome.
type welcomeMessage struct {
	V            int                 `json:"v"`
	Type         string              `json:"type"`
	You          uint32              `json:"you"`
	TickRate     int                 `json:"tickRate"`
	SnapshotRate int                 `json:"snapshotRate"`
	Map          json.RawMessage     `json:"map"`
	Prefabs      []protocol.Prefab   `json:"prefabs"`
	Stats        []protocol.StatInfo `json:"stats"`
	Items        []protocol.ItemInfo `json:"items"`
}

// encodeWelcome builds the welcome message for player id, playing map m.
func encodeWelcome(id sim.PlayerID, m playedMap) ([]byte, error) {
	c := m.content
	mapJSON := m.mapJSON
	if mapJSON == nil { // a playedMap made without encodeMap: tests, say
		var err error
		if mapJSON, err = encodeMap(m.name, c); err != nil {
			return nil, err
		}
	}
	prefabs := make([]protocol.Prefab, 0, len(c.Prefabs))
	for i, p := range c.Prefabs {
		pf := protocol.Prefab{ID: uint16(i + 1), Name: p.Name, Model: p.Model}
		if p.Mover != nil && p.Mover.Jump.Height > 0 {
			pf.AirAim = uint32(p.Mover.Jump.AirAim)
		}
		if p.Mover != nil && p.Mover.Landing.Style != sim.LandingClassic && p.Mover.Landing.Brace > 0 {
			pf.Brace = true // phones show the Brace button
		}
		if p.Interactable != nil {
			pf.Interact = &protocol.Interact{Prompt: p.Prompt, Reach: millimetres(p.Interactable.Reach)}
		}
		prefabs = append(prefabs, pf)
	}
	return json.Marshal(welcomeMessage{
		V:            protocol.Version,
		Type:         "welcome",
		You:          uint32(id),
		TickRate:     sim.TickRate,
		SnapshotRate: sim.TickRate / snapshotEvery,
		Map:          mapJSON,
		Prefabs:      prefabs,
		Stats:        m.stats,
		Items:        m.items,
	})
}

// encodeYou builds the "you" message for a player's own screen (since protocol version 12): its
// stats, statuses, bag and gold (sim.PlayerHUD), in the content's orders.
func encodeYou(c *sim.Content, hud sim.PlayerHUD) ([]byte, error) {
	msg := protocol.You{V: protocol.Version, Type: "you", Gold: hud.Bag.Gold, Bank: hud.Bag.Bank, WarTokens: hud.Bag.WarTokens, Dead: hud.Dead,
		Values: []int64{}, Bars: []int64{}, Statuses: []string{}, Bag: [][3]int{}}
	if hud.HasStats {
		for i := range c.Stats {
			msg.Values = append(msg.Values, thousandths(hud.Stats.Value[i]))
			msg.Bars = append(msg.Bars, thousandths(hud.Stats.Bar[i]))
		}
	}
	for _, status := range hud.Statuses {
		msg.Statuses = append(msg.Statuses, c.Statuses[status-1])
	}
	for k, slot := range hud.Bag.Slots {
		if slot.Item != 0 && slot.Count > 0 {
			msg.Bag = append(msg.Bag, [3]int{k, int(slot.Item) - 1, int(slot.Count)})
		}
	}
	return json.Marshal(msg)
}

// thousandths turns a fixed-point value into whole thousandths, rounding toward zero.
func thousandths(f physics.Fixed) int64 { return int64(f) * 1000 / int64(physics.One) }

// encodeMap encodes the welcome's "map" for map name, playing c: its bounds,
// the solids clients draw (since protocol version 10, the map as built: the
// server sends no cells), and the pieces clients draw (the invisible ones
// only collide, so they stay here). Done once per map, when it loads.
func encodeMap(name string, c *sim.Content) (json.RawMessage, error) {
	pieces := make([][5]int32, 0, len(c.Pieces))
	for _, p := range c.Pieces {
		if !p.Visible {
			continue
		}
		turns := int32(p.Heading / physics.QuarterTurn) // pieces face exact quarter turns: 0 north to 3 west
		pieces = append(pieces, [5]int32{int32(p.Prefab), millimetres(p.Pos.X), millimetres(p.Pos.Y), millimetres(p.Pos.Z), turns})
	}
	// A map is at most 1 km a side and its solids reach 1 km up: an int32
	// holds every millimetre of it.
	drawn := c.Level.Drawn()
	solids := make([]protocol.Solid, 0, len(drawn))
	for _, s := range drawn {
		ps := protocol.Solid{Look: s.Look, Faces: s.Faces}
		if b := s.Box; b != nil {
			ps.Box = &[6]int32{int32(b.WestMM), int32(b.EastMM), int32(b.SouthMM), int32(b.NorthMM), int32(b.BottomMM), int32(b.TopMM)}
		}
		for _, k := range s.Corners {
			ps.Corners = append(ps.Corners, [3]int32{int32(k[0]), int32(k[1]), int32(k[2])})
		}
		solids = append(solids, ps)
	}
	b := c.Level.Bounds()
	return json.Marshal(protocol.Map{
		Name:   name,
		Bounds: [4]int32{int32(b.WestMM), int32(b.EastMM), int32(b.SouthMM), int32(b.NorthMM)},
		Solids: solids,
		Pieces: pieces,
	})
}

// entityOf is what clients see of an entity: its position in whole
// millimetres, its heading in 65 536ths of a turn, and what it is doing.
func entityOf(v sim.EntityView) protocol.Entity {
	e := protocol.Entity{
		ID:      uint32(v.ID),
		Prefab:  uint16(v.Prefab),
		X:       millimetres(v.Pos.X),
		Y:       millimetres(v.Pos.Y),
		Z:       millimetres(v.Pos.Z),
		Heading: uint16(v.Heading >> 16),
		Player:  uint32(v.Player),
	}
	switch {
	case v.Dead:
		e.State = protocol.StateDead
	case v.Airborne:
		e.State = protocol.StateAirborne
	case v.Braking:
		e.State = protocol.StateBraking
	}
	return e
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
