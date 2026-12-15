package sim

import (
	"errors"
	"fmt"
	"math/big"
	"slices"

	"exodust/server/physics"
)

// The level: the static part of the world, the map as built (since
// 2026-12-15). Maps are drawn in exodustWeb's map editor on a grid of 5 m
// cells, with levels, wall runs and, later, half cells and ramps; that grid
// is the editor's, and its limits are the editor's alone (Sergio, that day:
// the map built and deployed to the game is one uniform piece, like any
// game's map, so that no technical limit of the editor ever reaches the
// game). exodustWeb's builder (Models/MapBuilder.cs) turns a map into world
// geometry, and this server plays only that: it knows no cells.
//
// The geometry is a list of solids (Sergio chose convex solids as its first
// kind of shape, the same day; ../MAPS.md, "The built map"): boxes square to
// the axes, or hulls, convex shapes given by their corners and faces, at any
// angle (physics/solid.go). Each solid may collide, may be drawn, or both:
//
//   - collides: physics stops bodies against it (the floors, walls and
//     cliffs). The map's edges are walls with no end, from 1 m below the
//     world edge's floor to 1 m above its ceiling (Sergio, 2026-12-11, known
//     bug 2 in exodustWeb's KNOWN_BUGS.md): nothing leaves the map over them,
//     and nothing gets under its floors.
//   - look: what clients draw it as, by name ("ground", "edge", "fence"...;
//     each client picks the art, as for models). "": not drawn, like the
//     endless walls, which the builder doubles with a kerb 0.5 m high, drawn
//     and not colliding, to show where the map ends.
//
// The Level never changes while it is played, so it lives outside State:
// Tick only reads it, and every tick shares the same one. Physics moves
// bodies against the static world (pieces.go), which is the level's solids
// that collide plus the boxes of the map's pieces.

const (
	// MaxSideMM is the longest a map side may be: 1 km.
	MaxSideMM = 1_000_000
	// MaxSolids is the most solids a built map has (exodustWeb's MapBuilder
	// stays far below it: it merges cells into as few as it can).
	MaxSolids = 200_000

	maxHullCorners = 64 // corners of a hull, and corners of one face
	maxHullFaces   = 64

	// The endless walls reach from 1 m below the world edge's floor to 1 m
	// above its ceiling (rules.go): a body beyond either end is already gone,
	// so no body ever finds an end to a wall. No solid reaches further.
	wallBottomMM = -edgeFloorMM - edgeMarginMM // -11 m
	wallTopMM    = edgeCeilMM + edgeMarginMM   // 1 001 m
)

// Bounds is a map's rectangle seen from above, in mm: where its things may
// stand, and what the world edge keeps everything near (rules.go).
type Bounds struct {
	WestMM, EastMM, SouthMM, NorthMM int64
}

// Level is the map being played: its rectangle and its solids.
type Level struct {
	bounds Bounds
	solids []physics.Solid // the solids that collide, in the map's order
	drawn  []SolidSpec     // the solids clients draw, in the map's order, as received
}

// LevelConfig is everything a level is built from: a built map's bounds and
// solids.
type LevelConfig struct {
	Bounds Bounds
	Solids []SolidSpec
}

// SolidSpec is a solid as the built map gives it, in mm: a box, or the
// corners and faces of a hull.
type SolidSpec struct {
	Look     string // what clients draw it as; "": it isn't drawn
	Collides bool   // physics stops bodies against it

	Box     *BoxSpec   // a box square to the axes; nil for a hull
	Corners [][3]int64 // a hull's corners: x, y, z
	Faces   [][]int    // a hull's faces: the indices of their corners, counter-clockwise seen from outside
}

// NewLevel checks cfg and builds the level it describes. Anything wrong gives
// an error that says where, never a half-built level: the map comes from
// outside this program, so it is checked like any other input.
func NewLevel(cfg LevelConfig) (*Level, error) {
	b := cfg.Bounds
	switch {
	case !withinMap(b.WestMM) || !withinMap(b.EastMM) || !withinMap(b.SouthMM) || !withinMap(b.NorthMM):
		return nil, fmt.Errorf("the map's bounds reach beyond %d m from the middle", MaxSideMM/1000)
	case b.WestMM >= b.EastMM || b.SouthMM >= b.NorthMM:
		return nil, errors.New("the map's bounds are empty: west must be below east, and south below north")
	case b.EastMM-b.WestMM > MaxSideMM || b.NorthMM-b.SouthMM > MaxSideMM:
		return nil, fmt.Errorf("the map is more than %d m a side", MaxSideMM/1000)
	case len(cfg.Solids) > MaxSolids:
		return nil, fmt.Errorf("%d solids; at most %d", len(cfg.Solids), MaxSolids)
	}

	lv := &Level{bounds: b}
	for i, ss := range cfg.Solids {
		if err := ss.check(); err != nil {
			return nil, fmt.Errorf("solid %d: %w", i+1, err)
		}
		if ss.Collides {
			lv.solids = append(lv.solids, ss.solid())
		}
		if ss.Look != "" {
			lv.drawn = append(lv.drawn, ss.clone()) // our own copy: the caller can't change the level afterwards
		}
	}
	if len(lv.solids) == 0 {
		return nil, errors.New("no solid collides: there is nothing to stand on")
	}
	return lv, nil
}

// Bounds returns the map's rectangle.
func (lv *Level) Bounds() Bounds { return lv.bounds }

// Drawn returns the solids clients draw, for sending them in the welcome.
// The slice is the level's own: read it, never change it.
func (lv *Level) Drawn() []SolidSpec { return lv.drawn }

// check reports what is wrong with a solid, or nil.
func (ss SolidSpec) check() error {
	switch {
	case ss.Look != "" && !isName(ss.Look):
		return fmt.Errorf("its look %q is not a name: 1 to %d lower-case letters and digits, in groups joined by single hyphens", ss.Look, maxNameLength)
	case ss.Look == "" && !ss.Collides:
		return errors.New("it neither collides nor is drawn")
	case ss.Box != nil && (ss.Corners != nil || ss.Faces != nil):
		return errors.New("it is a box or a hull (corners and faces), not both")
	case ss.Box != nil:
		return checkBox(*ss.Box)
	}
	return checkHull(ss.Corners, ss.Faces)
}

// checkBox reports what is wrong with a box solid, or nil.
func checkBox(b BoxSpec) error {
	switch {
	case !withinMap(b.WestMM) || !withinMap(b.EastMM) || !withinMap(b.SouthMM) || !withinMap(b.NorthMM):
		return fmt.Errorf("it reaches beyond %d m from the middle of the map", MaxSideMM/1000)
	case b.BottomMM < wallBottomMM || b.TopMM > wallTopMM:
		return fmt.Errorf("it reaches below %d mm or above %d mm", wallBottomMM, wallTopMM)
	case b.WestMM >= b.EastMM || b.SouthMM >= b.NorthMM || b.BottomMM >= b.TopMM:
		return errors.New("its box is empty: west must be below east, south below north, and bottom below top")
	}
	return nil
}

// checkHull reports what is wrong with a hull, or nil: its corners must be in
// range, and its faces must close a convex solid with some volume, each face
// flat and its corners counter-clockwise seen from outside. All of it on the
// whole millimetres as received, so the answer is exact.
func checkHull(corners [][3]int64, faces [][]int) error {
	switch {
	case len(corners) < 4 || len(corners) > maxHullCorners:
		return fmt.Errorf("a hull has 4 to %d corners, not %d", maxHullCorners, len(corners))
	case len(faces) < 4 || len(faces) > maxHullFaces:
		return fmt.Errorf("a hull has 4 to %d faces, not %d", maxHullFaces, len(faces))
	}
	for k, c := range corners {
		if !withinMap(c[0]) || !withinMap(c[1]) || c[2] < wallBottomMM || c[2] > wallTopMM {
			return fmt.Errorf("corner %d is beyond the map's limits", k+1)
		}
	}

	// Closed: every edge, walked one way by one face, is walked the other way
	// by another, and by no other. Then the faces turn the same way.
	edges := make(map[[2]int]bool) // only looked up, never walked
	used := make([]bool, len(corners))
	for f, face := range faces {
		if len(face) < 3 || len(face) > maxHullCorners {
			return fmt.Errorf("face %d has %d corners; a face has 3 to %d", f+1, len(face), maxHullCorners)
		}
		for i, c := range face {
			if c < 0 || c >= len(corners) {
				return fmt.Errorf("face %d names corner %d, which isn't there", f+1, c+1)
			}
			if slices.Index(face, c) != i {
				return fmt.Errorf("face %d names corner %d twice", f+1, c+1)
			}
			e := [2]int{c, face[(i+1)%len(face)]}
			if edges[e] {
				return fmt.Errorf("face %d walks the edge from corner %d to %d the way another face does: faces turn counter-clockwise, seen from outside", f+1, e[0]+1, e[1]+1)
			}
			edges[e] = true
			used[c] = true
		}
	}
	for f, face := range faces {
		for i, c := range face {
			if next := face[(i+1)%len(face)]; !edges[[2]int{next, c}] {
				return fmt.Errorf("it isn't closed: no face is on the other side of face %d's edge from corner %d to %d", f+1, c+1, next+1)
			}
		}
	}
	if k := slices.Index(used, false); k >= 0 {
		return fmt.Errorf("corner %d is on no face", k+1)
	}

	// Flat, convex and outward: every corner of the hull is on each face's
	// plane or behind it (inside), the face's own corners on it, and some
	// corner behind every face, so the hull has volume.
	for f, face := range faces {
		n := newellMM(corners, face)
		if n == ([3]int64{}) {
			return fmt.Errorf("face %d has no area", f+1)
		}
		o := corners[face[0]]
		behind := false
		for k, c := range corners {
			side := signedDistance(n, [3]int64{c[0] - o[0], c[1] - o[1], c[2] - o[2]})
			switch {
			case side != 0 && slices.Contains(face, k):
				return fmt.Errorf("face %d isn't flat", f+1)
			case side > 0:
				return fmt.Errorf("it isn't convex, or face %d is turned inside out: corner %d is in front of it", f+1, k+1)
			case side < 0:
				behind = true
			}
		}
		if !behind {
			return errors.New("it is flat: it has no volume")
		}
	}
	return nil
}

// newellMM returns a vector out of face (counter-clockwise seen from
// outside), in whole millimetres, by Newell's method, measured from the
// face's first corner: within 1 km each part stays below 2⁵⁰.
func newellMM(corners [][3]int64, face []int) [3]int64 {
	o := corners[face[0]]
	var n [3]int64
	for i := range face {
		a, b := corners[face[i]], corners[face[(i+1)%len(face)]]
		ax, ay, az := a[0]-o[0], a[1]-o[1], a[2]-o[2]
		bx, by, bz := b[0]-o[0], b[1]-o[1], b[2]-o[2]
		n[0] += (ay - by) * (az + bz)
		n[1] += (az - bz) * (ax + bx)
		n[2] += (ax - bx) * (ay + by)
	}
	return n
}

// signedDistance returns the sign of n·d, exactly: big numbers, since n·d
// can pass 2⁶³. Only maps loading call it.
func signedDistance(n, d [3]int64) int {
	var sum, term big.Int
	for i := range 3 {
		term.Mul(big.NewInt(n[i]), big.NewInt(d[i]))
		sum.Add(&sum, &term)
	}
	return sum.Sign()
}

// solid turns a checked solid into what physics moves bodies against.
func (ss SolidSpec) solid() physics.Solid {
	if b := ss.Box; b != nil {
		return physics.BoxSolid(physics.BoxMM(b.WestMM, b.EastMM, b.SouthMM, b.NorthMM, b.BottomMM, b.TopMM))
	}
	corners := make([]physics.Vec3, len(ss.Corners))
	for i, c := range ss.Corners {
		corners[i] = physics.Vec3{X: physics.FromMM(c[0]), Y: physics.FromMM(c[1]), Z: physics.FromMM(c[2])}
	}
	return physics.HullSolid(corners, ss.Faces)
}

// clone returns a copy of ss that shares nothing with it.
func (ss SolidSpec) clone() SolidSpec {
	if ss.Box != nil {
		b := *ss.Box
		ss.Box = &b
	}
	ss.Corners = slices.Clone(ss.Corners)
	faces := make([][]int, len(ss.Faces))
	for i, f := range ss.Faces {
		faces[i] = slices.Clone(f)
	}
	if ss.Faces == nil {
		faces = nil
	}
	ss.Faces = faces
	return ss
}

// The Tetris Z of 5 m cells, built as exodustWeb's builder builds it:
//
//	x =    -7.5        -2.5        2.5        7.5
//	y = +5    +----------+----------+                   north
//	          | cell 0,0 | cell 0,1 |                     ^
//	y =  0    +----------+          +----------+          |
//	                     | cell 1,1 | cell 1,2 |
//	y = -5               +----------+----------+
//
// Two floor slabs, one per row, 5 cm thick with their tops at 0. The edges
// are eight runs of wall, 5 cm thick just outside the floor, each endless and
// doubled by a kerb drawn 0.5 m high; a run along X that ends at an outside
// corner reaches 5 cm further, to close the corner.
var (
	zSlabs = []BoxSpec{
		{WestMM: -7500, EastMM: 2500, SouthMM: 0, NorthMM: 5000, BottomMM: -50, TopMM: 0},
		{WestMM: -2500, EastMM: 7500, SouthMM: -5000, NorthMM: 0, BottomMM: -50, TopMM: 0},
	}
	zEdges = [][4]int64{ // west, east, south, north
		{-7550, 2550, 5000, 5050},   // north of row 0
		{-7550, -2500, -50, 0},      // south of cell 0,0
		{-7550, -7500, 0, 5000},     // west of cell 0,0
		{2500, 2550, 0, 5000},       // east of cell 0,1
		{2500, 7550, 0, 50},         // north of cell 1,2
		{-2550, -2500, -5000, 0},    // west of cell 1,1
		{-2550, 7550, -5050, -5000}, // south of row 1
		{7500, 7550, -5000, 0},      // east of cell 1,2
	}
	// zSpawns are the middles of the Z's cells, in reading order, facing south.
	zSpawns = []SpawnSpec{
		{XMM: -5000, YMM: 2500, HeadingMilliDeg: halfTurnMilliDeg},
		{XMM: 0, YMM: 2500, HeadingMilliDeg: halfTurnMilliDeg},
		{XMM: 0, YMM: -2500, HeadingMilliDeg: halfTurnMilliDeg},
		{XMM: 5000, YMM: -2500, HeadingMilliDeg: halfTurnMilliDeg},
	}
)

// DefaultLevel is the Tetris Z, built: what the server plays when exodustWeb
// has no map for it or can't be reached (DefaultContent, with zSpawns).
func DefaultLevel() *Level {
	var solids []SolidSpec
	for _, s := range zSlabs {
		solids = append(solids, SolidSpec{Look: "ground", Collides: true, Box: &s})
	}
	for _, e := range zEdges {
		solids = append(solids,
			SolidSpec{Collides: true, Box: &BoxSpec{WestMM: e[0], EastMM: e[1], SouthMM: e[2], NorthMM: e[3], BottomMM: wallBottomMM, TopMM: wallTopMM}},
			SolidSpec{Look: "edge", Box: &BoxSpec{WestMM: e[0], EastMM: e[1], SouthMM: e[2], NorthMM: e[3], BottomMM: -50, TopMM: 500}})
	}
	lv, err := NewLevel(LevelConfig{Bounds: Bounds{WestMM: -7500, EastMM: 7500, SouthMM: -5000, NorthMM: 5000}, Solids: solids})
	if err != nil {
		panic(err) // the solids above are wrong: a bug in this file, not bad input
	}
	return lv
}
