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

// steer is phase 2: for each driven entity that walks, on the ground, the
// body turns to face where its driver looks (its yaw), TurnRate at most per
// tick, and its keys ask to walk that way or another, relative to it:
// forward, back, sideways. The character controller (physics.Walk) turns that
// into its velocity across the floor. A press of Space jumps instead.
//
// Facing where the driver looks keeps the camera behind the body, tied to it
// (Sergio, 2026-12-11, known bug 4 in exodustWeb's KNOWN_BUGS.md: the camera
// went round the body freely). Until then a body faced where it walked: S
// turned it towards the camera. A phone, whose camera always looks north,
// sends the way its stick points as the yaw (protocol version 7), so there
// it still faces where it walks.
//
// In the air, whether it jumped or fell (Airborne, set by jump and by move),
// none of that happens: it is committed (jump.go). Its legs don't push and it
// doesn't turn until it lands (Sergio, 2026-12-11, known bug 3: a fall off a
// ledge could be steered; acrobatics may come later, as abilities). On the
// tick after it lands, the body turns halfway to the aim, and walks again.
// A body that gravity doesn't pull (switched off, or not dynamic) never
// falls, so it is never in the air: it walks wherever it is, as on the
// ground. Its prefab's air control is not used any more.
//
// Landing (known bug 21, 2026-12-11): a press of Space made just before
// landing used to fire on the landing tick, so the ground never slowed the
// body and its legs never steered it, and jump after jump kept the first
// one's speed. Two styles fix it, both built for Sergio to test
// (components.go): Classic waits on the ground before the next jump; Dynamic
// jumps at once, but first gives the body, in one go, what its legs and the
// ground would have done had it stood a moment, and lets it brace (the brace
// key, Ctrl or C) to brake hard from a throw. Sergio's idea for the brace is
// that it costs some health; there is no health yet (known bug 19), so it
// costs nothing for now.
func steer(c *Content, s *State) {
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

		mover.Braking = false // until bracing below says otherwise; never in the air
		// Dead or stunned (since 2026-12-28): no legs and no will; on the ground it slows to a stop.
		if id := makeID(i, s.slots[i].gen); s.isDead(id) || s.hasStatus(c, id, c.stunned) {
			if mover.Grounded && !mover.Airborne {
				body.Vel = physics.Walk(body.Vel, physics.Dir3{}, mover.Walk, true)
			}
			continue
		}
		landed := false
		if mover.Airborne {
			if !mover.Grounded {
				continue // committed: no legs, no turning, until it lands
			}
			mover.Airborne = false
			mover.LandedAt = s.Counter
			tr.Heading = halfway(tr.Heading, aimInTheAir(ctl, tr, mover))
			landed = true
		}

		// Bracing (the Dynamic landing): the feet planted, no walking and no
		// jumping, and the ground takes speed fast. A press of Space waits in
		// the buffer.
		if mover.canBrace() && mover.Grounded && ctl.Held&KeyBrace != 0 {
			mover.Braking = body.floorSpeed() > brakingSpeed // still sliding: clients mark the floor
			body.Vel = physics.Walk(body.Vel, physics.Dir3{}, physics.Walker{Decel: mover.Landing.Brace}, true)
			if !landed {
				tr.Heading = turnToward(tr.Heading, ctl.Yaw, mover.TurnRate)
			}
			continue
		}

		// A jump leaves with the speed the body has: the ground takes nothing
		// on the tick it pushes off. Right after landing, the landing style
		// decides (components.go): Classic makes it wait on the ground,
		// Dynamic first gives it what its legs and the ground would have
		// done meanwhile.
		if mover.Grounded && mover.Jump.Height > 0 && body.Gravity && mover.mayJump(s.Counter) &&
			takePressWithin(ctl, KeyJump, s.Counter, mover.Jump.Buffer) {
			wish := wishOf(ctl)
			for range mover.gripLeft(s.Counter) {
				body.Vel = physics.Walk(body.Vel, wish, mover.Walk, true)
			}
			jump(mover, body, makeID(i, s.slots[i].gen), s.Counter)
			continue
		}

		if !landed { // landing was this tick's turn
			tr.Heading = turnToward(tr.Heading, ctl.Yaw, mover.TurnRate)
		}
		body.Vel = physics.Walk(body.Vel, wishOf(ctl), mover.Walk, true)
	}
}

// wishOf returns the way a driver's keys ask to walk, a unit vector on the
// floor, or the zero Dir3 when they ask for nothing.
func wishOf(ctl *Control) physics.Dir3 {
	if offset, ok := wishOffset(ctl.Held); ok {
		return physics.HeadingDir(ctl.Yaw + offset)
	}
	return physics.Dir3{}
}

// mayJump reports whether the Mover may jump at tick now as far as its
// landing goes: a Classic one only once it has stood Landing.Time on the
// ground since it last landed.
func (m *Mover) mayJump(now int64) bool {
	return m.Landing.Style != LandingClassic || m.LandedAt == 0 || now-m.LandedAt >= m.Landing.Time
}

// gripLeft returns how many ticks of legs and ground a Dynamic Mover's jump
// at tick now gets at once: so that, counting the ticks it already stood since
// it last landed, every jump within Landing.Grip of landing has had that much.
// Jumping on the landing tick gets them all; a tick later, one less.
func (m *Mover) gripLeft(now int64) int64 {
	if m.Landing.Style == LandingClassic || m.LandedAt == 0 {
		return 0
	}
	return max(m.Landing.Grip-(now-m.LandedAt), 0)
}

// brakingSpeed: a braced body sliding faster than this, 0.5 m/s, is braking
// (Mover.Braking), whatever threw it: a hit, a run, a push. Slower is left out,
// so the small speeds of bodies pressed against each other don't count.
var brakingSpeed = PerTick(physics.FromMM(500))

// canBrace reports whether the Mover braces when its driver holds KeyBrace:
// only with the Dynamic landing, and a braking of its own.
func (m *Mover) canBrace() bool {
	return m.Landing.Style != LandingClassic && m.Landing.Brace > 0
}

// floorSpeed returns how fast the body moves across the floor, in metres per
// tick.
func (b *Body) floorSpeed() physics.Fixed {
	return physics.Vec3{X: b.Vel.X, Y: b.Vel.Y}.Length()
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
// level's solids, floors and walls, and the map's pieces, pieces.go), and
// the new positions and velocities come back into the components. Static
// entities go too, so that the moving ones bump into them; the map's pieces
// cost nothing here, being part of the static world. Then the contacts say
// who stands on something, for the controller next tick.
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
	s.scratch.contacts = contacts                                          // for phase 4 (events.go): the zones' overlaps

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
	// Whatever gravity pulls and stands on nothing is in the air, jumping or
	// falling: committed until it lands (steer). Marked here, at the end of
	// the step that left the ground, so the snapshot of this tick says so.
	for k := range bodies {
		m := s.slots[owners[k]].rows[moverKind]
		if m >= 0 && bodies[k].Kind == physics.Dynamic && bodies[k].GravityScale != 0 && !s.movers.rows[m].Grounded {
			s.movers.rows[m].Airborne = true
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
