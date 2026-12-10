package sim

import "exodust/server/physics"

// Phases 2 and 3 of the tick: from the held keys to a velocity (the character
// controller), and from the velocities to new positions (the physics engine).

// physicsConfig is how physics behaves in every instance (PHYSICS.md,
// section 0 and 2.9), converted once from seconds to ticks.
var physicsConfig = physics.Config{
	Gravity:     PerTick(PerTick(physics.FromMM(9810))), // 9.81 m/s²: 714 raw per tick²
	MaxSpeed:    PerTick(physics.FromInt(40)),           // 40 m/s, the external cap
	BounceSpeed: PerTick(physics.FromInt(1)),            // impacts under 1 m/s don't bounce
	Iterations:  4,
	Slop:        physics.FromMM(10),  // 1 cm of overlap is left alone, against jitter
	Correction:  physics.FromMM(800), // 80 % of the rest is pushed out each tick
	CellSize:    physics.FromInt(2),  // the broadphase's 2 m grid
}

// groundNormal is cos 45° in Unit: a contact pushing up at least this
// steeply is ground to stand on; anything flatter is a wall (PHYSICS.md 2.12).
const groundNormal physics.Unit = 759_250_125

// wishOffsets turns held keys into the way they ask to walk, as a turn from
// where the player looks: [right+1][forward+1], with right and forward each
// -1, 0 or 1. Forward is no turn, right a quarter turn, back a half, left
// three quarters, the diagonals in between; [1][1] asks for nothing.
var wishOffsets = [3][3]physics.Angle{
	{physics.Degrees(225), physics.Degrees(270), physics.Degrees(315)}, // left: back-left, left, forward-left
	{physics.HalfTurn, 0, 0}, // neither: back, nothing, forward
	{physics.Degrees(135), physics.QuarterTurn, physics.Degrees(45)}, // right: back-right, right, forward-right
}

// wishOffset returns the way held keys ask to walk, as a turn from where the
// player looks, and false if they ask for nothing (no keys, or only opposite
// ones: forward and back cancel out, as left and right do).
func wishOffset(held Keys) (physics.Angle, bool) {
	right := axis(held&KeyRight != 0, held&KeyLeft != 0)
	forward := axis(held&KeyForward != 0, held&KeyBack != 0)
	if right == 0 && forward == 0 {
		return 0, false
	}
	return wishOffsets[right+1][forward+1], true
}

// axis is 1 when only plus is held, -1 when only minus is, and 0 otherwise.
func axis(plus, minus bool) int {
	switch {
	case plus && !minus:
		return 1
	case minus && !plus:
		return -1
	}
	return 0
}

// steer is phase 2: for each driven entity that walks, its keys and its yaw
// become the way it asks to walk; the character controller (physics.Walk)
// turns that into its velocity across the floor, and the entity turns
// towards that way, TurnRate at most per tick. Asking for nothing keeps
// where it faces. Standing on something, a press of Space jumps instead.
//
// In the middle of a jump (jump.go) none of that happens: the aim is only
// kept within the body's AirAim. On the tick after it lands, the body turns
// halfway to the aim, and walks again.
func steer(s *State) {
	for r := range s.controls.rows {
		ctl := &s.controls.rows[r]
		i := s.controls.owners[r]
		rows := s.slots[i].rows
		b, m := rows[bodyKind], rows[moverKind]
		if b < 0 || m < 0 {
			continue // driven, but nothing to walk with
		}
		mover := &s.movers.rows[m]
		body := &s.bodies.rows[b]
		tr := &s.transforms.rows[rows[transformKind]]

		if mover.Jumping {
			ctl.Yaw = aimWithin(ctl.Yaw, tr.Heading, mover.Jump.AirAim)
			if !mover.Grounded {
				continue // committed: no legs, no turning, until it lands
			}
			mover.Jumping = false
			tr.Heading = halfway(tr.Heading, ctl.Yaw)
		}

		// A jump leaves with the speed the body has: the ground takes nothing
		// on the tick it pushes off.
		if mover.Grounded && mover.Jump.Height > 0 && body.Gravity && takePress(ctl, KeyJump, s.Counter) {
			jump(mover, body, makeID(i, s.slots[i].gen), s.Counter)
			continue
		}

		var wish physics.Dir3
		if offset, ok := wishOffset(ctl.Held); ok {
			heading := ctl.Yaw + offset
			wish = physics.HeadingDir(heading)
			tr.Heading = turnToward(tr.Heading, heading, mover.TurnRate)
		}
		body.Vel = physics.Walk(body.Vel, wish, mover.Walk, mover.Grounded)
	}
}

// turnToward returns heading turned toward target the shorter way round, by
// at most rate.
func turnToward(heading, target, rate physics.Angle) physics.Angle {
	diff := int32(target - heading) // the signed turn: from minus half a turn to plus half
	switch {
	case diff > int32(rate):
		return heading + rate
	case diff < -int32(rate):
		return heading - rate
	}
	return target
}

// move is phase 3: every entity with a body goes to the physics engine as a
// physics.Body, the engine steps them all against the static world (the
// level's walls and floor, and the map's pieces, pieces.go), and the new
// positions and velocities come back into the components. Static entities go
// too, so that the moving ones bump into them; the map's pieces cost nothing
// here, being part of the static world. Then the contacts say who stands on
// something, for the controller next tick.
//
// The contacts are phase 4's input too, once there are rules that use them
// (damage, physics M7).
func move(c *Content, s *State) {
	bodies := s.scratch.bodies[:0]
	owners := s.scratch.owners[:0]
	for r := range s.bodies.rows {
		b := &s.bodies.rows[r]
		i := s.bodies.owners[r]
		rows := s.slots[i].rows
		pb := physics.Body{
			Kind:    b.Mode,
			Pos:     s.transforms.rows[rows[transformKind]].Pos,
			Vel:     b.Vel,
			InvMass: b.InvMass,
		}
		if b.Gravity {
			pb.GravityScale = physics.One
		}
		if col := rows[colliderKind]; col >= 0 {
			cl := &s.colliders.rows[col]
			pb.Shape = cl.Shape
			pb.Friction, pb.Restitution = cl.Friction, cl.Restitution
			pb.Layer, pb.Mask = uint32(cl.Layer), uint32(cl.Mask)
			pb.Solid = cl.Active && !cl.Zone
			pb.Zone = cl.Active && cl.Zone
		}
		bodies = append(bodies, pb)
		owners = append(owners, i)
	}

	contacts := s.scratch.space.Step(bodies, c.static, physicsConfig, nil) // no pair rules yet: the ghost rule comes later

	for k := range bodies {
		rows := s.slots[owners[k]].rows
		s.transforms.rows[rows[transformKind]].Pos = bodies[k].Pos
		s.bodies.rows[rows[bodyKind]].Vel = bodies[k].Vel
		if m := rows[moverKind]; m >= 0 {
			s.movers.rows[m].Grounded = false
		}
	}
	// Standing on something: a push up at least groundNormal steep, from the
	// ground (a hit with NoBody) or from a body underneath.
	for _, ct := range contacts {
		if ct.Impulse <= 0 {
			continue
		}
		if ct.Normal.Z >= groundNormal {
			s.ground(owners[ct.A])
		}
		if ct.B != physics.NoBody && -ct.Normal.Z >= groundNormal {
			s.ground(owners[ct.B])
		}
	}
	s.scratch.bodies, s.scratch.owners = bodies, owners
}

// ground marks the entity in slot i as standing on something, if it walks.
func (s *State) ground(i uint32) {
	if m := s.slots[i].rows[moverKind]; m >= 0 {
		s.movers.rows[m].Grounded = true
	}
}
