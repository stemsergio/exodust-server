package sim

import (
	"testing"

	"exodust/server/physics"
)

// Landing (known bug 21, 2026-12-11): a jump pressed in the air fired on the
// landing tick, so the ground never slowed the body nor its legs steered it.
// The two styles that fix it, Classic and Dynamic, and the brace.
//
// The numbers, worked out by hand for the built-in Character: its legs add
// 1 092 raw a tick towards its keys (15 m/s²), the ground takes 1 456 a tick
// when it asks for nothing (20 m/s²), a brace takes 4 369 (60 m/s²), and a
// throw of 10 m/s east is 21 845 raw a tick.

const throwSpeed = physics.Fixed(21_845) // 10 m/s, per tick

// landingContent is a corridor 30 m long (ten 3 m cells, x = -15..15 m), the
// built-in prefabs with the die off and the Character's landing changed by
// change, and one spawn point at the corridor's west end, facing east.
func landingContent(t *testing.T, change func(*MoverSpec)) *Content {
	t.Helper()
	specs := builtinPrefabs()
	noDie(specs[0].Mover)
	change(specs[0].Mover)
	c, err := NewContent(ContentSpec{
		Level:   mustLevel([]string{"##########"}, 3000),
		Prefabs: specs,
		Spawns:  []SpawnSpec{{XMM: -13_500, YMM: 0, HeadingMilliDeg: 90_000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// bodyOf returns player p's Character's Body, to change it.
func bodyOf(t *testing.T, s *State, p PlayerID) *Body {
	t.Helper()
	b := component(s, &s.bodies, bodyKind, s.players[p])
	if b == nil {
		t.Fatalf("player %d's Character has no Body", p)
	}
	return b
}

// thrown returns a world where player 1's Character, thrown east at 10 m/s,
// is 1 m up and falling, and how many ticks until the one it lands on, that
// one included (its steer finds the body on the ground).
func thrown(t *testing.T, c *Content) (*State, int) {
	t.Helper()
	s := joinedOn(c, 1)
	component(s, &s.transforms, transformKind, s.players[1]).Pos.Z = physics.FromInt(1)
	tickOn(c, s) // it leaves the ground
	if !moverOf(t, s, 1).Airborne {
		t.Fatal("lifted 1 m, the Character is not in the air")
	}
	bodyOf(t, s, 1).Vel.X = throwSpeed
	dry, ticks := s.Clone(), 0
	for moverOf(t, dry, 1).Airborne {
		tickOn(c, dry)
		ticks++
	}
	return s, ticks
}

// westAndJump is player 1 holding forward looking west, against the throw,
// and pressing Space.
func westAndJump() Input {
	return Input{Kind: Hold, Player: 1, Keys: KeyForward, Pressed: KeyJump, Yaw: 3 * physics.QuarterTurn}
}

func TestADynamicLandJumpBrakesAgainstTheThrowAndJumpsAtOnce(t *testing.T) {
	c := landingContent(t, func(m *MoverSpec) { m.Landing = "dynamic" })
	s, ticks := thrown(t, c)
	for range ticks - 3 {
		tickOn(c, s)
	}
	tickOn(c, s, westAndJump()) // 2 ticks before the landing tick: it waits in the buffer
	tickOn(c, s)
	tickOn(c, s) // the landing tick: it jumps
	if !moverOf(t, s, 1).Airborne || posOf(t, s, 1).Z <= 0 {
		t.Fatal("pressed just before landing, the dynamic Character didn't jump on landing")
	}
	// The grip: six ticks of legs (0.2 s) against the throw, at once.
	if got, want := bodyOf(t, s, 1).Vel.X, throwSpeed-6*1092; got != want {
		t.Fatalf("after the land-jump it flies east at %d raw a tick, want %d: the throw less 6 ticks of legs", got, want)
	}
}

func TestAClassicLandingWaitsBeforeTheJump(t *testing.T) {
	c := landingContent(t, func(m *MoverSpec) { m.Landing = "classic" })
	s, ticks := thrown(t, c)
	for range ticks - 3 {
		tickOn(c, s)
	}
	tickOn(c, s, westAndJump())
	tickOn(c, s)
	for k := range 3 { // the landing tick and the two after it: on the ground, walking west
		tickOn(c, s)
		if moverOf(t, s, 1).Airborne {
			t.Fatalf("%d ticks after landing the classic Character already jumped; it waits 3", k)
		}
	}
	tickOn(c, s) // 3 ticks after landing, the press still in the buffer (5 ticks old): it jumps
	if !moverOf(t, s, 1).Airborne {
		t.Fatal("after its landing time, the classic Character didn't take the waiting jump")
	}
	if got, want := bodyOf(t, s, 1).Vel.X, throwSpeed-3*1092; got != want {
		t.Fatalf("it jumped flying east at %d raw a tick, want %d: the throw less its 3 ticks of legs", got, want)
	}
}

func TestBracingBrakesHardAndMarksTheFloor(t *testing.T) {
	c := landingContent(t, func(m *MoverSpec) { m.Landing = "dynamic" })
	s := joinedOn(c, 1)
	bodyOf(t, s, 1).Vel.X = throwSpeed // thrown along the floor
	tickOn(c, s, Input{Kind: Hold, Player: 1, Keys: KeyBrace, Pressed: KeyJump, Yaw: physics.QuarterTurn})
	if got, want := bodyOf(t, s, 1).Vel.X, throwSpeed-4369; got != want {
		t.Fatalf("one tick braced it slides at %d raw a tick, want %d: 2 m/s less", got, want)
	}
	if view, _ := s.View(s.players[1]); !view.Braking {
		t.Fatal("sliding while braced, the view doesn't say it is braking")
	}
	if moverOf(t, s, 1).Airborne {
		t.Fatal("braced, it jumped")
	}
	for range 10 {
		tickOn(c, s)
	}
	if v := bodyOf(t, s, 1).Vel.X; v != 0 {
		t.Fatalf("after 11 ticks braced it still slides at %d raw a tick", v)
	}
	if view, _ := s.View(s.players[1]); view.Braking {
		t.Fatal("stopped, the view still says it is braking")
	}
}

func TestAClassicCharacterDoesNotBrace(t *testing.T) {
	c := landingContent(t, func(m *MoverSpec) { m.Landing = "classic" })
	s := joinedOn(c, 1)
	bodyOf(t, s, 1).Vel.X = throwSpeed
	tickOn(c, s, Input{Kind: Hold, Player: 1, Keys: KeyBrace})
	if got, want := bodyOf(t, s, 1).Vel.X, throwSpeed-1456; got != want {
		t.Fatalf("holding the brace key, a classic Character slides at %d raw a tick, want %d: the ground's usual braking", got, want)
	}
	if view, _ := s.View(s.players[1]); view.Braking {
		t.Fatal("a classic Character says it is braking")
	}
}

func TestTheJumpBufferIsThePrefabs(t *testing.T) {
	for _, tc := range []struct {
		early int // how many ticks before the landing tick Space is pressed
		jumps bool
	}{{2, true}, {4, false}} {
		c := landingContent(t, func(m *MoverSpec) { m.JumpBufferMilli = 100 }) // 3 ticks
		s, ticks := thrown(t, c)
		for range ticks - tc.early - 1 {
			tickOn(c, s)
		}
		tickOn(c, s, Input{Kind: Hold, Player: 1, Pressed: KeyJump, Yaw: physics.QuarterTurn})
		for range tc.early {
			tickOn(c, s)
		}
		if jumped := moverOf(t, s, 1).Airborne; jumped != tc.jumps {
			t.Errorf("Space %d ticks before landing, with a 3-tick buffer: jumped %v, want %v", tc.early, jumped, tc.jumps)
		}
	}
}

func TestLandingLimitsInDesignData(t *testing.T) {
	ok := builtinPrefabs()[0].Mover
	for name, change := range map[string]func(*MoverSpec){
		"an unknown landing":               func(m *MoverSpec) { m.Landing = "soft" },
		"a landing time over 1 s":          func(m *MoverSpec) { m.LandingTimeMilli = 1_001 },
		"a grip over 1 s":                  func(m *MoverSpec) { m.LandingGripMilli = 1_001 },
		"a negative brace":                 func(m *MoverSpec) { m.BraceDecelMM = -1 },
		"a jump buffer over half a second": func(m *MoverSpec) { m.JumpBufferMilli = 501 },
	} {
		m := *ok
		change(&m)
		if _, err := m.build(); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	m, err := ok.build()
	if err != nil {
		t.Fatal(err)
	}
	if l := m.Landing; l.Style != LandingDynamic || l.Time != 3 || l.Grip != 6 || l.Brace != 4369 || m.Jump.Buffer != 6 {
		t.Fatalf("the built-in landing reads as %+v and a buffer of %d, want dynamic, 3 and 6 ticks, 4 369 raw, 6 ticks", l, m.Jump.Buffer)
	}
}
