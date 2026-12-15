package physics

import "testing"

// Solids that are not boxes (solid.go), and the sweep along the step that
// moves bodies among them (sweep.go, slideHull). Written by Claude on
// 2026-12-15 with the built map (../MAPS.md); not run yet.

// halfBlock is a 2 x 2 m square block 1 m high, cut along its diagonal from
// (0, 2) to (2, 0): the north-east half stays, so its slanted face looks
// south-west. The shape of a half cell.
func halfBlock() Solid {
	corners := []Vec3{
		{FromMM(2000), 0, 0}, {FromMM(2000), FromMM(2000), 0}, {0, FromMM(2000), 0}, // the bottom: south-east, north-east, north-west
		{FromMM(2000), 0, FromMM(1000)}, {FromMM(2000), FromMM(2000), FromMM(1000)}, {0, FromMM(2000), FromMM(1000)}, // the top
	}
	faces := [][]int{
		{0, 2, 1},    // bottom
		{3, 4, 5},    // top
		{0, 1, 4, 3}, // east
		{1, 2, 5, 4}, // north
		{2, 0, 3, 5}, // the slanted face, south-west
	}
	return HullSolid(corners, faces)
}

// cube is a 0.5 m box standing on its origin, its middle over it.
var cube = BoxMM(-250, 250, -250, 250, 0, 500)

// overlaps reports whether box b overlaps solid s, by the shadows of both
// along every direction s has: touching is not overlapping.
func overlaps(b Box, s Solid) bool {
	if !b.Overlaps(s.Bounds) {
		return false
	}
	if s.hull != nil {
		for _, a := range s.hull.axes {
			lo, hi := a.dir.span(b)
			if hi <= a.lo || lo >= a.hi {
				return false
			}
		}
	}
	return true
}

func TestAHullOfABoxIsABox(t *testing.T) {
	c := []Vec3{
		{0, 0, 0}, {One, 0, 0}, {One, One, 0}, {0, One, 0},
		{0, 0, One}, {One, 0, One}, {One, One, One}, {0, One, One},
	}
	faces := [][]int{{0, 3, 2, 1}, {4, 5, 6, 7}, {0, 1, 5, 4}, {1, 2, 6, 5}, {2, 3, 7, 6}, {3, 0, 4, 7}}
	s := HullSolid(c, faces)
	if !s.IsBox() || s.Bounds != (Box{Max: Vec3{One, One, One}}) {
		t.Fatalf("a cube given by its corners: box %v, bounds %v; want a box, 0 to 1 m", s.IsBox(), s.Bounds)
	}
}

func TestAHalfBlockHasOneSlantedAxis(t *testing.T) {
	s := halfBlock()
	if s.IsBox() || len(s.hull.axes) != 1 {
		t.Fatalf("got a box %v, with %v; want one direction beyond X, Y and Z", s.IsBox(), s.hull)
	}
	d := s.hull.axes[0].dir
	if d.X != d.Y || d.Z != 0 || d.X == 0 {
		t.Fatalf("its direction is %v; want along the diagonal, level", d)
	}
}

func TestNoTunnellingThroughASlantedFace(t *testing.T) {
	s := halfBlock()
	// 5 m north-east in one step, head-on into the slanted face.
	pos, hits := slideHull(Vec3{}, cube, Vec3{X: FromInt(5), Y: FromInt(5)}, []Solid{s}, nil)
	if overlaps(cube.Offset(pos), s) || pos.X <= 0 || pos.X > FromMM(800) || len(hits) == 0 {
		t.Fatalf("ended at %v (hits %v): want stopped against the slanted face, outside it", pos, hits)
	}
}

func TestWalkingIntoASlantedFaceSlidesAlongIt(t *testing.T) {
	s := halfBlock()
	// From (0, 1) m, 1 m east: the cube's north-east corner meets the face
	// (x + y = 2 m) after 0.5 m, and the other 0.5 m east becomes 0.25 m
	// along the face, south-east.
	start := Vec3{Y: FromInt(1)}
	pos, hits := slideHull(start, cube, Vec3{X: FromInt(1)}, []Solid{s}, nil)
	near := func(got, want Fixed) bool { return abs(got-want) < FromMM(10) }
	if overlaps(cube.Offset(pos), s) || !near(pos.X, FromMM(750)) || !near(pos.Y, FromMM(750)) || len(hits) != 1 {
		t.Fatalf("ended at %v (hits %v); want about (0.75, 0.75) m, along the face", pos, hits)
	}

	// Along the face it goes the whole way: nothing pulls it in, nothing stops it.
	along := Vec3{X: FromMM(300), Y: FromMM(-300)}
	if got, hits := slideHull(pos, cube, along, []Solid{s}, nil); got != pos.Add(along) || len(hits) != 0 {
		t.Fatalf("along the face from %v: ended at %v (hits %v); want %v", pos, got, hits, pos.Add(along))
	}
}

func TestTheSweepAlongTheStepAgreesWithTheAxesOnBoxes(t *testing.T) {
	step := Vec3{X: FromMM(5000), Y: FromMM(300)}
	want, _ := slide(Vec3{}, chair, step, boxes(thinWall))
	got, hits := slideHull(Vec3{}, chair, step, boxes(thinWall), nil)
	if got != want || len(hits) != 1 || hits[0] != (Dir3{X: -UnitOne}) {
		t.Fatalf("along the step: %v (hits %v); along the axes: %v", got, hits, want)
	}
}

// hullWorld is a static world of these solids, near everything.
type hullWorld []Solid

func (w hullWorld) SolidsNear(_ Box, into []Solid) []Solid { return append(into, w...) }

func TestASlantedFaceTakesTheSpeedIntoIt(t *testing.T) {
	b := person(0, FromInt(1))
	b.GravityScale = 0
	b.Vel = Vec3{X: FromMM(100)}
	bodies := []Body{b}
	var hit *Contact
	var sp Space
	for range 10 {
		for _, c := range sp.Step(bodies, hullWorld{halfBlock()}, testConfig, nil) {
			if c.B == NoBody && hit == nil {
				hit = &c
			}
		}
	}
	if hit == nil || hit.Normal.X >= 0 || hit.Normal.Y >= 0 || hit.Normal.Z != 0 || hit.Impulse <= 0 {
		t.Fatalf("got hit %+v; want the slanted face pushing back south-west", hit)
	}
	v := bodies[0].Vel
	if v.X <= 0 || v.Y >= 0 || hit.Normal.Dot(v) < -8 {
		t.Fatalf("moving %v after the face; want sliding south-east along it, nothing into it", v)
	}
}

func TestCmpProductsAndMulDiv(t *testing.T) {
	if cmpProducts(1<<40, 1<<30, 1<<35, 1<<35) != 0 || cmpProducts(-3, 5, 2, -7) != 1 || cmpProducts(3, -5, 2, 7) != -1 {
		t.Fatal("cmpProducts compares products wrongly")
	}
	if mulDiv(10, 1, 3) != 3 || mulDiv(-10, 1, 3) != -3 || mulDiv(1<<50, 3, 4) != 3<<48 {
		t.Fatal("mulDiv rounds or scales wrongly")
	}
}
