package main

// Brains: what drives the entities no player drives, the NPCs
// (../../ARCHITECTURE.md, section 10; plan step 7, 2026-12-05).
//
// A map gives a placed entity a brain (exodustWeb's MapDocument.cs, MapBrain;
// Sergio's choice of 2026-12-05, on Claude's options): it wanders near where it
// was placed, or patrols a route. Brains run outside the tick (Sergio's idea,
// 2026-12-03), in one goroutine per instance next to its loop (Sergio's
// choice of 2026-12-05):
//
//  1. After every tick the loop hands the host a frame: the tick, and where
//     each entity a brain drives stands (sim.State.View). A frame the host
//     hasn't taken yet is replaced by the newer one.
//  2. The host lets every brain think on the frame. What a brain asks for
//     (keys and yaw) goes into an atomic value, the way a tab leaves its
//     player's keys (ws.go).
//  3. At the next tick the loop reads those values and turns each change into
//     a Hold input addressed to the entity (Sergio's choice: by entity): the
//     same input a player's keys become.
//
// So a brain reacts one tick late, like a player, and a slow brain makes its
// NPC late, never the world. A brain that panics is switched off, and its NPC
// stops.
//
// Brains may use floats and randomness: they live outside the tick, and only
// their inputs reach sim (recorded, those replay the game exactly). Each
// brain's randomness is seeded from its map and its place in it, so the same
// map behaves the same way.

import (
	"fmt"
	"log"
	"math"
	"math/rand/v2"
	"sync/atomic"

	"exodust/server/physics"
	"exodust/server/sim"
)

// The limits of brains, twins of exodustWeb's MapRules (MinWanderRadiusMetres
// and the rest): Claude's defaults of 2026-12-05.
const (
	minWanderRadiusMM = 500
	maxWanderRadiusMM = 100_000
	maxBrainWaitMilli = 60_000 // thousandths of a second
	minRoutePoints    = 2
	maxRoutePoints    = 64
)

// How brains walk (Claude's defaults of 2026-12-05).
const (
	arriveMetres = 0.4              // this close to a point counts as there
	stuckTicks   = 2 * sim.TickRate // this long without getting stuckMetres closer: give that point up
	stuckMetres  = 0.1
	wanderTries  = 8 // random points tried, over the floor, before standing at home
)

// brainKind says what a brain does.
type brainKind uint8

const (
	wanderBrain brainKind = iota + 1 // walks to random points within a radius of home
	patrolBrain                      // walks its route, point after point
)

// point is a point on the floor, in metres: x east, y north.
type point struct{ x, y float64 }

// brainSpec is a brain as its map describes it, checked.
type brainSpec struct {
	kind   brainKind
	wait   int64   // ticks it stands still at each point it reaches
	radius float64 // wander: metres from home
	route  []point // patrol
	loop   bool    // patrol: from the last point straight to the first; false: back along the route
}

// placedBrain is a brain and the placed entity it drives.
type placedBrain struct {
	placement int   // the entity's place among the map's entities: sim.PlacedEntity(placement)
	home      point // where the map put it
	spec      brainSpec
}

// brainsOf reads the brains of a map's entities (doc) and checks them against
// the map's content c, with the rules of exodustWeb's MapDocument.BrainProblem.
// It keeps only those whose entity can walk (a Body, a Control and a Mover):
// on anything else a brain's inputs would change nothing, and saving a prefab
// must never break a map, so such a brain is not an error.
func brainsOf(doc mapDocument, c *sim.Content) ([]placedBrain, error) {
	var brains []placedBrain
	for i, e := range doc.Entities {
		if e.Brain == nil {
			continue
		}
		spec, err := e.Brain.spec(c.Level)
		if err != nil {
			return nil, fmt.Errorf("entity %d: brain: %w", i+1, err)
		}
		placed := c.Placed[i]
		if p := c.Prefab(placed.Prefab); p.Body == nil || p.Control == nil || p.Mover == nil {
			continue
		}
		brains = append(brains, placedBrain{
			placement: i,
			home:      point{metres(placed.Pos.X), metres(placed.Pos.Y)},
			spec:      spec,
		})
	}
	return brains, nil
}

// spec checks a brain's document, on level lv.
func (b brainDoc) spec(lv *sim.Level) (brainSpec, error) {
	var r reader
	var spec brainSpec
	waitMilli := r.milli(b.Wait, "brain", "wait", optional)
	switch b.Kind {
	case "wander":
		spec.kind = wanderBrain
		radiusMM := r.milli(b.Radius, "brain", "radius", required)
		if r.err == nil && (radiusMM < minWanderRadiusMM || radiusMM > maxWanderRadiusMM) {
			return brainSpec{}, fmt.Errorf("a wandering radius is %d to %d mm, not %d", minWanderRadiusMM, maxWanderRadiusMM, radiusMM)
		}
		spec.radius = float64(radiusMM) / 1000
	case "patrol":
		spec.kind = patrolBrain
		if len(b.Route) < minRoutePoints || len(b.Route) > maxRoutePoints {
			return brainSpec{}, fmt.Errorf("a route has %d to %d points, not %d", minRoutePoints, maxRoutePoints, len(b.Route))
		}
		for j, p := range b.Route {
			x := r.milli(p.X, "route", "x", required)
			y := r.milli(p.Y, "route", "y", required)
			if r.err != nil {
				break
			}
			if !overFloorMM(lv, x, y) {
				return brainSpec{}, fmt.Errorf("route point %d, at (%d, %d) mm, is not over the floor", j+1, x, y)
			}
			spec.route = append(spec.route, point{float64(x) / 1000, float64(y) / 1000})
		}
		spec.loop = b.Loop == nil || *b.Loop
	default:
		return brainSpec{}, fmt.Errorf("there is no brain %q", b.Kind)
	}
	if r.err != nil {
		return brainSpec{}, r.err
	}
	if waitMilli < 0 || waitMilli > maxBrainWaitMilli {
		return brainSpec{}, fmt.Errorf("a wait is 0 to %d thousandths of a second, not %d", maxBrainWaitMilli, waitMilli)
	}
	spec.wait = waitMilli * sim.TickRate / 1000 // seconds -> ticks, rounded down
	return spec, nil
}

// overFloorMM reports whether the point (x, y), in mm, is over a floor cell
// of lv. The range is checked before converting, so no number overflows.
func overFloorMM(lv *sim.Level, x, y int64) bool {
	if x < -sim.MaxSideMM || x > sim.MaxSideMM || y < -sim.MaxSideMM || y > sim.MaxSideMM {
		return false
	}
	_, ground := lv.GroundAt(physics.FromMM(x), physics.FromMM(y))
	return ground
}

// ----------------------------------------------------------------- the brains at work

// brain is one placed brain at work. Only the host's goroutine touches it,
// but for intent, which the loop reads.
type brain struct {
	placedBrain
	entity sim.EntityID
	level  *sim.Level // read only: a level never changes while it is played
	rng    *rand.Rand

	// What it asks for now, keys << 32 | yaw: written by the host, read by
	// the loop at every tick.
	intent atomic.Uint64

	going     bool          // walking to target
	target    point         // where it is walking to
	next      int           // patrol: the route point after target
	step      int           // patrol: +1 or -1, the way along the route
	waitUntil int64         // the tick it may set off again
	best      float64       // the nearest it has been to target, in metres
	bestAt    int64         // the tick it got that near
	yaw       physics.Angle // where it looks: the way it last walked
	broken    bool          // it panicked: it thinks no more
}

// think decides what the brain asks for at tick, standing at at: the keys to
// hold and where to look. It walks straight to its target; there, or stuck on
// the way (a wall, a crowd), it stands still for its wait and picks the next.
func (b *brain) think(tick int64, at point) (sim.Keys, physics.Angle) {
	if tick < b.waitUntil {
		return 0, b.yaw
	}
	if !b.going {
		b.target = b.pick()
		b.going = true
		b.best, b.bestAt = math.Inf(1), tick
	}
	d := math.Hypot(b.target.x-at.x, b.target.y-at.y)
	switch {
	case d <= arriveMetres:
		b.rest(tick)
		return 0, b.yaw
	case d < b.best-stuckMetres:
		b.best, b.bestAt = d, tick
	case tick-b.bestAt > stuckTicks:
		b.rest(tick) // give that point up, as if it had got there
		return 0, b.yaw
	}
	b.yaw = headingTo(at, b.target)
	return sim.KeyForward, b.yaw
}

// rest stops the walk: the brain stands still from tick for its wait.
func (b *brain) rest(tick int64) {
	b.going = false
	b.waitUntil = tick + b.spec.wait
}

// pick returns the next point to walk to.
func (b *brain) pick() point {
	if b.spec.kind == patrolBrain {
		p := b.spec.route[b.next]
		b.advance()
		return p
	}
	// Wander: a random point within the radius of home (uniform over the
	// disc: the square root spreads them evenly), over the floor.
	for range wanderTries {
		angle := b.rng.Float64() * 2 * math.Pi
		r := b.spec.radius * math.Sqrt(b.rng.Float64())
		p := point{b.home.x + r*math.Sin(angle), b.home.y + r*math.Cos(angle)}
		if overFloorMM(b.level, int64(math.Round(p.x*1000)), int64(math.Round(p.y*1000))) {
			return p
		}
	}
	return b.home
}

// advance moves a patrol on to the following route point: round in a
// circle, or back and forth along the route.
func (b *brain) advance() {
	n := len(b.spec.route)
	if b.spec.loop {
		b.next = (b.next + 1) % n
		return
	}
	if b.next+b.step < 0 || b.next+b.step >= n {
		b.step = -b.step
	}
	b.next += b.step
}

// headingTo returns the compass heading from one point to another
// (../../COORDINATES.md): 0 north, a quarter turn east. A heading h points
// along (sin h, cos h), hence atan2(dx, dy).
func headingTo(from, to point) physics.Angle {
	turns := math.Atan2(to.x-from.x, to.y-from.y) / (2 * math.Pi) // -0.5 to 0.5
	if turns < 0 {
		turns++
	}
	return physics.Angle(uint64(turns * (1 << 32))) // a whole turn wraps to 0
}

// ----------------------------------------------------------------- the host

// brainHost runs the brains of one instance in a goroutine of its own.
type brainHost struct {
	brains []*brain
	frames chan brainFrame // room for one: only the loop sends, only the host receives
	done   <-chan struct{} // the instance's: closed when its loop ends

	sent []uint64 // what sim was last told each brain asks for; only the loop touches it
}

// brainFrame is what the brains see after a tick.
type brainFrame struct {
	tick  int64
	where []brainSight // one per brain, in the order of brainHost.brains
}

// brainSight is where a brain's entity stands.
type brainSight struct {
	at    point
	alive bool // false: its entity is gone
}

// newBrainHost returns the host of m's brains for an instance whose loop
// ends with done; nil when m has none, and then nothing runs for them.
func newBrainHost(m playedMap, done <-chan struct{}) *brainHost {
	if len(m.brains) == 0 {
		return nil
	}
	h := &brainHost{frames: make(chan brainFrame, 1), done: done, sent: make([]uint64, len(m.brains))}
	for _, pb := range m.brains {
		h.brains = append(h.brains, &brain{
			placedBrain: pb,
			entity:      sim.PlacedEntity(pb.placement),
			level:       m.content.Level,
			rng:         rand.New(rand.NewPCG(uint64(m.id)<<32|uint64(uint32(m.revision)), uint64(pb.placement))),
			step:        1,
		})
	}
	return h
}

// run is the host's goroutine: it lets the brains think on every frame the
// loop hands over, until the instance ends.
func (h *brainHost) run() {
	for {
		select {
		case f := <-h.frames:
			h.think(f)
		case <-h.done:
			return
		}
	}
}

// think lets every brain decide on frame f. A brain that panics is switched
// off and its entity stops: one broken brain must not take the others, or the
// world, down with it.
func (h *brainHost) think(f brainFrame) {
	for i, b := range h.brains {
		if !b.broken {
			b.decide(f.tick, f.where[i])
		}
	}
}

// decide is one brain's turn at thinking, with a panic caught.
func (b *brain) decide(tick int64, sight brainSight) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("brains: the brain of map entity %d broke and stops: %v", b.placement+1, r)
			b.broken = true
			b.intent.Store(0)
		}
	}()
	if !sight.alive {
		b.intent.Store(0)
		return
	}
	keys, yaw := b.think(tick, sight.at)
	b.intent.Store(uint64(keys)<<32 | uint64(yaw))
}

// see hands the host where its brains' entities stand after a tick. The loop
// calls it after every tick, and it never waits: a frame the host hasn't
// taken yet is replaced by this newer one.
func (h *brainHost) see(s *sim.State) {
	if h == nil {
		return
	}
	f := brainFrame{tick: s.Counter, where: make([]brainSight, len(h.brains))}
	for i, b := range h.brains {
		if v, ok := s.View(b.entity); ok {
			f.where[i] = brainSight{at: point{metres(v.Pos.X), metres(v.Pos.Y)}, alive: true}
		}
	}
	select {
	case <-h.frames: // the host is still busy: drop the older frame
	default:
	}
	h.frames <- f // can't block: only this goroutine sends, and there is room now
}

// appendInputs adds a Hold input for every brain whose wish changed since sim
// was last told, addressed to its entity. The loop calls it at every tick,
// before sim.Tick, as it does appendHeldChanges for the players.
func (h *brainHost) appendInputs(inputs []sim.Input) []sim.Input {
	if h == nil {
		return inputs
	}
	for i, b := range h.brains {
		intent := b.intent.Load()
		if intent == h.sent[i] {
			continue
		}
		h.sent[i] = intent
		inputs = append(inputs, sim.Input{
			Kind:   sim.Hold,
			Entity: b.entity,
			Keys:   sim.Keys(intent >> 32),
			Yaw:    physics.Angle(uint32(intent)),
		})
	}
	return inputs
}
