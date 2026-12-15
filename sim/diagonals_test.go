package sim

import (
	"testing"

	"exodust/server/physics"
)

// Half cells (since 2026-12-15, ../MAPS.md step 4): a cell cut along a
// diagonal, its floor a triangle and an endless wall along the cut, built by
// grid_test.go as exodustWeb's builder builds them; the engine's sweep along
// the step slides bodies along the cut. Written by Claude; not run yet.

// hullsOf counts the solids of lv that are not boxes.
func hullsOf(lv *Level) int {
	n := 0
	for _, s := range lv.solids {
		if !s.IsBox() {
			n++
		}
	}
	return n
}

func TestAHalfCellIsATriangleOfFloorWithAWallAlongItsCut(t *testing.T) {
	// One row of 3 m cells, x = -3..3 m: a whole cell, then a '7', whose floor
	// keeps the north-west corner. The '7' is two hulls, its floor and the
	// wall along its cut; the rest are boxes. Its spawn point is the heart of
	// the triangle: 0.879 m from its square corner (0, 1.5) m along both sides.
	g := gridOf([]string{"#7"}, 3000)
	if n := hullsOf(g.level); n != 2 {
		t.Fatalf("got %d hulls, want 2: the triangle of floor and the wall along the cut", n)
	}
	if got, want := g.spawns[1], (SpawnSpec{XMM: 879, YMM: 621, HeadingMilliDeg: halfTurnMilliDeg}); got != want {
		t.Fatalf("the half cell's spawn point is %+v, want %+v", got, want)
	}
	// A '9' east of a whole cell keeps its north-east corner: the whole cell's
	// east side faces its empty half, and that wall keeps out of its floor,
	// cut along the diagonal: one hull more.
	if n := hullsOf(gridOf([]string{"#9"}, 3000).level); n != 3 {
		t.Fatalf("got %d hulls, want 3: the triangle, the cut's wall, and the wall beside the empty half", n)
	}
}

func TestWalkingIntoACutSlidesAlongIt(t *testing.T) {
	// The row above: the '7''s floor is north-west of the cut from (0, -1.5)
	// to (3, 1.5) m. Walking east from (-1.5, 0) m, the Character's
	// south-east corner meets the cut at x = 1 m, and it slides north-east
	// along it into the floor's narrow north-east corner, where the map's
	// north edge stops it: its middle 0.251 m short of the edge (y = 1.249 m),
	// its corner on the cut (x = 2.247 m).
	g := gridOf([]string{"#7"}, 3000)
	c := contentOn(t, g, -1500)
	s := joinedOn(c, 1)
	Tick(c, s, []Input{{Kind: Hold, Player: 1, Keys: KeyRight}})
	for range 300 {
		Tick(c, s, nil)
	}
	p := posOf(t, s, 1)
	near := func(got physics.Fixed, wantMM int64) bool {
		d := got - physics.FromMM(wantMM)
		return d > -physics.FromMM(20) && d < physics.FromMM(20)
	}
	if !near(p.X, 2247) || !near(p.Y, 1249) || p.Z != 0 {
		t.Fatalf("walking east into the cut, it ended at %v; want slid along it into the corner at about (2.247, 1.249) m, on the floor", p)
	}
	// It never crossed the cut: its south-east corner stays on the floor's
	// side of the line y = x - 1.5 m.
	r := characterBox.Max.X
	if p.Y-r < p.X+r-physics.FromMM(1500)-physics.FromMM(1) {
		t.Fatalf("at %v its south-east corner is past the cut", p)
	}
	if !moverOf(t, s, 1).Grounded {
		t.Fatal("in the corner of the half cell, the Character is not on the ground")
	}
}

func TestACharacterStandsOnAHalfCell(t *testing.T) {
	// A map of one '9', 3 m: the Character appears at the heart of its
	// triangle, 0.879 m from its north-east corner (1.5, 1.5) m along both
	// sides, and stays there, standing on the triangle.
	g := gridOf([]string{"9"}, 3000)
	c := mustContent(t, ContentSpec{Level: g.level, Prefabs: builtinPrefabs(), Spawns: g.spawns})
	s := joinedOn(c, 1)
	want := physics.Vec3{X: physics.FromMM(621), Y: physics.FromMM(621)}
	for range 30 {
		Tick(c, s, nil)
	}
	if got := posOf(t, s, 1); got != want || !moverOf(t, s, 1).Grounded {
		t.Fatalf("after 1 s on the half cell the Character is at %v (grounded %v), want still at %v, standing", got, moverOf(t, s, 1).Grounded, want)
	}
}
