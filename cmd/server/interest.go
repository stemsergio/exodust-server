package main

// What each tab hears about (plan step 9, 2026-12-05; ../../ARCHITECTURE.md,
// sections 11 and 12).
//
// Until step 9 every tab got every visible entity of the instance, 30 times a
// second, in JSON: fine for a few players, hopeless for 1024. Now:
//
//   - Interest management: a tab only hears about the entities within
//     interestEnterMM of its Character (the camera draws up to 100 m), and an
//     entity it already sees leaves its view only beyond interestLeaveMM. The
//     gap between the two keeps something walking along the border from
//     flickering in and out.
//   - Deltas: each snapshot only carries what changed since the snapshot
//     before, sent to that tab (Sergio's choice: against the last one sent,
//     since TCP neither loses nor reorders messages): what came into view,
//     what moved or turned, what left. When a snapshot has to be dropped (a
//     connection too slow to keep up), the tab forgets what it was told, and
//     the next one is a keyframe with everything near it.
//   - Binary: package protocol (snapshot.go).
//
// Only the instance's loop goroutine touches any of this. The numbers are
// Claude's defaults (2026-12-05).

import (
	"slices"

	"exodust/server/protocol"
	"exodust/server/sim"
)

const (
	interestEnterMM = 100_000 // an entity comes into a tab's view within 100 m of its Character
	interestLeaveMM = 110_000 // and leaves it beyond 110 m

	// snapshotEvery is how many ticks pass between snapshots: 1, so 30 a
	// second (Sergio's choice: 30, in one place to change after measuring
	// with the load bot). The welcome tells the browser the rate.
	snapshotEvery = 1
)

// interestCellMM is the side of the grid the entities are sorted into: as big
// as the leave radius, so the 3 x 3 cells around a Character hold everything
// it can see.
const interestCellMM = interestLeaveMM

// world is the instance's visible entities after a tick, as clients see them,
// sorted into a grid so that a tab only looks at the cells around it. The
// loop builds it once per snapshot, for every tab.
type world struct {
	entities []protocol.Entity
	cells    map[cellKey][]int32    // the entities in each cell, as indexes into entities
	players  map[sim.PlayerID]int32 // the entity each player drives
}

type cellKey struct{ x, y int32 }

func cellOf(xMM, yMM int32) cellKey {
	return cellKey{floorDiv(xMM, interestCellMM), floorDiv(yMM, interestCellMM)}
}

// floorDiv divides rounding down, so the cells left of 0 are -1, -2... and
// not a double-wide cell 0.
func floorDiv(a, b int32) int32 {
	q := a / b
	if a%b != 0 && a < 0 {
		q--
	}
	return q
}

// build fills w from views, the visible entities of the tick. It reuses w's
// memory from the tick before.
func (w *world) build(views []sim.EntityView) {
	if w.cells == nil {
		w.cells = map[cellKey][]int32{}
		w.players = map[sim.PlayerID]int32{}
	}
	for key, list := range w.cells {
		w.cells[key] = list[:0] // empty, keeping the memory; the order doesn't matter here
	}
	clear(w.players)
	w.entities = w.entities[:0]
	for _, v := range views {
		e := entityOf(v)
		i := int32(len(w.entities))
		w.entities = append(w.entities, e)
		key := cellOf(e.X, e.Y)
		w.cells[key] = append(w.cells[key], i)
		if v.Player != 0 {
			w.players[v.Player] = i
		}
	}
}

// tabView is what one tab was told: the entities in its view, as it last
// heard of them.
type tabView struct {
	known    map[uint32]heard
	keyframe bool     // the next snapshot starts over: forget everything first
	centre   [2]int32 // where its view is centred, in mm: its Character, or where it was last seen
	pass     uint32   // numbers the snapshots built for this tab, to tell what is still in view
}

// heard is an entity as a tab last heard of it, and in which snapshot it was
// last in view.
type heard struct {
	entity protocol.Entity
	pass   uint32
}

// forget makes the tab start over: its next snapshot is a keyframe. For when
// a snapshot could not be sent, so the tab missed what it said.
func (v *tabView) forget() { v.keyframe = true }

// next builds the snapshot for the tab of player at tick, from w, and
// remembers what it says. The first one is a keyframe.
func (v *tabView) next(w *world, player sim.PlayerID, tick uint32) ([]byte, error) {
	if v.known == nil {
		v.known = map[uint32]heard{}
		v.keyframe = true
	}
	if v.keyframe {
		clear(v.known)
	}
	if i, ok := w.players[player]; ok {
		v.centre = [2]int32{w.entities[i].X, w.entities[i].Y}
	}
	v.pass++
	s := protocol.Snapshot{Tick: tick, Keyframe: v.keyframe}

	home := cellOf(v.centre[0], v.centre[1])
	for dy := int32(-1); dy <= 1; dy++ {
		for dx := int32(-1); dx <= 1; dx++ {
			for _, i := range w.cells[cellKey{home.x + dx, home.y + dy}] {
				e := w.entities[i]
				old, seen := v.known[e.ID]
				radius := int64(interestEnterMM)
				if seen {
					radius = interestLeaveMM
				}
				if distance2(e, v.centre) > radius*radius && e.Player != uint32(player) {
					continue
				}
				switch {
				case !seen:
					s.Entered = append(s.Entered, e)
				default:
					if c, moved := changeOf(old.entity, e); moved {
						s.Changed = append(s.Changed, c)
					}
				}
				v.known[e.ID] = heard{entity: e, pass: v.pass}
			}
		}
	}

	// What is no longer in view: not met above. Go visits a map in random
	// order, so the ids are sorted: the same world gives the same message.
	for id, h := range v.known {
		if h.pass != v.pass {
			s.Left = append(s.Left, id)
			delete(v.known, id) // deleting while ranging over a map is allowed in Go
		}
	}
	slices.Sort(s.Left)

	v.keyframe = false
	return protocol.AppendSnapshot(nil, &s)
}

// distance2 is the squared distance, in mm², from e to the point c on the
// floor. Inside a 1 km map it stays far below an int64's limit.
func distance2(e protocol.Entity, c [2]int32) int64 {
	dx, dy := int64(e.X)-int64(c[0]), int64(e.Y)-int64(c[1])
	return dx*dx + dy*dy
}

// changeOf returns what changed between two versions of an entity a tab sees,
// and false if nothing did.
func changeOf(was, now protocol.Entity) (protocol.Change, bool) {
	c := protocol.Change{ID: now.ID}
	if now.X != was.X || now.Y != was.Y {
		c.Fields |= protocol.ChangedXY
		c.X, c.Y = now.X, now.Y
	}
	if now.Z != was.Z {
		c.Fields |= protocol.ChangedZ
		c.Z = now.Z
	}
	if now.Heading != was.Heading {
		c.Fields |= protocol.ChangedHeading
		c.Heading = now.Heading
	}
	if now.State != was.State {
		c.Fields |= protocol.ChangedState
		c.State = now.State
	}
	return c, c.Fields != 0
}
