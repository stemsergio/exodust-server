package physics

import "testing"

// The sweep against the static world. Steps far longer than the body plus a
// wall: a "move, then check" version lets these land on the other side; the
// sweep must stop them.

// testWorld is a StaticWorld for tests: these walls, near everything; and,
// when ground is true, a floor under them: a slab 2 km wide, its top at 0.
type testWorld struct {
	walls  []Box
	ground bool
}

func (w testWorld) SolidsNear(area Box, into []Solid) []Solid {
	into = append(into, boxes(w.walls...)...)
	if w.ground {
		into = append(into, BoxSolid(groundSlab))
	}
	return into
}

// groundSlab is the floor of testWorld: 2 km wide, 1 m thick, its top at 0.
var groundSlab = BoxMM(-1_000_000, 1_000_000, -1_000_000, 1_000_000, -1000, 0)

// boxes returns a solid for each box.
func boxes(bs ...Box) []Solid {
	var solids []Solid
	for _, b := range bs {
		solids = append(solids, BoxSolid(b))
	}
	return solids
}

// chair is a garden chair's box: 0.58 x 0.60 x 0.99 m, measured from its
// origin, on the floor under its middle.
var chair = BoxMM(-288, 288, -240, 363, 0, 992)

// thinWall is a 5 cm wall standing 1 m east of the origin, 2 m long, 0.5 m high.
var thinWall = BoxMM(1000, 1050, -1000, 1000, 0, 500)

// slideFromOrigin slides the chair from the origin by step against walls,
// with no floor, and returns where it ends.
func slideFromOrigin(step Vec3, walls ...Box) Vec3 {
	pos, _ := slide(Vec3{}, chair, step, boxes(walls...))
	return pos
}

func TestFastStepCannotTunnelThroughAWall(t *testing.T) {
	cases := []struct {
		name       string
		step, want Vec3
		wall       Box
	}{
		// 5 m east in one step: stops at the wall's west face.
		{"east", Vec3{X: FromMM(5000)}, Vec3{X: FromMM(1000) - chair.Max.X}, thinWall},
		// 5 m west, with the wall mirrored to the west.
		{"west", Vec3{X: FromMM(-5000)}, Vec3{X: FromMM(-1000) - chair.Min.X}, BoxMM(-1050, -1000, -1000, 1000, 0, 500)},
		// 5 m north, with the wall turned to lie east-west.
		{"north", Vec3{Y: FromMM(5000)}, Vec3{Y: FromMM(1000) - chair.Max.Y}, BoxMM(-1000, 1000, 1000, 1050, 0, 500)},
	}
	for _, tc := range cases {
		if got := slideFromOrigin(tc.step, tc.wall); got != tc.want {
			t.Errorf("%s: ended at %v, want %v against the wall", tc.name, got, tc.want)
		}
	}
}

func TestSweepStopsAtTheNearestWall(t *testing.T) {
	far := BoxMM(3000, 3050, -1000, 1000, 0, 500)
	got := slideFromOrigin(Vec3{X: FromMM(10000)}, far, thinWall) // the far one listed first
	if want := FromMM(1000) - chair.Max.X; got.X != want {
		t.Fatalf("stopped at x = %d, want %d (the nearer wall)", got.X, want)
	}
}

func TestWallsBesideBehindOrAboveDoNotStop(t *testing.T) {
	cases := []struct {
		name string
		wall Box
		step Vec3
	}{
		{"beside", BoxMM(1000, 1050, 400, 2000, 0, 500), Vec3{X: FromMM(5000)}}, // starts north of the chair's back (363 mm)
		{"behind", thinWall, Vec3{X: FromMM(-5000)}},
		{"above", BoxMM(1000, 1050, -1000, 1000, 1000, 1500), Vec3{X: FromMM(5000)}}, // starts above the chair's top (992 mm)
	}
	for _, tc := range cases {
		if got := slideFromOrigin(tc.step, tc.wall); got != tc.step {
			t.Errorf("%s: stopped at %v, but the wall is not in the way", tc.name, got)
		}
	}
}

func TestDiagonalSlidesAlongAWall(t *testing.T) {
	// North-east into the thin wall: X stops at the wall, Y goes on, and only
	// X is reported cut short.
	pos, hit := slide(Vec3{}, chair, Vec3{X: FromMM(5000), Y: FromMM(300)}, boxes(thinWall))
	if want := (Vec3{X: FromMM(1000) - chair.Max.X, Y: FromMM(300)}); pos != want || hit != [3]bool{true, false, false} {
		t.Fatalf("ended at %v with hits %v, want %v with only X hit", pos, hit, want)
	}
}

func TestAFloorHoldsWhatIsAboveIt(t *testing.T) {
	floor := boxes(groundSlab)
	if pos, hit := slide(Vec3{Z: FromMM(100)}, chair, Vec3{Z: FromMM(-500)}, floor); pos.Z != 0 || !hit[2] {
		t.Errorf("falling from 10 cm: ended at z = %d (hit %v), want on the floor", pos.Z, hit[2])
	}
	// Already inside the floor (it fell through a hole): it keeps falling.
	if pos, _ := slide(Vec3{Z: FromMM(-100)}, chair, Vec3{Z: FromMM(-500)}, floor); pos.Z != FromMM(-600) {
		t.Errorf("inside the floor: ended at z = %d, want %d", pos.Z, FromMM(-600))
	}
}

func TestTouchingIsNotOverlapping(t *testing.T) {
	a := BoxMM(0, 1000, 0, 1000, 0, 1000)
	b := BoxMM(1000, 2000, 0, 1000, 0, 1000) // shares a's east face
	if a.Overlaps(b) {
		t.Fatal("boxes that only touch count as overlapping")
	}
	if !a.Overlaps(BoxMM(999, 2000, 0, 1000, 0, 1000)) {
		t.Fatal("boxes 1 mm into each other don't overlap")
	}
}

func TestOverlapsIsSymmetric(t *testing.T) {
	boxes := []Box{chair, thinWall, chair.Offset(Vec3{X: FromMM(1300)}), BoxMM(-5000, 5000, -5000, 5000, 400, 600), {}}
	for _, a := range boxes {
		for _, b := range boxes {
			if a.Overlaps(b) != b.Overlaps(a) {
				t.Fatalf("%v.Overlaps(%v) != %v.Overlaps(%v)", a, b, b, a)
			}
		}
	}
}
