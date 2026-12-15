package physics

import "slices"

// Space holds the work space Step needs, so that stepping allocates nothing
// once its slices have grown. The game keeps one per world; its zero value is
// ready to use. It keeps nothing between steps that matters: the bodies are
// the world.
type Space struct {
	entries  []cellEntry // broadphase: the cells each body covers
	pairs    []pair      // pairs that may collide
	contacts []Contact   // what Step returns
	solids   []Solid     // the static world near one body
	hits     []Dir3      // the faces one body's move touched (slideHull)
	before   []Vec3      // positions before the move
	shift    []Vec3      // position corrections
}

// Step advances bodies by one tick (physics M1, M3 and M5):
//
//  1. Forces: gravity, damping and the speed cap change the velocities.
//  2. Contacts between bodies: a grid finds who might touch (broadphase), the
//     layers and filter say who may, the shapes say who does, or will within
//     this tick (narrowphase).
//  3. The solver: impulses so that touching bodies stop moving into each
//     other, split by mass, with friction and bounce.
//  4. The move: kinematic bodies go where their velocity says; dynamic ones
//     are swept against the static world (sweep.go), and lose the speed a
//     wall or a floor took.
//  5. Overlaps left between bodies are pushed apart, also swept against the
//     static world.
//
// It returns the contacts of the step: between bodies, and every hit of a
// body against the static world. The slice belongs to the Space: it is good
// until the next Step.
//
// Against the static world a body collides as its Bounds, so a capsule is
// square there. That keeps the sweep exact, so that no speed tunnels through
// a wall, and lets bodies slide across the joints between walls and floors
// without catching (Claude's option A, chosen by Sergio on 2026-12-04).
// Between bodies, capsules are round.
func (sp *Space) Step(bodies []Body, world StaticWorld, cfg Config, filter PairFilter) []Contact {
	sp.contacts = sp.contacts[:0]
	for i := range bodies {
		applyForces(&bodies[i], cfg)
	}
	sp.findPairs(bodies, cfg, filter)
	sp.makeContacts(bodies, cfg)
	sp.solve(bodies, cfg)

	sp.before = sp.before[:0]
	for i := range bodies {
		sp.before = append(sp.before, bodies[i].Pos)
	}
	for i := range bodies {
		sp.move(i, &bodies[i], world)
	}
	sp.separate(bodies, world, cfg)
	return sp.contacts
}

// applyForces is step 1 for one body: semi-implicit Euler, so the velocity
// changes here and the position, with the new velocity, in step 4.
func applyForces(b *Body, cfg Config) {
	if b.Kind != Dynamic {
		return
	}
	b.Vel.Z -= Mul(cfg.Gravity, b.GravityScale)
	if cfg.Damping != 0 {
		b.Vel = b.Vel.Sub(b.Vel.Scale(cfg.Damping))
	}
	b.Vel = capSpeed(b.Vel, cfg.MaxSpeed)
}

// capSpeed returns v, shortened to limit if it is longer. A limit of 0 or
// less is no limit.
func capSpeed(v Vec3, limit Fixed) Vec3 {
	if limit <= 0 || v.Length() <= limit {
		return v
	}
	d, _ := v.Normalize()
	return d.Scale(limit)
}

// move is step 4 for body i.
func (sp *Space) move(i int, b *Body, world StaticWorld) {
	if b.Kind == Static || b.Vel == (Vec3{}) {
		return
	}
	if b.Kind == Kinematic || !b.Solid {
		b.Pos = b.Pos.Add(b.Vel)
		return
	}
	bounds := b.Shape.Bounds()
	solids := world.SolidsNear(reachArea(bounds.Offset(b.Pos), b.Vel), sp.solids[:0])
	sp.solids = solids[:0] // kept for the next body; nothing else uses it before this one is done

	if allBoxes(solids) {
		pos, hit := slide(b.Pos, bounds, b.Vel, solids)
		// An axis cut short lost its speed to a wall or a floor: report the
		// hit, and stop along that axis.
		if hit[0] {
			sp.hitWorld(i, b, Dir3{X: -unitSign(b.Vel.X)}, b.Vel.X)
			b.Vel.X = 0
		}
		if hit[1] {
			sp.hitWorld(i, b, Dir3{Y: -unitSign(b.Vel.Y)}, b.Vel.Y)
			b.Vel.Y = 0
		}
		if hit[2] {
			sp.hitWorld(i, b, Dir3{Z: -unitSign(b.Vel.Z)}, b.Vel.Z)
			b.Vel.Z = 0
		}
		b.Pos = pos
		return
	}

	// A solid that is not a box is near: the sweep along the step. Each face
	// it touched takes the part of the speed that went into it, and that is
	// the hit.
	pos, hits := slideHull(b.Pos, bounds, b.Vel, solids, sp.hits[:0])
	for k, n := range hits {
		if slices.Contains(hits[:k], n) {
			continue // the same face twice: its speed is gone already
		}
		if into := n.Dot(b.Vel); into < 0 {
			sp.hitWorld(i, b, n, into)
			b.Vel = clip(b.Vel, n, into, 0)
		}
	}
	sp.hits = hits[:0]
	b.Pos = pos
}

// hitWorld reports body i hitting the static world at speed (along the
// normal): the impulse the world took is its mass times that speed.
func (sp *Space) hitWorld(i int, b *Body, n Dir3, speed Fixed) {
	var j Fixed
	if b.InvMass > 0 {
		j = Div(abs(speed), b.InvMass)
	}
	sp.contacts = append(sp.contacts, Contact{A: i, B: NoBody, Normal: n, Impulse: j})
}

// separate is step 5: bodies that still overlap by more than Slop are pushed
// apart by a share (Correction) of the rest, split by inverse mass, the
// lighter one moving more. This moves positions only, never velocities, so
// pushing apart adds no energy. Each push is swept against the static world,
// so nobody is pushed into a wall.
func (sp *Space) separate(bodies []Body, world StaticWorld, cfg Config) {
	if cap(sp.shift) < len(bodies) {
		sp.shift = make([]Vec3, len(bodies))
	} else {
		sp.shift = sp.shift[:len(bodies)]
		clear(sp.shift)
	}
	pushed := false
	for k := range sp.contacts {
		c := &sp.contacts[k]
		if c.B == NoBody {
			continue
		}
		a, b := &bodies[c.A], &bodies[c.B]
		if a.Zone || b.Zone {
			continue
		}
		ia, ib := invMass(a), invMass(b)
		if ia+ib == 0 {
			continue
		}
		// The overlap now: the depth found before the move, less how far the
		// two moved apart along the normal since.
		apart := c.Normal.Dot(a.Pos.Sub(sp.before[c.A]).Sub(b.Pos.Sub(sp.before[c.B])))
		over := c.Depth - apart - cfg.Slop
		if over <= 0 {
			continue
		}
		da, db := split(Mul(over, cfg.Correction), ia, ib)
		sp.shift[c.A] = sp.shift[c.A].Add(c.Normal.Scale(da))
		sp.shift[c.B] = sp.shift[c.B].Sub(c.Normal.Scale(db))
		pushed = true
	}
	if !pushed {
		return
	}
	for i := range bodies {
		b := &bodies[i]
		s := sp.shift[i]
		if s == (Vec3{}) || b.Kind != Dynamic {
			continue
		}
		if !b.Solid {
			b.Pos = b.Pos.Add(s)
			continue
		}
		bounds := b.Shape.Bounds()
		solids := world.SolidsNear(reachArea(bounds.Offset(b.Pos), s), sp.solids[:0])
		if allBoxes(solids) {
			b.Pos, _ = slide(b.Pos, bounds, s, solids)
		} else {
			var hits []Dir3
			b.Pos, hits = slideHull(b.Pos, bounds, s, solids, sp.hits[:0])
			sp.hits = hits[:0]
		}
		sp.solids = solids[:0]
	}
}
