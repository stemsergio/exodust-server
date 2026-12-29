package protocol

// The snapshot: a binary message, what changed near a client's Character
// since the snapshot before (plan step 9, 2026-12-05; a format of our own,
// Sergio's choice that day, on Claude's options). Deltas are taken against
// the last snapshot sent to that client: the WebSocket runs over TCP, which
// neither loses nor reorders messages. When the server has to drop one (a
// connection too slow to keep up), the next one is a keyframe.
//
// Little-endian; offsets in bytes:
//
//	0   uint8   kind: KindSnapshot
//	1   uint8   version: Version
//	2   uint32  tick: the server tick it shows
//	6   uint8   flags: bit 0 keyframe (forget every entity you know, then apply this)
//	7   uint16  how many entered, then each, 25 bytes:
//	              uint32 id, uint16 prefab, int32 x, int32 y, int32 z,
//	              uint16 heading, uint32 player, uint8 state
//	    uint16  how many changed, then each:
//	              uint32 id, uint8 fields (ChangedXY, ChangedZ, ChangedHeading,
//	              ChangedState), then only what fields names: int32 x, int32 y |
//	              int32 z | uint16 heading | uint8 state
//	    uint16  how many left, then each: uint32 id
//
// Positions are whole millimetres (x east, y north, z up; ../COORDINATES.md).
// A heading is a compass heading in 65 536ths of a turn: the server's uint32
// heading without its low 16 bits, plenty for drawing. "player" is who drives
// the entity; 0 for nobody, or a brain. "state" is what the entity is doing,
// as meaning, never as an animation (since version 6, 2026-12-10): StateNone
// or StateAirborne (version 6 called it "jumping"; since version 7,
// 2026-12-11, it is any time in the air: a fall is as committed as a jump),
// or StateBraking (since version 9: braced on the ground and still sliding;
// clients may mark the floor); leak 3 brings the rest, and the tick each one
// began. An entity in view
// whose millimetres, heading and state did not change is not in the message
// at all.
//
// A snapshot with nothing in it is 13 bytes. An entity that walks costs 13
// (id, fields, x, y), 15 if it turns too; one that comes into view, 25.

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// KindSnapshot is a snapshot's first byte. Binary messages start with their
// kind, so that other kinds can come later.
const KindSnapshot = 1

// What a Change carries, one bit each in Change.Fields.
const (
	ChangedXY      = 1 << iota // X and Y
	ChangedZ                   // Z
	ChangedHeading             // Heading
	ChangedState               // State
)

// What an entity is doing, in Entity.State and Change.State.
const (
	StateNone     = 0 // nothing that clients are told about: standing, walking
	StateAirborne = 1 // in the air, jumping or falling: its driver has no control until it lands
	StateBraking  = 2 // braced on the ground and still sliding: digging in
	StateDead     = 3 // since version 12 (2026-12-28): dead; a body to loot with E, or a player's Character about to come back
)

const (
	flagKeyframe = 1
	changedAll   = ChangedXY | ChangedZ | ChangedHeading | ChangedState
	maxList      = 1<<16 - 1 // entities in one list: its count is a uint16
)

// ErrOtherVersion: the snapshot speaks another version of the protocol. A
// client that gets it is outdated, and should reload.
var ErrOtherVersion = errors.New("protocol: a snapshot of another version")

// Entity is one entity, as a client sees it.
type Entity struct {
	ID      uint32
	Prefab  uint16
	X, Y, Z int32  // millimetres
	Heading uint16 // 65 536ths of a turn, a compass heading
	Player  uint32 // who drives it; 0: no player
	State   uint8  // what it is doing: StateNone, StateAirborne, StateBraking
}

// Change is what changed of an entity a client already sees.
type Change struct {
	ID      uint32
	Fields  uint8 // which of the values below are news: ChangedXY, ChangedZ, ChangedHeading, ChangedState
	X, Y, Z int32
	Heading uint16
	State   uint8
}

// Snapshot is one snapshot message.
type Snapshot struct {
	Tick     uint32
	Keyframe bool     // forget every entity you know, then apply this one
	Entered  []Entity // came into view; in a keyframe, everything in view
	Changed  []Change // in view before and still, and moved or turned
	Left     []uint32 // went out of view, or are gone
}

// AppendSnapshot appends s, encoded, to buf and returns the result. Only a
// list longer than 65 535 entities fails, which no instance can reach.
func AppendSnapshot(buf []byte, s *Snapshot) ([]byte, error) {
	if len(s.Entered) > maxList || len(s.Changed) > maxList || len(s.Left) > maxList {
		return buf, errors.New("protocol: more than 65 535 entities in one list of a snapshot")
	}
	le := binary.LittleEndian
	var flags uint8
	if s.Keyframe {
		flags |= flagKeyframe
	}
	buf = append(buf, KindSnapshot, Version)
	buf = le.AppendUint32(buf, s.Tick)
	buf = append(buf, flags)

	buf = le.AppendUint16(buf, uint16(len(s.Entered)))
	for _, e := range s.Entered {
		buf = le.AppendUint32(buf, e.ID)
		buf = le.AppendUint16(buf, e.Prefab)
		buf = le.AppendUint32(buf, uint32(e.X))
		buf = le.AppendUint32(buf, uint32(e.Y))
		buf = le.AppendUint32(buf, uint32(e.Z))
		buf = le.AppendUint16(buf, e.Heading)
		buf = le.AppendUint32(buf, e.Player)
		buf = append(buf, e.State)
	}

	buf = le.AppendUint16(buf, uint16(len(s.Changed)))
	for _, c := range s.Changed {
		buf = le.AppendUint32(buf, c.ID)
		buf = append(buf, c.Fields&changedAll)
		if c.Fields&ChangedXY != 0 {
			buf = le.AppendUint32(buf, uint32(c.X))
			buf = le.AppendUint32(buf, uint32(c.Y))
		}
		if c.Fields&ChangedZ != 0 {
			buf = le.AppendUint32(buf, uint32(c.Z))
		}
		if c.Fields&ChangedHeading != 0 {
			buf = le.AppendUint16(buf, c.Heading)
		}
		if c.Fields&ChangedState != 0 {
			buf = append(buf, c.State)
		}
	}

	buf = le.AppendUint16(buf, uint16(len(s.Left)))
	for _, id := range s.Left {
		buf = le.AppendUint32(buf, id)
	}
	return buf, nil
}

// ReadSnapshot decodes a snapshot. A message cut short, longer than it says,
// of another kind, or with flags or fields it doesn't know is an error, never
// a half-read snapshot; one of another version is ErrOtherVersion.
func ReadSnapshot(data []byte) (Snapshot, error) {
	r := reader{data: data}
	if kind := r.u8(); r.err == nil && kind != KindSnapshot {
		return Snapshot{}, fmt.Errorf("protocol: a message of kind %d, not a snapshot", kind)
	}
	if version := r.u8(); r.err == nil && version != Version {
		return Snapshot{}, ErrOtherVersion
	}
	var s Snapshot
	s.Tick = r.u32()
	flags := r.u8()
	if r.err == nil && flags&^flagKeyframe != 0 {
		return Snapshot{}, fmt.Errorf("protocol: unknown snapshot flags %08b", flags)
	}
	s.Keyframe = flags&flagKeyframe != 0

	if n := int(r.u16()); r.err == nil && n > 0 {
		s.Entered = make([]Entity, 0, min(n, r.left()/25))
		for range n {
			s.Entered = append(s.Entered, Entity{
				ID:      r.u32(),
				Prefab:  r.u16(),
				X:       int32(r.u32()),
				Y:       int32(r.u32()),
				Z:       int32(r.u32()),
				Heading: r.u16(),
				Player:  r.u32(),
				State:   r.u8(),
			})
		}
	}

	if n := int(r.u16()); r.err == nil && n > 0 {
		s.Changed = make([]Change, 0, min(n, r.left()/5))
		for range n {
			c := Change{ID: r.u32(), Fields: r.u8()}
			if r.err == nil && c.Fields&^changedAll != 0 {
				return Snapshot{}, fmt.Errorf("protocol: unknown change fields %08b", c.Fields)
			}
			if c.Fields&ChangedXY != 0 {
				c.X, c.Y = int32(r.u32()), int32(r.u32())
			}
			if c.Fields&ChangedZ != 0 {
				c.Z = int32(r.u32())
			}
			if c.Fields&ChangedHeading != 0 {
				c.Heading = r.u16()
			}
			if c.Fields&ChangedState != 0 {
				c.State = r.u8()
			}
			s.Changed = append(s.Changed, c)
		}
	}

	if n := int(r.u16()); r.err == nil && n > 0 {
		s.Left = make([]uint32, 0, min(n, r.left()/4))
		for range n {
			s.Left = append(s.Left, r.u32())
		}
	}

	if r.err != nil {
		return Snapshot{}, r.err
	}
	if r.left() != 0 {
		return Snapshot{}, fmt.Errorf("protocol: %d bytes after the end of the snapshot", r.left())
	}
	return s, nil
}

// reader reads little-endian numbers from data, keeping the first error: once
// the data runs out, it reads zeros and the error stays.
type reader struct {
	data []byte
	at   int
	err  error
}

func (r *reader) left() int { return len(r.data) - r.at }

// take returns the next n bytes, or nil (and the error) if there aren't so many.
func (r *reader) take(n int) []byte {
	if r.err != nil {
		return nil
	}
	if r.left() < n {
		r.err = errors.New("protocol: the snapshot is cut short")
		return nil
	}
	b := r.data[r.at : r.at+n]
	r.at += n
	return b
}

func (r *reader) u8() uint8 {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *reader) u16() uint16 {
	if b := r.take(2); b != nil {
		return binary.LittleEndian.Uint16(b)
	}
	return 0
}

func (r *reader) u32() uint32 {
	if b := r.take(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}
