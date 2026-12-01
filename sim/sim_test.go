package sim

import (
	"slices"
	"testing"
)

// joined returns a fresh world where player p has just joined. Being the first
// chair, it stands at spawnPoints[0]: the centre of cell 0,0, at (-3, -1.5) m.
func joined(p PlayerID) State {
	return Tick(State{}, []Input{{Kind: Join, Player: p}})
}

// holding returns s after n ticks of player p holding keys. The Hold input
// goes in on the first of those ticks.
func holding(s State, p PlayerID, keys Keys, n int) State {
	s = Tick(s, []Input{{Kind: Hold, Player: p, Keys: keys}})
	for i := 1; i < n; i++ {
		s = Tick(s, nil)
	}
	return s
}

// run returns s after n ticks with no inputs.
func run(s State, n int) State {
	for i := 0; i < n; i++ {
		s = Tick(s, nil)
	}
	return s
}

// equal compares two states. States can't use ==, because they contain a slice.
func equal(a, b State) bool {
	return a.Counter == b.Counter && slices.Equal(a.Chairs, b.Chairs)
}

// ----------------------------------------------------------------- ticking

func TestTickIncrementsCounter(t *testing.T) {
	s := State{}
	for i := int64(1); i <= 3; i++ {
		s = Tick(s, nil)
		if s.Counter != i {
			t.Fatalf("after %d ticks: got Counter=%d, want %d", i, s.Counter, i)
		}
	}
}

func TestTickIsDeterministic(t *testing.T) {
	in := []Input{{Kind: Hold, Player: 1, Keys: KeyUp | KeyRight}}
	a, b := joined(1), joined(1)
	if !equal(Tick(a, in), Tick(b, in)) {
		t.Fatal("same state and inputs produced different results")
	}
}

func TestTickDoesNotChangeItsInput(t *testing.T) {
	s := joined(1)
	before := s.Chairs[0]
	_ = Tick(s, []Input{{Kind: Hold, Player: 1, Keys: KeyRight}})
	if s.Counter != 1 || s.Chairs[0] != before {
		t.Fatalf("Tick changed the caller's state: counter %d, chair %+v -> %+v", s.Counter, before, s.Chairs[0])
	}
}

// ----------------------------------------------------------------- joining and leaving

func TestFirstChairSpawnsInTheFirstCell(t *testing.T) {
	s := joined(7)
	want := []Chair{{Player: 7, X: FromMM(-3000), Z: FromMM(-1500)}}
	if !slices.Equal(s.Chairs, want) {
		t.Fatalf("got %+v, want %+v", s.Chairs, want)
	}
}

func TestChairsSpawnApart(t *testing.T) {
	s := Tick(State{}, []Input{{Kind: Join, Player: 1}, {Kind: Join, Player: 2}})
	if len(s.Chairs) != 2 {
		t.Fatalf("got %d chairs, want 2", len(s.Chairs))
	}
	a, b := s.Chairs[0], s.Chairs[1]
	if a.X == b.X && a.Z == b.Z {
		t.Fatal("both chairs spawned in the same place")
	}
}

func TestChairsStaySortedByPlayer(t *testing.T) {
	s := Tick(State{}, []Input{{Kind: Join, Player: 5}, {Kind: Join, Player: 2}, {Kind: Join, Player: 9}})
	var got []PlayerID
	for _, c := range s.Chairs {
		got = append(got, c.Player)
	}
	if want := []PlayerID{2, 5, 9}; !slices.Equal(got, want) {
		t.Fatalf("players in order %v, want %v", got, want)
	}
}

func TestJoinTwiceKeepsOneChair(t *testing.T) {
	s := Tick(joined(1), []Input{{Kind: Join, Player: 1}})
	if len(s.Chairs) != 1 {
		t.Fatalf("got %d chairs, want 1", len(s.Chairs))
	}
}

// leftAfter returns a world where player 1 walked right for `walk` ticks,
// then lost the connection.
func leftAfter(walk int) State {
	s := holding(joined(1), 1, KeyRight, walk)
	return Tick(s, []Input{{Kind: Leave, Player: 1}})
}

func TestLeaveKeepsTheChairStillInTheWorld(t *testing.T) {
	s := leftAfter(10)
	if len(s.Chairs) != 1 {
		t.Fatalf("got %d chairs after leaving, want 1 (waiting for its player)", len(s.Chairs))
	}
	x := s.Chairs[0].X
	s = run(s, 30)
	if c := s.Chairs[0]; c.X != x || c.Held != 0 {
		t.Fatalf("disconnected chair moved or still holds keys: X %d -> %d, Held %04b", x, c.X, c.Held)
	}
}

func TestReconnectInTimeKeepsThePosition(t *testing.T) {
	s := leftAfter(10)
	where := s.Chairs[0]
	s = run(s, ReconnectTicks-2) // still inside the window
	s = Tick(s, []Input{{Kind: Join, Player: 1}})
	if len(s.Chairs) != 1 {
		t.Fatalf("got %d chairs, want 1", len(s.Chairs))
	}
	if c := s.Chairs[0]; c.X != where.X || c.Z != where.Z || c.DisconnectedAt != 0 {
		t.Fatalf("got %+v, want the same chair back at (%d, %d), connected", c, where.X, where.Z)
	}
}

func TestChairIsRemovedWhenTheWindowEnds(t *testing.T) {
	s := leftAfter(10)
	s = run(s, ReconnectTicks)
	if len(s.Chairs) != 0 {
		t.Fatalf("got %d chairs after %d ticks disconnected, want 0", len(s.Chairs), ReconnectTicks)
	}
	s = Tick(s, []Input{{Kind: Join, Player: 1}}) // too late: a new chair at the spawn
	spawn := spawnPoints[0]
	if c := s.Chairs[0]; c.X != spawn.X || c.Z != spawn.Z {
		t.Fatalf("late rejoin at (%d, %d), want the spawn (%d, %d)", c.X, c.Z, spawn.X, spawn.Z)
	}
}

func TestLeaveDropsBufferedPresses(t *testing.T) {
	s := tap(joined(1), 1, KeyUp)
	s = Tick(s, []Input{{Kind: Leave, Player: 1}})
	c := s.Chairs[0]
	if takePress(&c, KeyUp, s.Counter) {
		t.Fatal("a disconnected player's press was still usable")
	}
}

func TestInputsForPlayersWithoutAChairChangeNothing(t *testing.T) {
	s := joined(1)
	got := Tick(s, []Input{{Kind: Hold, Player: 2, Keys: KeyRight}, {Kind: Leave, Player: 3}})
	if !slices.Equal(got.Chairs, s.Chairs) {
		t.Fatalf("chairs changed: %+v -> %+v", s.Chairs, got.Chairs)
	}
}

// ----------------------------------------------------------------- moving

func TestHoldMovesEveryTickUntilReleased(t *testing.T) {
	start := joined(1)
	x0 := start.Chairs[0].X
	s := holding(start, 1, KeyRight, 10)
	if got, want := s.Chairs[0].X-x0, 10*chairStep; got != want {
		t.Fatalf("after 10 ticks moved %d, want %d", got, want)
	}
	s = holding(s, 1, 0, 10)
	if got, want := s.Chairs[0].X-x0, 10*chairStep; got != want {
		t.Fatalf("kept moving after release: moved %d, want %d", got, want)
	}
}

func TestArrowDirections(t *testing.T) {
	cases := []struct {
		keys         Keys
		wantX, wantZ Fixed // how far one tick moves the chair
	}{
		{KeyRight, chairStep, 0},
		{KeyLeft, -chairStep, 0},
		{KeyUp, 0, -chairStep}, // up = away from the camera = -Z
		{KeyDown, 0, chairStep},
		{KeyLeft | KeyRight, 0, 0}, // opposite arrows cancel out
		{KeyUp | KeyDown, 0, 0},
		{KeyUp | KeyRight, chairDiagonalStep, -chairDiagonalStep},
	}
	for _, tc := range cases {
		start := joined(1)
		c := holding(start, 1, tc.keys, 1).Chairs[0]
		dx, dz := c.X-start.Chairs[0].X, c.Z-start.Chairs[0].Z
		if dx != tc.wantX || dz != tc.wantZ {
			t.Errorf("keys %04b: moved (%d, %d), want (%d, %d)", tc.keys, dx, dz, tc.wantX, tc.wantZ)
		}
	}
}

func TestDiagonalIsNotFaster(t *testing.T) {
	straight := int64(chairStep) * int64(chairStep)
	diagonal := 2 * int64(chairDiagonalStep) * int64(chairDiagonalStep)
	// Rounding toward zero makes the diagonal a hair shorter, never longer.
	if diagonal > straight || straight-diagonal > straight/1000 {
		t.Fatalf("diagonal step² = %d, straight step² = %d: more than 0.1%% apart", diagonal, straight)
	}
}

// ----------------------------------------------------------------- the Z level
// The expected numbers below are read off the drawing in world.go, in mm, and
// written out by hand: they are not taken from buildWalls, so they test it.
// The chair starts at the centre of cell 0,0: (-3000, -1500).

func TestTheZHasTenWalls(t *testing.T) {
	// Cell 0,0: far, near, left. Cell 0,1: far, right. Cell 1,1: near, left.
	// Cell 1,2: far, near, right. Every other side faces another floor cell.
	if len(walls) != 10 {
		t.Fatalf("got %d walls, want 10", len(walls))
	}
}

func TestEachArrowStopsAtItsWall(t *testing.T) {
	fp := chairFootprint
	cases := []struct {
		name         string
		keys         Keys
		wantX, wantZ Fixed
	}{
		// Right: across cell 0,1 to its right side (x = 1.5 m).
		{"right", KeyRight, FromMM(1500) - fp.MaxX, FromMM(-1500)},
		// Left: the left side of cell 0,0 (x = -4.5 m).
		{"left", KeyLeft, FromMM(-4500) - fp.MinX, FromMM(-1500)},
		// Up: the far wall (z = -3 m).
		{"up", KeyUp, FromMM(-3000), FromMM(-3000) - fp.MinZ},
		// Down: the step under cell 0,0 (z = 0), where cell 1,0 is empty.
		{"down", KeyDown, FromMM(-3000), FromMM(0) - fp.MaxZ},
	}
	for _, tc := range cases {
		c := holding(joined(1), 1, tc.keys, 200).Chairs[0]
		if c.X != tc.wantX || c.Z != tc.wantZ {
			t.Errorf("%s: stopped at (%d, %d), want (%d, %d)", tc.name, c.X, c.Z, tc.wantX, tc.wantZ)
		}
	}
}

func TestDiagonalSlidesAcrossTheJointIntoTheCorner(t *testing.T) {
	// Up and right from cell 0,0: the chair hits the far wall, then slides
	// along it, across the joint between the far walls of cells 0,0 and 0,1,
	// into the far right corner of cell 0,1.
	c := holding(joined(1), 1, KeyUp|KeyRight, 300).Chairs[0]
	wantX := FromMM(1500) - chairFootprint.MaxX
	wantZ := FromMM(-3000) - chairFootprint.MinZ
	if c.X != wantX || c.Z != wantZ {
		t.Fatalf("stopped at (%d, %d), want the corner (%d, %d)", c.X, c.Z, wantX, wantZ)
	}
}

func TestChairCanTravelTheWholeZ(t *testing.T) {
	// Right along the top row, down through the middle column (it fits: the
	// opening is 3 m and the chair 0.58 m), then right along the bottom row
	// into the last cell.
	s := holding(joined(1), 1, KeyRight, 200)
	s = holding(s, 1, KeyDown, 200)
	s = holding(s, 1, KeyRight, 200)
	c := s.Chairs[0]
	wantX := FromMM(4500) - chairFootprint.MaxX // right side of cell 1,2
	wantZ := FromMM(3000) - chairFootprint.MaxZ // near wall
	if c.X != wantX || c.Z != wantZ {
		t.Fatalf("ended at (%d, %d), want the near right corner of cell 1,2 (%d, %d)", c.X, c.Z, wantX, wantZ)
	}
}

func TestTouchingIsNotOverlapping(t *testing.T) {
	a := Rect{MinX: 0, MaxX: One, MinZ: 0, MaxZ: One}
	b := Rect{MinX: One, MaxX: 2 * One, MinZ: 0, MaxZ: One} // shares a's right edge
	if overlaps(a, b) {
		t.Fatal("rectangles that only touch count as overlapping")
	}
}

func TestOverlapsIsSymmetric(t *testing.T) {
	rects := append(slices.Clone(walls), chairFootprint, chairFootprint.At(FromMM(1300), 0), Rect{})
	for _, a := range rects {
		for _, b := range rects {
			if overlaps(a, b) != overlaps(b, a) {
				t.Fatalf("overlaps(%+v, %+v) != overlaps(%+v, %+v)", a, b, b, a)
			}
		}
	}
}

// ----------------------------------------------------------------- held vs pressed, input buffer

// tap returns s after one tick in which player p pressed keys (and may have
// released them already: Keys is empty).
func tap(s State, p PlayerID, keys Keys) State {
	return Tick(s, []Input{{Kind: Hold, Player: p, Pressed: keys}})
}

func TestTapIsStampedWithItsTick(t *testing.T) {
	s := tap(joined(1), 1, KeyUp)
	if got := s.Chairs[0].LastPress[0]; got != s.Counter {
		t.Fatalf("KeyUp press stamped at tick %d, want %d", got, s.Counter)
	}
}

func TestHoldingWithoutANewPressStampsNothing(t *testing.T) {
	s := holding(joined(1), 1, KeyRight, 5)
	if s.Chairs[0].LastPress != [8]int64{} {
		t.Fatalf("holding recorded presses: %v", s.Chairs[0].LastPress)
	}
}

func TestBufferedPressIsUsedOnlyOnce(t *testing.T) {
	s := tap(joined(1), 1, KeyUp)
	c := s.Chairs[0]
	if !takePress(&c, KeyUp, s.Counter) {
		t.Fatal("a fresh press was not available")
	}
	if takePress(&c, KeyUp, s.Counter) {
		t.Fatal("the same press was used twice")
	}
}

func TestBufferedPressWaitsBufferTicksThenExpires(t *testing.T) {
	s := tap(joined(1), 1, KeyUp)
	for i := 1; i < BufferTicks; i++ { // the last tick still inside the window
		s = Tick(s, nil)
	}
	c := s.Chairs[0]
	if !takePress(&c, KeyUp, s.Counter) {
		t.Fatalf("press gone after %d ticks, want it kept for %d", BufferTicks-1, BufferTicks)
	}

	s = Tick(s, nil) // one more: the window is over
	c = s.Chairs[0]
	if takePress(&c, KeyUp, s.Counter) {
		t.Fatalf("press still usable after %d ticks", BufferTicks)
	}
}

func TestTakePressOnlyTakesTheAskedKey(t *testing.T) {
	s := tap(joined(1), 1, KeyUp|KeyRight)
	c := s.Chairs[0]
	if !takePress(&c, KeyRight, s.Counter) || !takePress(&c, KeyUp, s.Counter) {
		t.Fatal("two keys pressed together should both be available")
	}
}

// ----------------------------------------------------------------- random walk

// onTheFloor reports whether r lies entirely on the floor: inside the grid,
// and overlapping no empty cell.
func onTheFloor(r Rect) bool {
	minX, _, minZ, _ := cellBoundsMM(0, 0)
	_, maxX, _, maxZ := cellBoundsMM(len(levelRows)-1, len(levelRows[0])-1)
	if r.MinX < FromMM(minX) || r.MaxX > FromMM(maxX) || r.MinZ < FromMM(minZ) || r.MaxZ > FromMM(maxZ) {
		return false
	}
	for row := range len(levelRows) {
		for col := range len(levelRows[row]) {
			if !isFloor(row, col) && overlaps(r, rectMM(cellBoundsMM(row, col))) {
				return false
			}
		}
	}
	return true
}

// A long random walk: the held arrows change every 7 ticks for 20 000 ticks,
// and after every tick the chair must be outside every wall and on the floor
// of the Z. "Random" from a fixed seed, so the test does the same thing every
// run. This is the test that catches mistakes at the Z's inside corners.
func TestRandomWalkStaysInsideTheZ(t *testing.T) {
	s := joined(1)
	seed := uint32(12345)
	for i := 0; i < 20000; i++ {
		var in []Input
		if i%7 == 0 {
			seed = seed*1664525 + 1013904223 // a classic pseudo-random step; uint32 wraps around
			in = []Input{{Kind: Hold, Player: 1, Keys: Keys(seed >> 28)}} // top 4 bits: any mix of arrows
		}
		s = Tick(s, in)

		c := s.Chairs[0]
		body := chairFootprint.At(c.X, c.Z)
		for _, w := range walls {
			if overlaps(body, w) {
				t.Fatalf("tick %d: chair at (%d, %d) is inside a wall", i, c.X, c.Z)
			}
		}
		if !onTheFloor(body) {
			t.Fatalf("tick %d: chair at (%d, %d) left the floor", i, c.X, c.Z)
		}
	}
}
