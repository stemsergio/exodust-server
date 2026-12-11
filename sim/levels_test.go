package sim

import (
	"testing"

	"exodust/server/physics"
)

// Map documents version 3 (2026-12-11, ../MAPS.md): levels, cliffs and wall
// runs, played with today's boxes.
//
// The jumps below are timed by hand on the engine's own steps, with the die
// off: walking east, a Character covers 1 092, 2 184, 3 276 and 4 368 raw in
// its first four ticks, then 4 369 (2 m/s); a 1 m jump leaves at 10 037 raw
// per tick and its bottom stands n·10 037 - 714·n(n+1)/2 high after n ticks:
// above 0.5 m from the 4th tick to the 23rd, above 0.75 m from the 7th to the
// 20th. In each tick a body moves along X before Z, so it passes over an
// edge in a tick whose previous tick left it high enough.

// levelOn builds a level with levels and wall runs, or fails the test.
func levelOn(t *testing.T, cfg LevelConfig) *Level {
	t.Helper()
	lv, err := NewLevel(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return lv
}

// contentOn is the built-in prefabs on lv, with the die off, one spawn point
// at (xMM, 0) facing east, and nothing placed.
func contentOn(t *testing.T, lv *Level, xMM int64) *Content {
	t.Helper()
	specs := builtinPrefabs()
	noDie(specs[0].Mover)
	c, err := NewContent(ContentSpec{
		Level:   lv,
		Prefabs: specs,
		Spawns:  []SpawnSpec{{XMM: xMM, YMM: 0, HeadingMilliDeg: 90_000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// runEast has player 1 hold forward looking east for walk ticks, then jump
// if jumps (forward still held), then keep holding for after more ticks.
func runEast(c *Content, s *State, walk int, jumps bool, after int) {
	east := physics.QuarterTurn
	Tick(c, s, []Input{{Kind: Hold, Player: 1, Keys: KeyForward, Yaw: east}})
	for range walk - 1 {
		Tick(c, s, nil)
	}
	if jumps {
		Tick(c, s, []Input{{Kind: Hold, Player: 1, Keys: KeyForward | KeyJump, Pressed: KeyJump, Yaw: east}})
	}
	for range after {
		Tick(c, s, nil)
	}
}

// One row of two 3 m cells, x = -3..3 m, the east one raised 0.75 m (level 3).
func stepLevel(t *testing.T) *Level {
	return levelOn(t, LevelConfig{Rows: []string{"##"}, CellMM: 3000, Levels: []string{"03"}})
}

func TestARaisedCellIsACliffFromBelow(t *testing.T) {
	c := contentOn(t, stepLevel(t), -2500)
	s := joinedOn(c, 1)
	runEast(c, s, 120, false, 0)
	p := posOf(t, s, 1)
	if want := -characterBox.Max.X; p.X != want || p.Z != 0 {
		t.Fatalf("walking east into the raised cell: stopped at %v, want against its side at x = %d, on the floor", p, want)
	}
}

func TestAJumpWithARunUpLandsOnARaisedCell(t *testing.T) {
	c := contentOn(t, stepLevel(t), -2500)
	s := joinedOn(c, 1)
	// 21 ticks of run-up leave the front 62 198 raw short of the cliff: in the
	// air it crosses it on the 15th tick, 0.75 m up being the 7th to the 20th,
	// and comes down on the block on the 21st.
	runEast(c, s, 21, true, 60)
	p := posOf(t, s, 1)
	if p.X <= 0 || p.Z != physics.FromMM(750) {
		t.Fatalf("after the jump the Character is at %v, want on the raised cell (x > 0) at its level, 0.75 m", p)
	}
	if !moverOf(t, s, 1).Grounded {
		t.Fatal("standing on the raised cell, the Character is not grounded")
	}
}

func TestOnARaisedCellACharacterStandsAtItsLevelAndFallsOffIt(t *testing.T) {
	lv := stepLevel(t)
	if h, ok := lv.GroundAt(physics.FromMM(1500), 0); !ok || h != physics.FromMM(750) {
		t.Fatalf("the ground of the raised cell is %d (floor %v), want 0.75 m", h, ok)
	}
	c := contentOn(t, lv, 1500) // the spawn point on the raised cell
	s := joinedOn(c, 1)
	if z := posOf(t, s, 1).Z; z != physics.FromMM(750) {
		t.Fatalf("spawned on the raised cell at height %d, want its level, 0.75 m", z)
	}
	for range 30 {
		Tick(c, s, nil)
	}
	if z := posOf(t, s, 1).Z; z != physics.FromMM(750) {
		t.Fatalf("after 1 s standing on the raised cell it is at height %d, want 0.75 m", z)
	}
	// West, off the edge: it falls, and has no control until it lands.
	west := 3 * physics.QuarterTurn
	Tick(c, s, []Input{{Kind: Hold, Player: 1, Keys: KeyForward, Yaw: west}})
	fell := false
	for range 90 {
		Tick(c, s, nil)
		fell = fell || moverOf(t, s, 1).Airborne
	}
	if p := posOf(t, s, 1); !fell || p.X >= 0 || p.Z != 0 {
		t.Fatalf("walking off the raised cell: airborne %v, ended at %v; want a fall to the lower cell's floor", fell, p)
	}
}

// One row of three 3 m cells, x = -4.5..4.5 m, with a wall run along
// x = -1.5 m, between the first two cells.
func walledLevel(t *testing.T, wall WallSpec) *Level {
	wall.X1MM, wall.Y1MM, wall.X2MM, wall.Y2MM = -1500, 1500, -1500, -1500
	return levelOn(t, LevelConfig{Rows: []string{"###"}, CellMM: 3000, Walls: []WallSpec{wall}})
}

func TestAWallRunStopsWalking(t *testing.T) {
	c := contentOn(t, walledLevel(t, WallSpec{HeightMM: 500}), -3500)
	s := joinedOn(c, 1)
	runEast(c, s, 120, false, 0)
	if x, want := posOf(t, s, 1).X, physics.FromMM(-1500-wallRunHalfMM)-characterBox.Max.X; x != want {
		t.Fatalf("walking east into the wall: stopped at x = %d, want against it at %d", x, want)
	}
}

func TestALowWallIsJumpedAndAnEndlessOneIsNot(t *testing.T) {
	// 16 ticks of run-up: in the air the front reaches the wall on the 12th
	// tick and the back leaves it on the 20th, all while 0.5 m up.
	for _, tc := range []struct {
		name   string
		wall   WallSpec
		passes bool
	}{
		{"a 0.5 m wall", WallSpec{HeightMM: 500}, true},
		{"an endless wall", WallSpec{Endless: true}, false},
	} {
		c := contentOn(t, walledLevel(t, tc.wall), -3500)
		s := joinedOn(c, 1)
		runEast(c, s, 16, true, 60)
		if passed := posOf(t, s, 1).X > physics.FromMM(-1500); passed != tc.passes {
			t.Errorf("%s: after the jump the Character is at %v; passed the wall %v, want %v", tc.name, posOf(t, s, 1), passed, tc.passes)
		}
	}
}

func TestAWallRunRisesAboveTheHigherFloorBesideIt(t *testing.T) {
	// A 1 m wall between a cell at 0 and one at 2 m (level 8): it rises 1 m
	// above the higher one, from the ground plane, 5 cm thick around x = 0.
	lv := levelOn(t, LevelConfig{
		Rows:   []string{"##"},
		CellMM: 3000,
		Levels: []string{"08"},
		Walls:  []WallSpec{{X1MM: 0, Y1MM: 1500, X2MM: 0, Y2MM: -1500, HeightMM: 1000}},
	})
	want := physics.BoxMM(-wallRunHalfMM, wallRunHalfMM, -1500-wallRunHalfMM, 1500+wallRunHalfMM, 0, 3000)
	found := false
	for _, b := range lv.SolidsNear(physics.BoxMM(-100, 100, -100, 100, 0, 100), nil) {
		found = found || b == want
	}
	if !found {
		t.Fatalf("SolidsNear doesn't hand over the wall run as %+v", want)
	}
}

func TestNewLevelChecksLevelsAndWalls(t *testing.T) {
	ok := LevelConfig{Rows: []string{"##"}, CellMM: 3000}
	cases := map[string]func(*LevelConfig){
		"a level that isn't one": func(c *LevelConfig) { c.Levels = []string{"0!"} },
		"too few levels rows":    func(c *LevelConfig) { c.Levels = []string{"00", "00"} },
		"a levels row too short": func(c *LevelConfig) { c.Levels = []string{"0"} },
		"a half cell":            func(c *LevelConfig) { c.Rows = []string{"#9"} },
		"a ramp":                 func(c *LevelConfig) { c.Rows = []string{"#6"} },
		"a wall's end off a corner": func(c *LevelConfig) {
			c.Walls = []WallSpec{{X1MM: 1, Y1MM: 1500, X2MM: 3000, Y2MM: 1500, HeightMM: 500}}
		},
		"a wall outside the map": func(c *LevelConfig) {
			c.Walls = []WallSpec{{X1MM: 3000, Y1MM: 1500, X2MM: 6000, Y2MM: 1500, HeightMM: 500}}
		},
		"a diagonal wall": func(c *LevelConfig) {
			c.Walls = []WallSpec{{X1MM: -3000, Y1MM: 1500, X2MM: 0, Y2MM: -1500, HeightMM: 500}}
		},
		"a wall of no length": func(c *LevelConfig) { c.Walls = []WallSpec{{X1MM: 0, Y1MM: 1500, X2MM: 0, Y2MM: 1500, HeightMM: 500}} },
		"a wall too low":      func(c *LevelConfig) { c.Walls = []WallSpec{{X1MM: 0, Y1MM: 1500, X2MM: 0, Y2MM: -1500, HeightMM: 49}} },
		"a wall too high": func(c *LevelConfig) {
			c.Walls = []WallSpec{{X1MM: 0, Y1MM: 1500, X2MM: 0, Y2MM: -1500, HeightMM: 100_001}}
		},
	}
	for name, change := range cases {
		cfg := ok
		change(&cfg)
		if _, err := NewLevel(cfg); err == nil {
			t.Errorf("%s: got a level, want an error", name)
		}
	}
	// The highest level, and walls on the map's own edges, are fine.
	cfg := ok
	cfg.Levels = []string{"0Z"}
	cfg.Walls = []WallSpec{{X1MM: -3000, Y1MM: 1500, X2MM: 3000, Y2MM: 1500, Endless: true}}
	if _, err := NewLevel(cfg); err != nil {
		t.Fatalf("a level at 'Z' and a wall along the north edge were refused: %v", err)
	}
}

func TestAreasAreChecked(t *testing.T) {
	good := AreaSpec{Name: "exit", Kind: "goal", Shape: "circle", XMM: 0, YMM: 0, RadiusMM: 1000}
	cases := map[string]func(*AreaSpec){
		"no name":         func(a *AreaSpec) { a.Name = "" },
		"an unknown kind": func(a *AreaSpec) { a.Kind = "lava" },
		"an unknown shape": func(a *AreaSpec) {
			a.Shape = "star"
		},
		"a tiny circle":            func(a *AreaSpec) { a.RadiusMM = 249 },
		"a rectangle with no size": func(a *AreaSpec) { a.Shape, a.WidthMM, a.DepthMM = "rect", 0, 1000 },
		"outside the map":          func(a *AreaSpec) { a.XMM = 50_000 },
	}
	for name, change := range cases {
		a := good
		change(&a)
		spec := validSpec()
		spec.Areas = []AreaSpec{a}
		if _, err := NewContent(spec); err == nil {
			t.Errorf("%s: got content, want an error", name)
		}
	}
	spec := validSpec()
	spec.Areas = []AreaSpec{good, {Name: "start", Kind: "spawn", Shape: "rect", XMM: -3000, YMM: 1500, WidthMM: 3000, DepthMM: 3000}}
	c, err := NewContent(spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Areas) != 2 || c.Areas[1].Kind != AreaSpawn || c.Areas[1].HalfX != physics.FromMM(1500) {
		t.Fatalf("got areas %+v, want the goal circle and the spawn rectangle", c.Areas)
	}
	spec.Areas = append(spec.Areas, good)
	if _, err := NewContent(spec); err == nil {
		t.Error("two areas called \"exit\" were accepted")
	}
}
