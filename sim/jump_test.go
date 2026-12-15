package sim

import (
	"slices"
	"testing"

	"exodust/server/physics"
)

// The committed jump (jump.go, plan step 12).

// jumpContent is the test Z with the built-in prefabs, the Character's jump
// changed by change: say, without the die, to measure it.
func jumpContent(t *testing.T, change func(*MoverSpec)) *Content {
	t.Helper()
	specs := builtinPrefabs()
	change(specs[0].Mover)
	c, err := NewContent(ContentSpec{Level: testLevel, Prefabs: specs, Spawns: testZ.spawns})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// noDie takes the die out of a jump: always the same height, straight up.
func noDie(m *MoverSpec) { m.JumpSpreadMilli, m.JumpTiltMilliDeg = 0, 0 }

// moverOf returns a copy of player p's Character's Mover.
func moverOf(t *testing.T, s *State, p PlayerID) Mover {
	t.Helper()
	m := component(s, &s.movers, moverKind, s.players[p])
	if m == nil {
		t.Fatalf("player %d's Character has no Mover", p)
	}
	return *m
}

// tickOn ticks s once on content c with inputs.
func tickOn(c *Content, s *State, inputs ...Input) { Tick(c, s, inputs) }

// jumpNow presses Space for player p: down and up again before the tick.
func jumpNow(p PlayerID, keys Keys, yaw physics.Angle) Input {
	return Input{Kind: Hold, Player: p, Keys: keys, Pressed: KeyJump, Yaw: yaw}
}

func TestJumpReachesItsHeightAndLands(t *testing.T) {
	c := jumpContent(t, noDie)
	s := joinedOn(c, 1)
	if !moverOf(t, s, 1).Grounded {
		t.Fatal("the Character is not standing on the floor after joining")
	}
	tickOn(c, s, jumpNow(1, 0, 0))
	if !moverOf(t, s, 1).Airborne {
		t.Fatal("pressing Space on the floor didn't jump")
	}
	var highest physics.Fixed
	landed := 0
	for tick := 1; tick <= 90 && landed == 0; tick++ {
		tickOn(c, s)
		highest = max(highest, posOf(t, s, 1).Z)
		if !moverOf(t, s, 1).Airborne {
			landed = tick
		}
	}
	if h := physics.FromMM(1000); highest < h || highest-h > physics.FromMM(1) {
		t.Fatalf("climbed %d raw, want 1 m (%d raw) within 1 mm", highest, h)
	}
	if landed == 0 {
		t.Fatal("still jumping after 3 s")
	}
	if z := posOf(t, s, 1).Z; z != 0 {
		t.Fatalf("landed at height %d raw, want on the floor", z)
	}
}

func TestHoldingSpaceJumpsOnce(t *testing.T) {
	c := jumpContent(t, noDie)
	s := joinedOn(c, 1)
	tickOn(c, s, Input{Kind: Hold, Player: 1, Keys: KeyJump, Pressed: KeyJump})
	for range 120 { // 4 s, holding Space all along: one jump, then the floor
		tickOn(c, s)
	}
	if m := moverOf(t, s, 1); m.Airborne || posOf(t, s, 1).Z != 0 {
		t.Fatalf("holding Space kept jumping: jumping %v at height %d", m.Airborne, posOf(t, s, 1).Z)
	}
}

func TestNoControlInTheAir(t *testing.T) {
	c := jumpContent(t, noDie)
	s := joinedOn(c, 1)
	tickOn(c, s, jumpNow(1, 0, 0))
	start, _ := characterOf(t, s, 1)
	// Holding right, looking east, the whole way up and down: nothing moves
	// it sideways, and it doesn't turn.
	for range 20 {
		tickOn(c, s, Input{Kind: Hold, Player: 1, Keys: KeyRight, Yaw: physics.QuarterTurn})
		tr, _ := characterOf(t, s, 1)
		if !moverOf(t, s, 1).Airborne {
			break
		}
		if tr.Pos.X != start.Pos.X || tr.Pos.Y != start.Pos.Y || tr.Heading != start.Heading {
			t.Fatalf("in the air the keys moved or turned it: from %v facing %d to %v facing %d",
				start.Pos, start.Heading, tr.Pos, tr.Heading)
		}
	}
}

func TestARunUpCarriesThroughTheJump(t *testing.T) {
	c := jumpContent(t, noDie)
	s := joinedOn(c, 1)
	east := physics.QuarterTurn
	for range 6 { // full speed east
		tickOn(c, s, Input{Kind: Hold, Player: 1, Keys: KeyForward, Yaw: east})
	}
	tickOn(c, s, jumpNow(1, 0, east)) // jump, letting go of forward
	before := posOf(t, s, 1)
	tickOn(c, s)
	if step := posOf(t, s, 1).Sub(before); step.X != walkSpeed {
		t.Fatalf("in the air after a run-up: moved %d east in a tick, want the run's %d", step.X, walkSpeed)
	}
}

// aimOf returns where player p's Character aims in the air (jump.go).
func aimOf(t *testing.T, s *State, p PlayerID) physics.Angle {
	t.Helper()
	tr, ctl := characterOf(t, s, p)
	m := moverOf(t, s, p)
	return aimInTheAir(&ctl, &tr, &m)
}

func TestAimInTheAirStaysNearTheBodyAndTheLandingSplitsTheDifference(t *testing.T) {
	c := jumpContent(t, noDie)
	s := joinedOn(c, 1)
	start, _ := characterOf(t, s, 1)
	limit := physics.Angle(60_000 << 32 / fullTurnMilliDeg) // the built-in 60°
	tickOn(c, s, jumpNow(1, 0, start.Heading))
	wanted := start.Heading + physics.Degrees(170) // trying to look the other way round, 170° to the right of the body
	for moverOf(t, s, 1).Airborne {
		tickOn(c, s, Input{Kind: Hold, Player: 1, Yaw: wanted})
		if !moverOf(t, s, 1).Airborne {
			break
		}
		if aim := aimOf(t, s, 1); aim != start.Heading+limit {
			t.Fatalf("in the air the aim went %d from the body, want the 60° limit (%d)", aim-start.Heading, limit)
		}
		// The limit is worked out, never written back: the yaw stays what the
		// player asked for (known bug 1).
		if _, ctl := characterOf(t, s, 1); ctl.Yaw != wanted {
			t.Fatalf("in the air the player's yaw became %d, want what they sent (%d)", ctl.Yaw, wanted)
		}
	}
	if tr, _ := characterOf(t, s, 1); tr.Heading != start.Heading+limit/2 {
		t.Fatalf("after landing it faces %d from where it jumped, want halfway to the aim (%d)", tr.Heading-start.Heading, limit/2)
	}
}

func TestAnOwlLooksAnywhere(t *testing.T) {
	c := jumpContent(t, func(m *MoverSpec) { noDie(m); m.AirAimMilliDeg = halfTurnMilliDeg })
	s := joinedOn(c, 1)
	start, _ := characterOf(t, s, 1)
	tickOn(c, s, jumpNow(1, 0, start.Heading))
	back := start.Heading + physics.HalfTurn
	tickOn(c, s, Input{Kind: Hold, Player: 1, Yaw: back})
	if aim := aimOf(t, s, 1); aim != back {
		t.Fatalf("with no limit the aim was turned back to %d, want %d", aim, back)
	}
}

// Known bug 1 (2026-12-11): a phone's yaw is the way its stick points, and
// the page sends it again only when it changes. Running south, it jumps, and
// in the air the stick turns north, beyond the aim's 60° limit. Once it
// lands, the body must walk north, where the stick points: the limit in the
// air must not have changed the yaw the server keeps for it.
func TestAfterLandingTheStickWalksWhereItPoints(t *testing.T) {
	specs := builtinPrefabs()
	noDie(specs[0].Mover)
	c, err := NewContent(ContentSpec{
		Level:   mustLevel(slices.Repeat([]string{"#"}, 10), 3000), // 3 m wide, 30 m from north to south
		Prefabs: specs,
		Spawns:  []SpawnSpec{{XMM: 0, YMM: 0, HeadingMilliDeg: 180_000}}, // in the middle, facing south
	})
	if err != nil {
		t.Fatal(err)
	}
	s := joinedOn(c, 1)
	north, south := physics.Angle(0), physics.HalfTurn
	tickOn(c, s, Input{Kind: Hold, Player: 1, Keys: KeyForward, Yaw: south})
	tickOn(c, s, Input{Kind: Hold, Player: 1, Keys: KeyForward | KeyJump, Pressed: KeyJump, Yaw: south})
	tickOn(c, s, Input{Kind: Hold, Player: 1, Keys: KeyForward, Yaw: north}) // in the air, the stick turns north
	for range 60 {
		tickOn(c, s) // the server hears nothing more: nothing changed on the page
	}
	if moverOf(t, s, 1).Airborne {
		t.Fatal("still in the air after 2 s")
	}
	before := posOf(t, s, 1)
	tickOn(c, s)
	if step := posOf(t, s, 1).Sub(before); step.X != 0 || step.Y <= 0 {
		t.Fatalf("after landing, the stick held north walks %v per tick, want due north", step)
	}
}

// Known bug 3 (2026-12-11): a fall is as committed as a jump. Walking off a
// ledge, the legs stop pushing until the body lands.
func TestAFallIsCommittedLikeAJump(t *testing.T) {
	c := jumpContent(t, noDie)
	s := joinedOn(c, 1)
	tr := component(s, &s.transforms, transformKind, s.players[1])
	tr.Pos.Z = physics.FromInt(3) // over the floor, 3 m up: a fall of about 0.8 s
	tickOn(c, s)                  // the step that finds no ground
	if !moverOf(t, s, 1).Airborne {
		t.Fatal("a Character with no ground under it is not airborne")
	}
	start := posOf(t, s, 1)
	for range 10 { // holding east, looking east, while it falls: nothing moves it sideways
		tickOn(c, s, Input{Kind: Hold, Player: 1, Keys: KeyForward, Yaw: physics.QuarterTurn})
		if !moverOf(t, s, 1).Airborne {
			t.Fatal("landed too soon: the test's fall is too short")
		}
		if p := posOf(t, s, 1); p.X != start.X || p.Y != start.Y {
			t.Fatalf("falling, the keys moved it from %v to %v", start, p)
		}
	}
	if view, _ := s.View(s.players[1]); !view.Airborne {
		t.Fatal("the view of a falling Character doesn't say it is airborne")
	}
}

func TestSpacePressedJustBeforeLandingJumpsOnLanding(t *testing.T) {
	c := jumpContent(t, noDie)
	s := joinedOn(c, 1)
	tickOn(c, s, jumpNow(1, 0, 0))
	// How many ticks the jump lasts, from a copy.
	dry, ticks := s.Clone(), 0
	for moverOf(t, dry, 1).Airborne {
		tickOn(c, dry)
		ticks++
	}
	for range ticks - 3 {
		tickOn(c, s)
	}
	tickOn(c, s, jumpNow(1, 0, 0)) // 3 ticks early: in the air, so it waits in the buffer
	for range 4 {
		tickOn(c, s)
	}
	if !moverOf(t, s, 1).Airborne || posOf(t, s, 1).Z <= 0 {
		t.Fatal("Space pressed just before landing didn't jump on landing")
	}
}

func TestTheDieIsBoundedAndTheSameEveryRun(t *testing.T) {
	c := jumpContent(t, func(*MoverSpec) {}) // the built-in die: ±5 %, up to 5°
	m := c.Prefab(c.Character).Mover
	h, g := m.Jump.Height, physicsConfig.Gravity
	lo, hi := physics.Mul(h, physics.FromMM(950)), physics.Mul(h, physics.FromMM(1050))
	maxAside := physics.MulUnit(physics.JumpSpeed(hi, g), physics.Sin(m.Jump.Tilt))

	var lowest, highest physics.Fixed = hi * 2, 0
	for now := int64(1); now <= 2000; now++ {
		mover, body := *m, Body{}
		jump(&mover, &body, makeID(3, firstGen), now)
		again, body2 := *m, Body{}
		jump(&again, &body2, makeID(3, firstGen), now)
		if body != body2 {
			t.Fatalf("tick %d: the same jump came out %v and %v", now, body.Vel, body2.Vel)
		}
		top := physics.JumpTop(body.Vel.Z, g)
		lowest, highest = min(lowest, top), max(highest, top)
		// The tilt takes a little off the height (cos 5° = 0.996), never more.
		if top > hi+physics.FromMM(1) || top < physics.Mul(lo, physics.FromMM(990)) {
			t.Fatalf("tick %d: climbs %d raw, outside %d..%d", now, top, lo, hi)
		}
		aside := physics.Vec3{X: body.Vel.X, Y: body.Vel.Y}.Length()
		if aside > maxAside+2 {
			t.Fatalf("tick %d: %d raw sideways, more than a 5° tilt gives (%d)", now, aside, maxAside)
		}
	}
	// 2 000 jumps spread over most of the ±5 %.
	if lowest > physics.Mul(h, physics.FromMM(960)) || highest < physics.Mul(h, physics.FromMM(1040)) {
		t.Fatalf("2 000 jumps only climbed %d to %d raw: the die barely rolls", lowest, highest)
	}
}

func TestJumpLimitsInDesignData(t *testing.T) {
	ok := builtinPrefabs()[0].Mover
	for name, change := range map[string]func(*MoverSpec){
		"a negative height":  func(m *MoverSpec) { m.JumpHeightMM = -1 },
		"a height over 20 m": func(m *MoverSpec) { m.JumpHeightMM = 20_001 },
		"a spread over 50 %": func(m *MoverSpec) { m.JumpSpreadMilli = 501 },
		"a tilt over 45°":    func(m *MoverSpec) { m.JumpTiltMilliDeg = 45_001 },
		"an aim over 180°":   func(m *MoverSpec) { m.AirAimMilliDeg = 180_001 },
	} {
		m := *ok
		change(&m)
		if _, err := m.build(); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := ok.build(); err != nil {
		t.Fatalf("the built-in jump was refused: %v", err)
	}
}

func TestBodiesThatCantJumpDont(t *testing.T) {
	c := jumpContent(t, func(m *MoverSpec) { m.JumpHeightMM = 0 })
	s := joinedOn(c, 1)
	tickOn(c, s, jumpNow(1, 0, 0))
	if moverOf(t, s, 1).Airborne || posOf(t, s, 1).Z != 0 {
		t.Fatal("a Character with no jump height jumped")
	}
}

func TestAimWithinAndHalfway(t *testing.T) {
	north, d := physics.Angle(0), physics.Degrees
	cases := []struct{ aim, limit, want physics.Angle }{
		{d(30), d(60), d(30)},          // inside: untouched
		{d(90), d(60), d(60)},          // too far right
		{d(270), d(60), north - d(60)}, // too far left (-90°)
		{d(180), physics.HalfTurn, d(180)},
	}
	for _, k := range cases {
		if got := aimWithin(k.aim, north, k.limit); got != k.want {
			t.Errorf("aimWithin(%d, north, %d) = %d, want %d", k.aim, k.limit, got, k.want)
		}
	}
	// 40° on from 350° is 30°: halfway is 20° on, 10°, the short way round.
	if got, want := halfway(d(350), d(350)+d(40)), d(350)+d(20); got != want {
		t.Errorf("halfway between 350° and 30° = %d, want %d", got, want)
	}
}
