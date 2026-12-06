package physics

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// testConfig is the game's settings at 30 ticks per second (sim/move.go).
var testConfig = Config{
	Gravity:     714,          // 9.81 m/s²
	MaxSpeed:    FromMM(1333), // 40 m/s
	BounceSpeed: FromMM(33),   // 1 m/s
	Iterations:  4,
	Slop:        FromMM(10),
	Correction:  FromMM(800),
	CellSize:    FromInt(2),
}

// person returns a 60 kg capsule, 0.5 m across and 0.52 m tall, standing at (x, y).
func person(x, y Fixed) Body {
	return Body{
		Kind:         Dynamic,
		Pos:          Vec3{X: x, Y: y},
		Shape:        Capsule(FromMM(250), FromMM(520)),
		InvMass:      Div(One, FromInt(60)),
		GravityScale: One,
		Layer:        1,
		Mask:         1,
		Solid:        true,
	}
}

// run steps bodies n times in world, with testConfig and no filter, and
// returns the last step's contacts.
func run(bodies []Body, world StaticWorld, n int) []Contact {
	var sp Space
	var contacts []Contact
	for range n {
		contacts = sp.Step(bodies, world, testConfig, nil)
	}
	return contacts
}

// ----------------------------------------------------------------- M1: motion

// M1's "done when": a 10 m drop takes 43 ticks (1.433 s; the formula says
// 1.428 s, and the tick of difference is the integrator, not fixed point).
func TestDropTenMetresTakes43Ticks(t *testing.T) {
	bodies := []Body{person(0, 0)}
	bodies[0].Pos.Z = FromInt(10)
	var sp Space
	for tick := 1; tick <= 43; tick++ {
		sp.Step(bodies, testWorld{ground: true}, testConfig, nil)
		if tick == 42 && bodies[0].Pos.Z <= 0 {
			t.Fatal("on the ground after 42 ticks, want 43")
		}
	}
	if b := bodies[0]; b.Pos.Z != 0 || b.Vel.Z != 0 {
		t.Fatalf("after 43 ticks: z = %d, falling at %d; want on the ground, still", b.Pos.Z, b.Vel.Z)
	}
}

func TestStandingStaysStill(t *testing.T) {
	bodies := []Body{person(0, 0)}
	contacts := run(bodies, testWorld{ground: true}, 100)
	if bodies[0].Pos != (Vec3{}) || bodies[0].Vel != (Vec3{}) {
		t.Fatalf("a body standing on the ground moved: at %v, moving %v", bodies[0].Pos, bodies[0].Vel)
	}
	// The ground holds it up every tick, and that is reported.
	if len(contacts) != 1 || contacts[0].B != NoBody || contacts[0].Normal != (Dir3{Z: UnitOne}) || contacts[0].Impulse <= 0 {
		t.Fatalf("got contacts %+v, want the ground holding it up", contacts)
	}
}

func TestNothingOutrunsTheSpeedCap(t *testing.T) {
	b := person(0, 0)
	b.GravityScale = 0
	b.Vel = Vec3{X: FromInt(100), Y: FromInt(100)}
	bodies := []Body{b}
	run(bodies, testWorld{}, 1)
	if speed := bodies[0].Vel.Length(); speed > testConfig.MaxSpeed+1 {
		t.Errorf("moving at %d, over the cap %d", speed, testConfig.MaxSpeed)
	}
	if moved := bodies[0].Pos.Length(); moved > testConfig.MaxSpeed+1 {
		t.Errorf("moved %d in one tick, over the cap %d", moved, testConfig.MaxSpeed)
	}
}

// ----------------------------------------------------------------- M3: collisions

// M3's "done when": the heavier body pushes the lighter one, in proportion
// to their masses.
func TestTheHeavierPushesTheLighter(t *testing.T) {
	heavy, light := person(FromMM(-600), 0), person(FromMM(600), 0)
	heavy.InvMass, light.InvMass = Div(One, FromInt(100)), Div(One, FromInt(50))
	heavy.GravityScale, light.GravityScale = 0, 0
	heavy.Vel.X, light.Vel.X = FromMM(50), FromMM(-50)
	bodies := []Body{heavy, light}
	run(bodies, testWorld{}, 30)

	// They stick together (no bounce) and keep their momentum:
	// (100 × 0.05 − 50 × 0.05) / 150 = 0.0167 m per tick, the heavy one's way.
	want := FromMM(50) / 3
	for i, b := range bodies {
		if d := b.Vel.X - want; d < -8 || d > 8 {
			t.Errorf("body %d moves at %d, want %d (±8)", i, b.Vel.X, want)
		}
	}
	if gap := bodies[1].Pos.X - bodies[0].Pos.X; gap < FromMM(500)-testConfig.Slop {
		t.Errorf("they overlap: centres %d apart, want at least %d", gap, FromMM(500)-testConfig.Slop)
	}
}

func TestBodiesBlockEachOther(t *testing.T) {
	// Two people walking into each other, as players holding arrows: every
	// tick they ask for their walking speed again. Neither gets past.
	walk := FromMM(67)
	bodies := []Body{person(FromInt(-1), 0), person(FromInt(1), 0)}
	var sp Space
	for range 90 {
		bodies[0].Vel.X, bodies[1].Vel.X = walk, -walk
		sp.Step(bodies, testWorld{ground: true}, testConfig, nil)
		if bodies[0].Pos.X >= bodies[1].Pos.X {
			t.Fatalf("one walked through the other: %d and %d", bodies[0].Pos.X, bodies[1].Pos.X)
		}
	}
	if gap := bodies[1].Pos.X - bodies[0].Pos.X; gap < FromMM(500)-testConfig.Slop {
		t.Fatalf("they overlap: centres %d apart, want at least %d", gap, FromMM(500)-testConfig.Slop)
	}
}

// M3's "done when": a crowd of 264 standing shoulder to shoulder jitters less
// than 1 cm.
func TestACrowdAtRestStaysStill(t *testing.T) {
	var bodies []Body
	spacing := FromMM(490) // 1 cm into each other: the slop
	for row := range 12 {
		for col := range 22 {
			bodies = append(bodies, person(Fixed(col)*spacing, Fixed(row)*spacing))
		}
	}
	var sp Space
	for range 60 {
		sp.Step(bodies, testWorld{ground: true}, testConfig, nil)
	}
	settled := make([]Vec3, len(bodies))
	for i := range bodies {
		settled[i] = bodies[i].Pos
	}
	for range 30 {
		sp.Step(bodies, testWorld{ground: true}, testConfig, nil)
	}
	for i := range bodies {
		if moved := bodies[i].Pos.Sub(settled[i]).Length(); moved >= FromMM(10) {
			t.Fatalf("body %d moved %d raw in 30 ticks at rest, want under 1 cm", i, moved)
		}
	}
}

func TestBodiesOnTheSameSpotPartWays(t *testing.T) {
	bodies := []Body{person(0, 0), person(0, 0)}
	run(bodies, testWorld{ground: true}, 90)
	if d := bodies[0].Pos.Sub(bodies[1].Pos).Length(); d < FromMM(500)-2*testConfig.Slop {
		t.Fatalf("still only %d apart after 90 ticks, want about %d", d, FromMM(500))
	}
}

func TestKinematicBodiesPushAndAreNotPushed(t *testing.T) {
	pusher := Body{
		Kind:  Kinematic,
		Pos:   Vec3{X: FromInt(-1)},
		Vel:   Vec3{X: FromMM(50)},
		Shape: Capsule(FromMM(250), FromMM(520)),
		Layer: 1,
		Mask:  1,
		Solid: true,
	}
	bodies := []Body{pusher, person(0, 0)}
	run(bodies, testWorld{ground: true}, 60)
	if b := bodies[0]; b.Vel.X != FromMM(50) || b.Pos.X != FromInt(-1)+60*FromMM(50) {
		t.Fatalf("the kinematic body was slowed or moved off course: at %d, moving %d", b.Pos.X, b.Vel.X)
	}
	if gap := bodies[1].Pos.X - bodies[0].Pos.X; gap < FromMM(500)-testConfig.Slop {
		t.Fatalf("the pushed body is %d from the pusher, want at least %d", gap, FromMM(500)-testConfig.Slop)
	}
}

func TestWallsStopBodiesAndTakeTheirSpeed(t *testing.T) {
	bodies := []Body{person(0, 0)}
	world := testWorld{walls: []Box{thinWall}, ground: true}
	var sp Space
	var hits []Contact
	for range 30 {
		bodies[0].Vel.X = FromMM(67) // it keeps walking into the wall
		for _, c := range sp.Step(bodies, world, testConfig, nil) {
			if c.B == NoBody && c.Normal.X != 0 {
				hits = append(hits, c)
			}
		}
	}
	if want := FromMM(1000) - FromMM(250); bodies[0].Pos.X != want || bodies[0].Vel.X != 0 {
		t.Fatalf("at x = %d moving %d, want stopped at %d", bodies[0].Pos.X, bodies[0].Vel.X, want)
	}
	if len(hits) == 0 || hits[0].Normal != (Dir3{X: -UnitOne}) || hits[0].Impulse <= 0 {
		t.Fatalf("got hits %+v, want the wall pushing back west", hits)
	}
}

func TestStepIsDeterministic(t *testing.T) {
	r := rand.New(rand.NewPCG(13, 14))
	var a []Body
	for range 40 {
		p := person(FromMM(r.Int64N(8000)-4000), FromMM(r.Int64N(8000)-4000))
		p.Vel = Vec3{X: FromMM(r.Int64N(200) - 100), Y: FromMM(r.Int64N(200) - 100)}
		a = append(a, p)
	}
	b := slices.Clone(a)
	world := testWorld{walls: []Box{thinWall}, ground: true}
	run(a, world, 200)
	run(b, world, 200)
	if !slices.Equal(a, b) {
		t.Fatal("the same bodies and steps ended differently")
	}
}

// ----------------------------------------------------------------- M5: collision rules

// collisionCourse returns two bodies heading at each other on a plane with
// no gravity: after 30 ticks they have passed each other, unless something
// stopped them.
func collisionCourse() []Body {
	a, b := person(FromInt(-1), 0), person(FromInt(1), 0)
	a.GravityScale, b.GravityScale = 0, 0
	a.Vel.X, b.Vel.X = FromMM(100), FromMM(-100)
	return []Body{a, b}
}

func TestLayersDecideWhoCollides(t *testing.T) {
	bodies := collisionCourse()
	bodies[0].Layer, bodies[0].Mask = 1, 1
	bodies[1].Layer, bodies[1].Mask = 2, 2 // neither has the other's layer
	run(bodies, testWorld{}, 30)
	if bodies[0].Pos.X <= bodies[1].Pos.X {
		t.Fatal("bodies whose layers ignore each other collided")
	}

	bodies = collisionCourse()
	bodies[1].Layer, bodies[1].Mask = 2, 1|2 // b wants a, but a doesn't want b: still no
	run(bodies, testWorld{}, 30)
	if bodies[0].Pos.X <= bodies[1].Pos.X {
		t.Fatal("a one-sided mask made them collide")
	}
}

func TestThePairFilterLetsAPairThrough(t *testing.T) {
	bodies := collisionCourse()
	var sp Space
	ghosts := func(a, b int) bool { return false } // the two are ghosts to each other
	for range 30 {
		sp.Step(bodies, testWorld{}, testConfig, ghosts)
	}
	if bodies[0].Pos.X <= bodies[1].Pos.X {
		t.Fatal("a pair the filter refused collided")
	}
}

func TestZonesDetectWithoutPushing(t *testing.T) {
	zone := Body{Kind: Static, Shape: BoxOf(BoxMM(-1000, 1000, -1000, 1000, 0, 2000)), Layer: 1, Mask: 1, Zone: true}
	walker := person(FromInt(-3), 0)
	walker.GravityScale = 0
	walker.Vel.X = FromMM(100)
	bodies := []Body{zone, walker}
	var sp Space
	inside := 0
	for range 60 {
		for _, c := range sp.Step(bodies, testWorld{}, testConfig, nil) {
			if c.A == 0 && c.B == 1 {
				inside++
			}
		}
		if bodies[1].Vel.X != FromMM(100) {
			t.Fatalf("the zone pushed the walker: moving %d", bodies[1].Vel.X)
		}
	}
	if inside == 0 {
		t.Fatal("the zone never reported the walker inside it")
	}
}
