package sim

import (
	"testing"

	"exodust/server/physics"
)

// The map's pieces (pieces.go): static props baked into the static world.
// Written by Claude on 2026-12-06.

// blockSpec is a prefab that can be a piece: a static box on the world
// layer, 1 m wide and deep, 1 m tall, drawn as "stone-block".
func blockSpec() PrefabSpec {
	return PrefabSpec{
		Name: "stone-block",
		Body: &BodySpec{Mode: "static"},
		Collider: &ColliderSpec{
			Shape: "box", WestMM: -500, EastMM: 500, SouthMM: -500, NorthMM: 500, BottomMM: 0, TopMM: 1000,
			Layer: "world", Active: true,
		},
		Visual: &VisualSpec{Model: "stone-block", Visible: true},
	}
}

// withPieces returns a spec on grid g with the built-in prefabs, the block
// and pieces.
func withPieces(g testGrid, pieces ...PieceSpec) ContentSpec {
	return ContentSpec{Level: g.level, Prefabs: append(builtinPrefabs(), blockSpec()), Spawns: g.spawns, Pieces: pieces}
}

// pieceBoxes returns the boxes of c's pieces in its static world: whatever
// follows the level's own solids.
func pieceBoxes(c *Content) []physics.Box {
	var boxes []physics.Box
	for _, s := range c.static.solids[len(c.Level.solids):] {
		boxes = append(boxes, s.Bounds)
	}
	return boxes
}

func TestAPieceBlocksCharacters(t *testing.T) {
	// One row of three 3 m cells, x = -4.5..4.5 m: the Character spawns in the
	// west one (x = -3 m) and walks east into a block standing at x = 0.
	c := mustContent(t, withPieces(gridOf([]string{"###"}, 3000), PieceSpec{Prefab: "stone-block", HeadingMilliDeg: 180_000}))
	s := joinedOn(c, 1)
	Tick(c, s, []Input{{Kind: Hold, Player: 1, Keys: KeyRight}})
	for range 90 { // the 2.5 m to the block take 38 ticks
		Tick(c, s, nil)
	}
	// Against the static world the Character collides as its square
	// footprint, and the sweep is exact: flush against the block's west side.
	if x, want := posOf(t, s, 1).X, physics.FromMM(-500)-characterShape.Radius; x != want {
		t.Fatalf("stopped at x = %d, want against the block at %d", x, want)
	}
}

func TestPiecesAreNotEntities(t *testing.T) {
	c := mustContent(t, withPieces(testZ,
		PieceSpec{Prefab: "stone-block", XMM: -3000, YMM: 1500, HeadingMilliDeg: 180_000},
		PieceSpec{Prefab: "stone-block", XMM: 0, YMM: 1500, HeadingMilliDeg: 90_000},
	))
	if s := NewState(c); s.Entities() != 0 {
		t.Fatalf("got %d entities, want none: pieces live in the static world", s.Entities())
	}
	if len(c.Pieces) != 2 || len(pieceBoxes(c)) != 2 {
		t.Fatalf("got %d pieces and %d boxes in the static world, want 2 and 2", len(c.Pieces), len(pieceBoxes(c)))
	}
	want := Piece{Prefab: 3, Pos: physics.Vec3{X: 0, Y: physics.FromMM(1500)}, Heading: physics.QuarterTurn, Visible: true}
	if c.Pieces[1] != want { // stone-block is prefab 3, after character and garden-chair
		t.Fatalf("got piece %+v, want %+v", c.Pieces[1], want)
	}
}

func TestPieceBoxesTurnWithTheirHeading(t *testing.T) {
	// A box made facing south, reaching further north (its back) than south:
	// turned, its back goes where the piece's back is.
	spec := withPieces(testZ)
	spec.Prefabs[2].Collider.SouthMM, spec.Prefabs[2].Collider.NorthMM = -200, 800
	cases := []struct {
		headingMilliDeg          int64
		west, east, south, north int64
	}{
		{180_000, -500, 500, -200, 800}, // south: as made
		{0, -500, 500, -800, 200},       // north: its back to the south
		{90_000, -800, 200, -500, 500},  // east: its back to the west
		{270_000, -200, 800, -500, 500}, // west: its back to the east
	}
	for _, tc := range cases {
		spec.Pieces = []PieceSpec{{Prefab: "stone-block", HeadingMilliDeg: tc.headingMilliDeg}}
		c := mustContent(t, spec)
		if got, want := pieceBoxes(c)[0], physics.BoxMM(tc.west, tc.east, tc.south, tc.north, 0, 1000); got != want {
			t.Errorf("facing %d thousandths of a degree: got box %+v, want %+v", tc.headingMilliDeg, got, want)
		}
	}
}

func TestPieceSwitches(t *testing.T) {
	off, on := false, true
	spec := withPieces(testZ,
		PieceSpec{Prefab: "stone-block", HeadingMilliDeg: 180_000, Visible: &off},
		PieceSpec{Prefab: "stone-block", XMM: 1000, HeadingMilliDeg: 180_000, Active: &off},
	)
	c := mustContent(t, spec)
	if c.Pieces[0].Visible || !c.Pieces[1].Visible {
		t.Fatalf("got visible %v and %v, want the first one hidden", c.Pieces[0].Visible, c.Pieces[1].Visible)
	}
	if len(pieceBoxes(c)) != 1 {
		t.Fatalf("got %d boxes in the static world, want only the active piece's", len(pieceBoxes(c)))
	}

	// A switch for something the prefab doesn't have changes nothing: an
	// invisible wall (no Visual) stays invisible.
	spec = withPieces(testZ, PieceSpec{Prefab: "stone-block", HeadingMilliDeg: 180_000, Visible: &on})
	spec.Prefabs[2].Visual = nil
	if c := mustContent(t, spec); c.Pieces[0].Visible || len(pieceBoxes(c)) != 1 {
		t.Fatalf("an invisible wall: got visible %v with %d boxes, want hidden and solid", c.Pieces[0].Visible, len(pieceBoxes(c)))
	}
}

func TestAPieceMayCollideAsSeveralBoxes(t *testing.T) {
	// An arch: two posts and a lintel, from its model's UBX_ boxes.
	spec := withPieces(testZ, PieceSpec{Prefab: "stone-block", HeadingMilliDeg: 180_000})
	spec.Prefabs[2].Collider.Shape = "boxes"
	spec.Prefabs[2].Collider.Boxes = []BoxSpec{
		{-1500, -1000, -250, 250, 0, 2000},
		{1000, 1500, -250, 250, 0, 2000},
		{-1500, 1500, -250, 250, 2000, 2500},
	}
	c := mustContent(t, spec)
	if len(pieceBoxes(c)) != 3 || c.Prefab(3).Collider != nil {
		t.Fatalf("got %d boxes in the static world and collider %+v, want 3 boxes and no single shape", len(pieceBoxes(c)), c.Prefab(3).Collider)
	}
}

func TestNewContentRefusesBadPieces(t *testing.T) {
	cases := []struct {
		name   string
		change func(s *ContentSpec)
	}{
		{"a piece of a prefab that doesn't exist", func(s *ContentSpec) { s.Pieces[0].Prefab = "barrel" }},
		{"a prefab that can't be a piece", func(s *ContentSpec) { s.Pieces[0].Prefab = "garden-chair" }},
		{"a piece facing 45 degrees", func(s *ContentSpec) { s.Pieces[0].HeadingMilliDeg = 45_000 }},
		{"a piece facing a full turn", func(s *ContentSpec) { s.Pieces[0].HeadingMilliDeg = fullTurnMilliDeg }},
		{"a piece outside the map", func(s *ContentSpec) { s.Pieces[0].XMM = 4501 }},
		{"a piece below the world edge's floor", func(s *ContentSpec) { s.Pieces[0].ZMM = -edgeFloorMM - 1 }},
		{"too many pieces", func(s *ContentSpec) { s.Pieces = make([]PieceSpec, MaxPieces+1) }},
		{"a block that is not on the world layer", func(s *ContentSpec) { s.Prefabs[2].Collider.Layer = "prop" }},
		{"a block that can be pushed", func(s *ContentSpec) { s.Prefabs[2].Body = &BodySpec{Mode: "dynamic", MassG: 10_000} }},
		{"several boxes with a Control", func(s *ContentSpec) {
			s.Prefabs[2].Collider.Shape = "boxes"
			s.Prefabs[2].Collider.Boxes = []BoxSpec{{-500, 500, -500, 500, 0, 1000}}
			s.Prefabs[2].Control = true
		}},
		{"a collider of no boxes", func(s *ContentSpec) { s.Prefabs[2].Collider.Shape = "boxes" }},
		{"an entity of several boxes", func(s *ContentSpec) {
			s.Prefabs[2].Collider.Shape = "boxes"
			s.Prefabs[2].Collider.Boxes = []BoxSpec{{-500, 500, -500, 500, 0, 1000}}
			s.Placed = []PlacementSpec{{Prefab: "stone-block", HeadingMilliDeg: 180_000}}
		}},
	}
	for _, tc := range cases {
		spec := withPieces(testZ, PieceSpec{Prefab: "stone-block", HeadingMilliDeg: 180_000})
		tc.change(&spec)
		if _, err := NewContent(spec); err == nil {
			t.Errorf("%s: got content, want an error", tc.name)
		}
	}
}

// The static world's index hands over every solid that touches an area, and
// each one once, however many cells it covers. Checked against every box, for
// many random areas, on a map with boxes of every size, some of them reaching
// beyond its bounds.
func TestStaticWorldHandsEachBoxOnce(t *testing.T) {
	lv := mustLevel([]string{
		"#.##.#",
		"##..##",
		".####.",
		"#.#..#",
	}, 5000) // 30 x 20 m: x = -15..15 m, y = -10..10 m
	seed := uint32(11)
	random := func(n int64) int64 { // 0..n-1, the same sequence every run
		seed = seed*1664525 + 1013904223
		return int64(seed>>8) % n
	}
	var solids []physics.Solid
	for i := range 300 {
		x, y := random(36000)-18000, random(26000)-13000
		w, d := 100+random(12000), 100+random(12000)
		solids = append(solids, physics.BoxSolid(physics.BoxMM(x, x+w, y, y+d, int64(i), 1000+int64(i)))) // a different bottom each: no two alike
	}
	w, err := newStaticWorld(lv.Bounds(), solids)
	if err != nil {
		t.Fatal(err)
	}
	for range 3000 {
		x, y := physics.FromMM(random(40000)-20000), physics.FromMM(random(30000)-15000)
		area := physics.Box{
			Min: physics.Vec3{X: x, Y: y},
			Max: physics.Vec3{X: x + physics.FromMM(random(7000)), Y: y + physics.FromMM(random(7000)), Z: physics.FromMM(2000)},
		}
		near := w.SolidsNear(area, nil)
		for _, b := range solids {
			count := 0
			for _, n := range near {
				if n == b {
					count++
				}
			}
			if count > 1 || (count == 0 && area.Overlaps(b.Bounds)) {
				t.Fatalf("area %+v: box %+v handed over %d times; want once if it overlaps, at most once if not", area, b.Bounds, count)
			}
		}
	}
}
