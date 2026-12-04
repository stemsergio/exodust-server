package sim

import (
	"slices"
	"strings"
	"testing"
)

// testLevel is the Tetris Z with 3 m cells: the grid spans x = -4.5..4.5 m
// (west to east) and y = -3..3 m (south to north); world.go draws the same Z
// with 5 m cells. The expected numbers in the tests below come from it.
// Axes: X east, Y north (../COORDINATES.md).
var testLevel = mustLevel([]string{"##.", ".##"}, 3000)

func mustLevel(rows []string, cellMM int64) *Level {
	lv, err := NewLevel(LevelConfig{Rows: rows, CellMM: cellMM})
	if err != nil {
		panic(err)
	}
	return lv
}

// allWalls returns every wall of lv, from every cell.
func allWalls(lv *Level) []Rect {
	var all []Rect
	for _, cellWalls := range lv.walls {
		all = append(all, cellWalls...)
	}
	return all
}

// joined returns a fresh world where player p has just joined. Being the first
// chair, it stands at the first spawn: the centre of cell 0,0, at (-3, +1.5) m.
func joined(p PlayerID) State {
	return Tick(testLevel, State{}, []Input{{Kind: Join, Player: p}})
}

// holding returns s after n ticks of player p holding keys. The Hold input
// goes in on the first of those ticks.
func holding(s State, p PlayerID, keys Keys, n int) State {
	s = Tick(testLevel, s, []Input{{Kind: Hold, Player: p, Keys: keys}})
	for i := 1; i < n; i++ {
		s = Tick(testLevel, s, nil)
	}
	return s
}

// run returns s after n ticks with no inputs.
func run(s State, n int) State {
	for i := 0; i < n; i++ {
		s = Tick(testLevel, s, nil)
	}
	return s
}

// tap returns s after one tick in which player p pressed keys (and may have
// released them already: Keys is empty).
func tap(s State, p PlayerID, keys Keys) State {
	return Tick(testLevel, s, []Input{{Kind: Hold, Player: p, Pressed: keys}})
}

// equal compares two states. States can't use ==, because they contain a slice.
func equal(a, b State) bool {
	return a.Counter == b.Counter && slices.Equal(a.Chairs, b.Chairs)
}

// ----------------------------------------------------------------- ticking

func TestTickIncrementsCounter(t *testing.T) {
	s := State{}
	for i := int64(1); i <= 3; i++ {
		s = Tick(testLevel, s, nil)
		if s.Counter != i {
			t.Fatalf("after %d ticks: got Counter=%d, want %d", i, s.Counter, i)
		}
	}
}

func TestTickIsDeterministic(t *testing.T) {
	in := []Input{{Kind: Hold, Player: 1, Keys: KeyUp | KeyRight}}
	a, b := joined(1), joined(1)
	if !equal(Tick(testLevel, a, in), Tick(testLevel, b, in)) {
		t.Fatal("same state and inputs produced different results")
	}
}

func TestTickDoesNotChangeItsInput(t *testing.T) {
	s := joined(1)
	before := s.Chairs[0]
	_ = Tick(testLevel, s, []Input{{Kind: Hold, Player: 1, Keys: KeyRight}})
	if s.Counter != 1 || s.Chairs[0] != before {
		t.Fatalf("Tick changed the caller's state: counter %d, chair %+v -> %+v", s.Counter, before, s.Chairs[0])
	}
}

// ----------------------------------------------------------------- joining and leaving

func TestFirstChairSpawnsInTheFirstCell(t *testing.T) {
	s := joined(7)
	want := []Chair{{Player: 7, X: FromMM(-3000), Y: FromMM(1500)}}
	if !slices.Equal(s.Chairs, want) {
		t.Fatalf("got %+v, want %+v", s.Chairs, want)
	}
}

func TestChairsSpawnApart(t *testing.T) {
	s := Tick(testLevel, State{}, []Input{{Kind: Join, Player: 1}, {Kind: Join, Player: 2}})
	if len(s.Chairs) != 2 {
		t.Fatalf("got %d chairs, want 2", len(s.Chairs))
	}
	a, b := s.Chairs[0], s.Chairs[1]
	if a.X == b.X && a.Y == b.Y {
		t.Fatal("both chairs spawned in the same place")
	}
}

func TestChairsStaySortedByPlayer(t *testing.T) {
	s := Tick(testLevel, State{}, []Input{{Kind: Join, Player: 5}, {Kind: Join, Player: 2}, {Kind: Join, Player: 9}})
	var got []PlayerID
	for _, c := range s.Chairs {
		got = append(got, c.Player)
	}
	if want := []PlayerID{2, 5, 9}; !slices.Equal(got, want) {
		t.Fatalf("players in order %v, want %v", got, want)
	}
}

func TestJoinTwiceKeepsOneChair(t *testing.T) {
	s := Tick(testLevel, joined(1), []Input{{Kind: Join, Player: 1}})
	if len(s.Chairs) != 1 {
		t.Fatalf("got %d chairs, want 1", len(s.Chairs))
	}
}

// leftAfter returns a world where player 1 walked east for `walk` ticks,
// then lost the connection.
func leftAfter(walk int) State {
	s := holding(joined(1), 1, KeyRight, walk)
	return Tick(testLevel, s, []Input{{Kind: Leave, Player: 1}})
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
	s = Tick(testLevel, s, []Input{{Kind: Join, Player: 1}})
	if len(s.Chairs) != 1 {
		t.Fatalf("got %d chairs, want 1", len(s.Chairs))
	}
	if c := s.Chairs[0]; c.X != where.X || c.Y != where.Y || c.DisconnectedAt != 0 {
		t.Fatalf("got %+v, want the same chair back at (%d, %d), connected", c, where.X, where.Y)
	}
}

func TestChairIsRemovedWhenTheWindowEnds(t *testing.T) {
	s := leftAfter(10)
	s = run(s, ReconnectTicks)
	if len(s.Chairs) != 0 {
		t.Fatalf("got %d chairs after %d ticks disconnected, want 0", len(s.Chairs), ReconnectTicks)
	}
	s = Tick(testLevel, s, []Input{{Kind: Join, Player: 1}}) // too late: a new chair at the spawn
	spawn := testLevel.spawns[0]
	if c := s.Chairs[0]; c.X != spawn.X || c.Y != spawn.Y {
		t.Fatalf("late rejoin at (%d, %d), want the spawn (%d, %d)", c.X, c.Y, spawn.X, spawn.Y)
	}
}

func TestLeaveDropsBufferedPresses(t *testing.T) {
	s := tap(joined(1), 1, KeyUp)
	s = Tick(testLevel, s, []Input{{Kind: Leave, Player: 1}})
	c := s.Chairs[0]
	if takePress(&c, KeyUp, s.Counter) {
		t.Fatal("a disconnected player's press was still usable")
	}
}

func TestInputsForPlayersWithoutAChairChangeNothing(t *testing.T) {
	s := joined(1)
	got := Tick(testLevel, s, []Input{{Kind: Hold, Player: 2, Keys: KeyRight}, {Kind: Leave, Player: 3}})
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
		wantX, wantY Fixed // how far one tick moves the chair
	}{
		{KeyRight, chairStep, 0}, // right = east = +X
		{KeyLeft, -chairStep, 0},
		{KeyUp, 0, chairStep}, // up = north = +Y
		{KeyDown, 0, -chairStep},
		{KeyLeft | KeyRight, 0, 0}, // opposite arrows cancel out
		{KeyUp | KeyDown, 0, 0},
		{KeyUp | KeyRight, chairDiagonalStep, chairDiagonalStep}, // north-east
	}
	for _, tc := range cases {
		start := joined(1)
		c := holding(start, 1, tc.keys, 1).Chairs[0]
		dx, dy := c.X-start.Chairs[0].X, c.Y-start.Chairs[0].Y
		if dx != tc.wantX || dy != tc.wantY {
			t.Errorf("keys %04b: moved (%d, %d), want (%d, %d)", tc.keys, dx, dy, tc.wantX, tc.wantY)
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
// The expected numbers below are read off the Z, in mm, and written out by
// hand: they are not taken from wallsOfCell, so they test it.
// The chair starts at the centre of cell 0,0: (-3000, +1500).

func TestTheZHasTenWalls(t *testing.T) {
	// Cell 0,0: north, south, west. Cell 0,1: north, east. Cell 1,1: south,
	// west. Cell 1,2: north, south, east. Every other side faces floor.
	if got := len(allWalls(testLevel)); got != 10 {
		t.Fatalf("got %d walls, want 10", got)
	}
}

func TestEachArrowStopsAtItsWall(t *testing.T) {
	fp := chairFootprint
	cases := []struct {
		name         string
		keys         Keys
		wantX, wantY Fixed
	}{
		// East: across cell 0,1 to its east side (x = 1.5 m).
		{"east", KeyRight, FromMM(1500) - fp.MaxX, FromMM(1500)},
		// West: the west side of cell 0,0 (x = -4.5 m).
		{"west", KeyLeft, FromMM(-4500) - fp.MinX, FromMM(1500)},
		// North: the north edge of the map (y = 3 m).
		{"north", KeyUp, FromMM(-3000), FromMM(3000) - fp.MaxY},
		// South: the step under cell 0,0 (y = 0), where cell 1,0 is empty.
		{"south", KeyDown, FromMM(-3000), FromMM(0) - fp.MinY},
	}
	for _, tc := range cases {
		c := holding(joined(1), 1, tc.keys, 200).Chairs[0]
		if c.X != tc.wantX || c.Y != tc.wantY {
			t.Errorf("%s: stopped at (%d, %d), want (%d, %d)", tc.name, c.X, c.Y, tc.wantX, tc.wantY)
		}
	}
}

func TestDiagonalSlidesAcrossTheJointIntoTheCorner(t *testing.T) {
	// North-east from cell 0,0: the chair hits the north wall, then slides
	// along it, across the joint between the north walls of cells 0,0 and
	// 0,1, into the north-east corner of cell 0,1.
	c := holding(joined(1), 1, KeyUp|KeyRight, 300).Chairs[0]
	wantX := FromMM(1500) - chairFootprint.MaxX
	wantY := FromMM(3000) - chairFootprint.MaxY
	if c.X != wantX || c.Y != wantY {
		t.Fatalf("stopped at (%d, %d), want the corner (%d, %d)", c.X, c.Y, wantX, wantY)
	}
}

func TestChairCanTravelTheWholeZ(t *testing.T) {
	// East along the top row, south through the middle column (it fits: the
	// opening is 3 m and the chair 0.58 m), then east along the bottom row
	// into the last cell.
	s := holding(joined(1), 1, KeyRight, 200)
	s = holding(s, 1, KeyDown, 200)
	s = holding(s, 1, KeyRight, 200)
	c := s.Chairs[0]
	wantX := FromMM(4500) - chairFootprint.MaxX  // east side of cell 1,2
	wantY := FromMM(-3000) - chairFootprint.MinY // south edge of the map
	if c.X != wantX || c.Y != wantY {
		t.Fatalf("ended at (%d, %d), want the south-east corner of cell 1,2 (%d, %d)", c.X, c.Y, wantX, wantY)
	}
}

// ----------------------------------------------------------------- tunnelling
// Steps far longer than the chair plus a wall: the old "move, then check"
// version let these land on the other side. The sweep must stop them.

// thinWall is a 5 cm wall standing 1 m east of the origin, 2 m long.
var thinWall = rectMM(1000, 1050, -1000, 1000)

func TestFastStepCannotTunnelThroughAWall(t *testing.T) {
	fp := chairFootprint
	cases := []struct {
		name         string
		stepX, stepY Fixed
		wantX, wantY Fixed
		wall         Rect
	}{
		// 5 m east in one step: stops at the wall's west side.
		{"east", FromMM(5000), 0, FromMM(1000) - fp.MaxX, 0, thinWall},
		// 5 m west, with the wall mirrored to the west.
		{"west", FromMM(-5000), 0, FromMM(-1000) - fp.MinX, 0, rectMM(-1050, -1000, -1000, 1000)},
		// 5 m north, with the wall turned to lie east-west.
		{"north", 0, FromMM(5000), 0, FromMM(1000) - fp.MaxY, rectMM(-1000, 1000, 1000, 1050)},
	}
	for _, tc := range cases {
		x, y := moveAndCollide(0, 0, fp, tc.stepX, tc.stepY, []Rect{tc.wall})
		if x != tc.wantX || y != tc.wantY {
			t.Errorf("%s: ended at (%d, %d), want (%d, %d) against the wall", tc.name, x, y, tc.wantX, tc.wantY)
		}
	}
}

func TestSweepStopsAtTheNearestWall(t *testing.T) {
	far := rectMM(3000, 3050, -1000, 1000)
	x, _ := moveAndCollide(0, 0, chairFootprint, FromMM(10000), 0, []Rect{far, thinWall}) // far one listed first
	if want := FromMM(1000) - chairFootprint.MaxX; x != want {
		t.Fatalf("stopped at %d, want %d (the nearer wall)", x, want)
	}
}

func TestWallBesideThePathDoesNotStop(t *testing.T) {
	beside := rectMM(1000, 1050, 400, 2000) // starts just north of the chair's back edge (363 mm)
	x, _ := moveAndCollide(0, 0, chairFootprint, FromMM(5000), 0, []Rect{beside})
	if x != FromMM(5000) {
		t.Fatalf("stopped at %d, but the wall is beside the path", x)
	}
}

func TestWallBehindDoesNotStop(t *testing.T) {
	x, _ := moveAndCollide(0, 0, chairFootprint, FromMM(-5000), 0, []Rect{thinWall})
	if x != FromMM(-5000) {
		t.Fatalf("stopped at %d, but the wall is behind", x)
	}
}

func TestFastStepInTheZStopsAtTheStep(t *testing.T) {
	// From cell 0,0, 10 m south in one step: the step wall under the cell is
	// 1.26 m away and 5 cm thick. A "move, then check" version would jump it.
	spawn := testLevel.spawns[0]
	_, y := moveAndCollide(spawn.X, spawn.Y, chairFootprint, 0, FromMM(-10000), allWalls(testLevel))
	if want := FromMM(0) - chairFootprint.MinY; y != want {
		t.Fatalf("ended at y = %d, want %d against the step", y, want)
	}
}

func TestTouchingIsNotOverlapping(t *testing.T) {
	a := Rect{MinX: 0, MaxX: One, MinY: 0, MaxY: One}
	b := Rect{MinX: One, MaxX: 2 * One, MinY: 0, MaxY: One} // shares a's east edge
	if overlaps(a, b) {
		t.Fatal("rectangles that only touch count as overlapping")
	}
}

func TestOverlapsIsSymmetric(t *testing.T) {
	rects := append(allWalls(testLevel), chairFootprint, chairFootprint.At(FromMM(1300), 0), Rect{})
	for _, a := range rects {
		for _, b := range rects {
			if overlaps(a, b) != overlaps(b, a) {
				t.Fatalf("overlaps(%+v, %+v) != overlaps(%+v, %+v)", a, b, b, a)
			}
		}
	}
}

// ----------------------------------------------------------------- building levels

func TestNewLevelRejectsBadGrids(t *testing.T) {
	cases := []struct {
		name   string
		rows   []string
		cellMM int64
	}{
		{"no rows", nil, 5000},
		{"empty row", []string{""}, 5000},
		{"ragged rows", []string{"##", "#"}, 5000},
		{"unknown character", []string{"#x"}, 5000},
		{"no floor", []string{"..", ".."}, 5000},
		{"cell too small", []string{"#"}, MinCellMM - 1},
		{"cell too big", []string{"#"}, MaxSideMM + 1},
		{"wider than 1 km", []string{strings.Repeat("#", 201)}, 5000},
		{"deeper than 1 km", slices.Repeat([]string{"#"}, 201), 5000},
	}
	for _, tc := range cases {
		if _, err := NewLevel(LevelConfig{Rows: tc.rows, CellMM: tc.cellMM}); err == nil {
			t.Errorf("%s: got a level, want an error", tc.name)
		}
	}
}

func TestNewLevelAcceptsTheLargestMap(t *testing.T) {
	rows := slices.Repeat([]string{strings.Repeat("#", 200)}, 200) // 1 km x 1 km, all floor
	lv, err := NewLevel(LevelConfig{Rows: rows, CellMM: 5000})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(allWalls(lv)); got != 4*200 {
		t.Fatalf("got %d walls, want %d (only around the edge)", got, 4*200)
	}
}

func TestNewLevelKeepsItsOwnCopyOfTheRows(t *testing.T) {
	rows := []string{"##", "##"}
	lv := mustLevel(rows, 5000)
	rows[0] = ".."
	if lv.Rows()[0] != "##" {
		t.Fatal("changing the caller's rows changed the level")
	}
}

func TestDefaultLevelIsTheZ(t *testing.T) {
	lv := DefaultLevel()
	if !slices.Equal(lv.Rows(), []string{"##.", ".##"}) || lv.CellMM() != 5000 {
		t.Fatalf("got %v with %d mm cells, want the Z with 5000 mm cells", lv.Rows(), lv.CellMM())
	}
}

func TestWithoutCollisionsOnlyTheEdgeStopsChairs(t *testing.T) {
	// The Z with collisions off: from cell 0,0 the chair goes straight
	// through the step wall south of it and over the empty cell 1,0, and stops
	// at the south edge of the grid (y = -3 m). East it crosses the wall of
	// cell 0,1 and the empty cell 0,2, and stops at the east edge (x = 4.5 m).
	lv, err := NewLevel(LevelConfig{Rows: []string{"##.", ".##"}, CellMM: 3000, NoCollisions: true})
	if err != nil {
		t.Fatal(err)
	}
	if lv.Collisions() {
		t.Fatal("Collisions() says on")
	}
	walk := func(keys Keys) Chair {
		s := Tick(lv, State{}, []Input{{Kind: Join, Player: 1}, {Kind: Hold, Player: 1, Keys: keys}})
		for range 300 {
			s = Tick(lv, s, nil)
		}
		return s.Chairs[0]
	}
	if c, want := walk(KeyDown), FromMM(-3000)-chairFootprint.MinY; c.Y != want {
		t.Errorf("south: stopped at y = %d, want %d (the edge)", c.Y, want)
	}
	if c, want := walk(KeyRight), FromMM(4500)-chairFootprint.MaxX; c.X != want {
		t.Errorf("east: stopped at x = %d, want %d (the edge)", c.X, want)
	}
}

func TestRowZeroIsNorth(t *testing.T) {
	// A grid with floor only in its top row: the floor must be north of the
	// origin (positive y), and the empty bottom row south of it.
	lv := mustLevel([]string{"#", "."}, 5000)
	if c := lv.spawns[0]; c.Y <= 0 {
		t.Fatalf("the top row's centre is at y = %d, want it north of the origin (> 0)", c.Y)
	}
}

// wallsNear may hand over walls that don't touch the rectangle (taking whole
// cells is cheap), but it must never leave out one that does: that wall would
// become a hole. Checked against every wall, for many random rectangles.
func TestWallsNearNeverMissesAWall(t *testing.T) {
	lv := mustLevel([]string{
		"#.##.#",
		"##..##",
		".####.",
		"#.#..#",
	}, 5000) // 30 x 20 m: x = -15..15 m, y = -10..10 m
	all := allWalls(lv)
	seed := uint32(7)
	random := func(n int64) int64 { // 0..n-1, the same sequence every run
		seed = seed*1664525 + 1013904223
		return int64(seed>>8) % n
	}
	for i := 0; i < 5000; i++ {
		// Up to 7 m wide and deep, anywhere over the grid and a bit beyond it.
		x := FromMM(random(40000) - 20000)
		y := FromMM(random(30000) - 15000)
		r := Rect{MinX: x, MaxX: x + FromMM(random(7000)), MinY: y, MaxY: y + FromMM(random(7000))}
		near := lv.wallsNear(r, nil)
		for _, w := range all {
			if overlaps(r, w) && !slices.Contains(near, w) {
				t.Fatalf("rectangle %+v overlaps wall %+v, but wallsNear left it out", r, w)
			}
		}
	}
}

func TestChairCrossesAKilometre(t *testing.T) {
	// One row of 200 floor cells: a corridor 1 km long and 5 m wide. The chair
	// starts in the westmost cell and holds east to the far end, passing the
	// walls of 200 different cells on the way (the broadphase must keep up).
	lv := mustLevel([]string{strings.Repeat("#", 200)}, 5000)
	s := Tick(lv, State{}, []Input{{Kind: Join, Player: 1}, {Kind: Hold, Player: 1, Keys: KeyRight}})
	for range 16000 { // ~1 km at 0.0667 m per tick takes about 15 000 ticks
		s = Tick(lv, s, nil)
	}
	want := FromMM(500_000) - chairFootprint.MaxX // the east end wall, at x = +500 m
	if got := s.Chairs[0].X; got != want {
		t.Fatalf("stopped at x = %d, want %d", got, want)
	}
}

// ----------------------------------------------------------------- held vs pressed, input buffer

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
	s = run(s, BufferTicks-1) // the last tick still inside the window
	c := s.Chairs[0]
	if !takePress(&c, KeyUp, s.Counter) {
		t.Fatalf("press gone after %d ticks, want it kept for %d", BufferTicks-1, BufferTicks)
	}

	s = run(s, 1) // one more: the window is over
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

// onTheFloor reports whether r lies entirely on lv's floor: inside the grid,
// and overlapping no empty cell.
func onTheFloor(lv *Level, r Rect) bool {
	west, _, _, north := lv.cellBoundsMM(0, 0)
	_, east, south, _ := lv.cellBoundsMM(lv.depth-1, lv.width-1)
	if r.MinX < FromMM(west) || r.MaxX > FromMM(east) || r.MinY < FromMM(south) || r.MaxY > FromMM(north) {
		return false
	}
	for row := range lv.depth {
		for col := range lv.width {
			if !lv.isFloor(row, col) && overlaps(r, rectMM(lv.cellBoundsMM(row, col))) {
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
	walls := allWalls(testLevel)
	s := joined(1)
	seed := uint32(12345)
	for i := 0; i < 20000; i++ {
		var in []Input
		if i%7 == 0 {
			seed = seed*1664525 + 1013904223 // a classic pseudo-random step; uint32 wraps around
			in = []Input{{Kind: Hold, Player: 1, Keys: Keys(seed >> 28)}} // top 4 bits: any mix of arrows
		}
		s = Tick(testLevel, s, in)

		c := s.Chairs[0]
		body := chairFootprint.At(c.X, c.Y)
		for _, w := range walls {
			if overlaps(body, w) {
				t.Fatalf("tick %d: chair at (%d, %d) is inside a wall", i, c.X, c.Y)
			}
		}
		if !onTheFloor(testLevel, body) {
			t.Fatalf("tick %d: chair at (%d, %d) left the floor", i, c.X, c.Y)
		}
	}
}
