package sim

import "exodust/server/physics"

// World rules: phase 5 of the tick, laws of the world that apply every tick
// whatever anyone does (../ARCHITECTURE.md, section 10). Later they will be
// configured from data by name ("plate opens door X"); for now there is the
// world edge.

// How far outside the map something may be before the world edge deals with
// it: 1 m beyond the grid on every side, 10 m below the floor, 1 km above.
const (
	edgeMarginMM = 1_000
	edgeFloorMM  = 10_000
	edgeCeilMM   = 1_000_000
)

// worldEdge keeps everything inside the map. Whatever ends a tick outside
// its box (see the margins above) is dealt with: a driven entity, like a
// Character, goes back to a spawn point, standing still; anything else is
// removed. Nothing can switch this rule off: it is neither a wall nor an
// entity, and no switch or mask reaches it (decision A of 2026-12-04, and
// Sergio's idea of a "safer" map border). Where a driven entity lands:
// Claude's default, a spawn point picked by its slot, the same every time.
//
// Since 2026-12-11 the map's walls have no end (world.go), so nothing that
// collides leaves the map any more; this rule stays as the net under them
// (Sergio: "the respawn stays"), for what doesn't collide and for whatever a
// map places outside its floor.
func worldEdge(c *Content, s *State) {
	lv := c.Level
	west := physics.FromMM(lv.westMM() - edgeMarginMM)
	east := physics.FromMM(lv.westMM() + int64(lv.width)*lv.cellMM + edgeMarginMM)
	north := physics.FromMM(lv.northMM() + edgeMarginMM)
	south := physics.FromMM(lv.northMM() - int64(lv.depth)*lv.cellMM - edgeMarginMM)
	floor, ceil := physics.FromMM(-edgeFloorMM), physics.FromMM(edgeCeilMM)

	var gone []EntityID // collected first: removing moves rows around under the loop
	for r := range s.transforms.rows {
		p := s.transforms.rows[r].Pos
		if p.X >= west && p.X <= east && p.Y >= south && p.Y <= north && p.Z >= floor && p.Z <= ceil {
			continue
		}
		i := s.transforms.owners[r]
		sl := &s.slots[i]
		if sl.rows[controlKind] < 0 {
			gone = append(gone, makeID(i, sl.gen))
			continue
		}
		s.transforms.rows[r].Pos = c.Spawns[int(i)%len(c.Spawns)].Pos
		if b := sl.rows[bodyKind]; b >= 0 {
			s.bodies.rows[b].Vel = physics.Vec3{}
		}
		if m := sl.rows[moverKind]; m >= 0 { // standing at the spawn, as when it spawned (entity.go)
			s.movers.rows[m].Grounded, s.movers.rows[m].Airborne = true, false
		}
	}
	for _, id := range gone {
		s.despawn(id)
	}
}
