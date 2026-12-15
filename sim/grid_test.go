package sim

import (
	"strings"

	"exodust/server/physics"
)

// A test's shorthand for a built map: the rows of a grid, as the map editor
// draws them, built here as exodustWeb's builder (Models/BuiltMap.cs,
// MapBuilder) builds them, except that it merges cells into as few solids as
// it can and this goes cell by cell: to a body the two are the same, since
// solids that only touch never catch it. Tests only: the server itself knows
// no grid (world.go, since 2026-12-15), and the tests written before that day
// keep their grids through this.
//
// A grid's rows run from north to south and its columns from west to east,
// '#' floor and '.' empty, centred on the origin; since 2026-12-15 also half
// cells, cut along a diagonal and named by the corner that keeps the floor,
// as on a numpad: '7' north-west, '9' north-east, '1' south-west, '3'
// south-east. Each floor cell is a slab from 5 cm below the ground plane up to
// its level (a quarter metre each, one character per cell in levels: '0' to
// '9', 'a' to 'z', 'A' to 'Z'); a half cell's, a triangle. A cell's floor runs
// along every side of a whole cell, and along the two sides that meet at a
// half cell's square corner; each side it runs along and the cell beyond
// doesn't gets an endless wall 5 cm thick just outside it, cut along the
// diagonal where the cell beyond is a half cell, to keep out of its floor.
// Every cut gets an endless wall too, inside the empty half: 7 cm along its
// sides, 5 cm across. A wall run goes along a line of the grid from corner to
// corner, 5 cm thick and centred on the line, reaching 2.5 cm past its ends,
// each piece rising its height above the higher floor beside it, or endless.
// Players appear on every floor cell, on its floor, facing south, in reading
// order: in the middle of a whole cell, at the heart of a half one (the middle
// of the circle that fits in it).

const (
	levelDigits   = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	levelStepMM   = 250
	wallMM        = 50 // a wall's thickness
	wallRunHalfMM = wallMM / 2
	cutWallMM     = 70 // a cut's wall, along the sides of the empty half
	slabBottomMM  = -50
	halfCells     = "7913"
)

// wallRun is a wall run of a test's grid: from corner (x1, y1) to corner
// (x2, y2), in mm, along X or along Y.
type wallRun struct {
	X1MM, Y1MM, X2MM, Y2MM int64
	HeightMM               int64 // above the higher floor beside it
	Endless                bool
}

// testGrid is a grid built for a test, and what the grid says about it.
type testGrid struct {
	level   *Level
	spawns  []SpawnSpec    // a spawn point on every floor cell, on its floor, facing south
	centres []physics.Vec3 // the same points
	walls   []physics.Box  // the endless walls along the floor's edges that are boxes, one per cell side

	rows         []string
	levels       []uint8
	width, depth int
	cellMM       int64
}

// gridOf builds the grid rows of cellMM cells, every cell at level 0.
func gridOf(rows []string, cellMM int64) testGrid { return gridWith(rows, cellMM, nil, nil) }

// mustLevel is gridOf's level, for tests that bring their own spawn points.
func mustLevel(rows []string, cellMM int64) *Level { return gridOf(rows, cellMM).level }

// gridWith builds the grid rows of cellMM cells, with levels (nil: all at
// 0) and wall runs. Bad rows panic: they are a test's own.
func gridWith(rows []string, cellMM int64, levels []string, runs []wallRun) testGrid {
	g := testGrid{rows: rows, width: len(rows[0]), depth: len(rows), cellMM: cellMM}
	g.levels = make([]uint8, g.width*g.depth)
	for r, row := range levels {
		for c := range len(row) {
			g.levels[r*g.width+c] = uint8(strings.IndexByte(levelDigits, row[c]))
		}
	}

	var solids []SolidSpec
	endless := func(minX, maxX, minY, maxY int64) {
		solids = append(solids, SolidSpec{Collides: true, Box: &BoxSpec{minX, maxX, minY, maxY, wallBottomMM, wallTopMM}})
	}
	for row := range g.depth {
		for col := range g.width {
			if !g.isFloor(row, col) {
				continue
			}
			minX, maxX, minY, maxY := g.cellBoundsMM(row, col)
			top := g.floorMM(row, col)
			if g.isHalf(row, col) {
				solids = append(solids, prism("ground", true, g.floorTriangle(row, col), slabBottomMM, top))
				solids = append(solids, prism("", true, g.cutWall(row, col), wallBottomMM, wallTopMM))
			} else {
				solids = append(solids, SolidSpec{Look: "ground", Collides: true, Box: &BoxSpec{minX, maxX, minY, maxY, slabBottomMM, top}})
			}
			for _, w := range []struct {
				side                   byte
				minX, maxX, minY, maxY int64
			}{
				{'n', minX, maxX, maxY, maxY + wallMM},
				{'s', minX, maxX, minY - wallMM, minY},
				{'w', minX - wallMM, minX, minY, maxY},
				{'e', maxX, maxX + wallMM, minY, maxY},
			} {
				r, c := neighbour(row, col, w.side)
				switch {
				case !g.faces(row, col, w.side):
				case g.isHalf(r, c):
					solids = append(solids, prism("", true, g.wallInto(r, c, opposite(w.side)), wallBottomMM, wallTopMM))
				default:
					endless(w.minX, w.maxX, w.minY, w.maxY)
					g.walls = append(g.walls, physics.BoxMM(w.minX, w.maxX, w.minY, w.maxY, wallBottomMM, wallTopMM))
				}
			}
			x, y := g.spawnPointMM(row, col)
			g.spawns = append(g.spawns, SpawnSpec{XMM: x, YMM: y, ZMM: top, HeadingMilliDeg: halfTurnMilliDeg})
			g.centres = append(g.centres, physics.Vec3{X: physics.FromMM(x), Y: physics.FromMM(y), Z: physics.FromMM(top)})
		}
	}

	for _, w := range runs {
		i1, j1 := g.cornerOf(w.X1MM, w.Y1MM)
		i2, j2 := g.cornerOf(w.X2MM, w.Y2MM)
		piece := func(minX, maxX, minY, maxY, baseMM int64) {
			if w.Endless {
				endless(minX, maxX, minY, maxY)
				return
			}
			solids = append(solids, SolidSpec{Look: "fence", Collides: true, Box: &BoxSpec{minX, maxX, minY, maxY, slabBottomMM, baseMM + w.HeightMM}})
		}
		west, north, cell, half := g.westMM(), g.northMM(), g.cellMM, int64(wallRunHalfMM)
		if i1 == i2 { // along X, on the line between rows i-1 and i
			y := north - int64(i1)*cell
			j0, jn := min(j1, j2), max(j1, j2)
			for j := j0; j < jn; j++ {
				lo, hi := west+int64(j)*cell, west+int64(j+1)*cell
				if j == j0 {
					lo -= half
				}
				if j == jn-1 {
					hi += half
				}
				piece(lo, hi, y-half, y+half, max(g.topAlong(i1-1, j, 's'), g.topAlong(i1, j, 'n')))
			}
		} else { // along Y, on the line between columns j-1 and j
			x := west + int64(j1)*cell
			i0, in := min(i1, i2), max(i1, i2)
			for i := i0; i < in; i++ {
				lo, hi := north-int64(i+1)*cell, north-int64(i)*cell // south and north ends of this piece
				if i == in-1 {
					lo -= half
				}
				if i == i0 {
					hi += half
				}
				piece(x-half, x+half, lo, hi, max(g.topAlong(i, j1-1, 'e'), g.topAlong(i, j1, 'w')))
			}
		}
	}

	bounds := Bounds{WestMM: g.westMM(), EastMM: -g.westMM(), SouthMM: -g.northMM(), NorthMM: g.northMM()}
	lv, err := NewLevel(LevelConfig{Bounds: bounds, Solids: solids})
	if err != nil {
		panic(err)
	}
	g.level = lv
	return g
}

// shape is cell (row, col)'s character; outside the grid, empty.
func (g testGrid) shape(row, col int) byte {
	if row < 0 || row >= g.depth || col < 0 || col >= g.width {
		return '.'
	}
	return g.rows[row][col]
}

// isFloor reports whether cell (row, col) has floor, whole or half.
func (g testGrid) isFloor(row, col int) bool {
	s := g.shape(row, col)
	return s == '#' || strings.IndexByte(halfCells, s) >= 0
}

// isHalf reports whether cell (row, col) is a half cell.
func (g testGrid) isHalf(row, col int) bool {
	return strings.IndexByte(halfCells, g.shape(row, col)) >= 0
}

// covers reports whether the floor of cell (row, col) runs along its side
// ('n', 'e', 's' or 'w'): every side of a whole cell, the two that meet at a
// half cell's square corner.
func (g testGrid) covers(row, col int, side byte) bool {
	sides := map[byte]string{'#': "nesw", '7': "nw", '9': "ne", '3': "es", '1': "sw"}[g.shape(row, col)]
	return strings.IndexByte(sides, side) >= 0
}

// faces reports whether a side of cell (row, col) is an edge of the floor:
// covered on this side, and not on the other.
func (g testGrid) faces(row, col int, side byte) bool {
	r, c := neighbour(row, col, side)
	return g.covers(row, col, side) && !g.covers(r, c, opposite(side))
}

// topAlong is the height of cell (row, col)'s floor along its side, 0 where
// its floor doesn't run along it.
func (g testGrid) topAlong(row, col int, side byte) int64 {
	if !g.covers(row, col, side) {
		return 0
	}
	return g.floorMM(row, col)
}

// neighbour is the cell beyond a side of cell (row, col).
func neighbour(row, col int, side byte) (int, int) {
	switch side {
	case 'n':
		return row - 1, col
	case 's':
		return row + 1, col
	case 'w':
		return row, col - 1
	}
	return row, col + 1
}

// opposite is the side facing back from the cell beyond.
func opposite(side byte) byte { return map[byte]byte{'n': 's', 's': 'n', 'w': 'e', 'e': 'w'}[side] }

// floorMM is the height of cell (row, col)'s floor; 0 for an empty cell or
// one outside the grid.
func (g testGrid) floorMM(row, col int) int64 {
	if !g.isFloor(row, col) {
		return 0
	}
	return int64(g.levels[row*g.width+col]) * levelStepMM
}

// westMM and northMM are the grid's west and north edges: it is centred on
// the origin.
func (g testGrid) westMM() int64  { return -int64(g.width) * g.cellMM / 2 }
func (g testGrid) northMM() int64 { return int64(g.depth) * g.cellMM / 2 }

// cellBoundsMM returns cell (row, col) seen from above: west, east, south,
// north. Rows count from the north edge down.
func (g testGrid) cellBoundsMM(row, col int) (minX, maxX, minY, maxY int64) {
	minX = g.westMM() + int64(col)*g.cellMM
	maxY = g.northMM() - int64(row)*g.cellMM
	return minX, minX + g.cellMM, maxY - g.cellMM, maxY
}

// corner returns one of cell (row, col)'s corners: 0 north-west, 1
// north-east, 2 south-east, 3 south-west (clockwise, as seen from above).
func (g testGrid) corner(row, col, k int) [2]int64 {
	minX, maxX, minY, maxY := g.cellBoundsMM(row, col)
	return [4][2]int64{{minX, maxY}, {maxX, maxY}, {maxX, minY}, {minX, minY}}[k%4]
}

// squareCorner is the corner where a half cell's floor has its square angle;
// its empty half has its own at the opposite one, squareCorner + 2.
func (g testGrid) squareCorner(row, col int) int {
	return map[byte]int{'7': 0, '9': 1, '3': 2, '1': 3}[g.shape(row, col)]
}

// floorTriangle is a half cell's floor: its square corner and the two beside it.
func (g testGrid) floorTriangle(row, col int) [][2]int64 {
	k := g.squareCorner(row, col)
	return [][2]int64{g.corner(row, col, k), g.corner(row, col, k+1), g.corner(row, col, k+3)}
}

// cutWall is the wall along a half cell's cut, inside its empty half: from
// one end of the cut to the other, and 7 cm back along each side of the
// empty half towards its square corner.
func (g testGrid) cutWall(row, col int) [][2]int64 {
	k := g.squareCorner(row, col)
	square := g.corner(row, col, k+2)
	p, q := g.corner(row, col, k+1), g.corner(row, col, k+3)
	toward := func(from, to [2]int64, mm int64) [2]int64 {
		return [2]int64{from[0] + mm*sign(to[0]-from[0]), from[1] + mm*sign(to[1]-from[1])}
	}
	return [][2]int64{p, q, toward(q, square, cutWallMM), toward(p, square, cutWallMM)}
}

// wallInto is the wall a neighbour puts along side of half cell (row, col),
// a side of its empty half: 5 cm into that half, its end at the cut cut along
// the diagonal, so it keeps out of the floor.
func (g testGrid) wallInto(row, col int, side byte) [][2]int64 {
	ends := map[byte][2]int{'n': {0, 1}, 'e': {1, 2}, 's': {2, 3}, 'w': {3, 0}}[side]
	squareK := g.squareCorner(row, col) + 2
	a, b := g.corner(row, col, ends[0]), g.corner(row, col, ends[1])
	if ends[1] == squareK%4 {
		a, b = b, a // a: the empty half's square corner; b: where the cut meets the side
	}
	d := map[byte][2]int64{'n': {0, -1}, 's': {0, 1}, 'w': {1, 0}, 'e': {-1, 0}}[side] // into the cell
	t := [2]int64{sign(b[0] - a[0]), sign(b[1] - a[1])}                                // along the side, from a to b
	return [][2]int64{a, b, {b[0] + wallMM*(d[0]-t[0]), b[1] + wallMM*(d[1]-t[1])}, {a[0] + wallMM*d[0], a[1] + wallMM*d[1]}}
}

// spawnPointMM is where players appear on floor cell (row, col): the middle
// of a whole cell; on a half cell, the middle of the circle that fits in it,
// (2 - √2) / 2 of a side from its square corner along both sides, to the
// millimetre.
func (g testGrid) spawnPointMM(row, col int) (int64, int64) {
	minX, maxX, minY, maxY := g.cellBoundsMM(row, col)
	if !g.isHalf(row, col) {
		return (minX + maxX) / 2, (minY + maxY) / 2
	}
	inset := (g.cellMM*29_289_321_881 + 50_000_000_000) / 100_000_000_000
	c := g.corner(row, col, g.squareCorner(row, col))
	x, y := c[0]+inset, c[1]+inset
	if c[0] == maxX {
		x = c[0] - inset
	}
	if c[1] == maxY {
		y = c[1] - inset
	}
	return x, y
}

// cellAt returns which cell the point (x, y), in mm, is in: a point on the
// line between two cells belongs to the one east or south of it.
func (g testGrid) cellAt(xMM, yMM int64) (row, col int) {
	return int((g.northMM() - yMM) / g.cellMM), int((xMM - g.westMM()) / g.cellMM)
}

// cornerOf returns which corner of the grid (x, y) is: its corner row and
// column. It must be one.
func (g testGrid) cornerOf(xMM, yMM int64) (i, j int) {
	return int((g.northMM() - yMM) / g.cellMM), int((xMM - g.westMM()) / g.cellMM)
}

// prism is a solid standing straight up on footprint, a convex polygon seen
// from above, from bottom to top: as MapBuilder's Prism makes them, its
// corners the bottom ring then the top one, its faces counter-clockwise seen
// from outside. Look "": not drawn.
func prism(look string, collides bool, footprint [][2]int64, bottom, top int64) SolidSpec {
	ring := footprint
	var twiceArea int64
	for i, a := range ring {
		b := ring[(i+1)%len(ring)]
		twiceArea += a[0]*b[1] - b[0]*a[1]
	}
	if twiceArea < 0 { // clockwise: turn it round
		ring = make([][2]int64, len(footprint))
		for i, p := range footprint {
			ring[len(footprint)-1-i] = p
		}
	}
	n := len(ring)
	ss := SolidSpec{Look: look, Collides: collides}
	for _, z := range []int64{bottom, top} {
		for _, p := range ring {
			ss.Corners = append(ss.Corners, [3]int64{p[0], p[1], z})
		}
	}
	bottomFace := make([]int, n)
	topFace := make([]int, n)
	for i := range n {
		bottomFace[i] = n - 1 - i
		topFace[i] = n + i
	}
	ss.Faces = append(ss.Faces, bottomFace, topFace)
	for i := range n {
		j := (i + 1) % n
		ss.Faces = append(ss.Faces, []int{i, j, n + j, n + i})
	}
	return ss
}

// sign is -1, 0 or 1.
func sign(v int64) int64 {
	switch {
	case v < 0:
		return -1
	case v > 0:
		return 1
	}
	return 0
}

// staticOf is the static world of a level with nothing else in it: its
// solids that collide.
func staticOf(lv *Level) *staticWorld {
	w, err := newStaticWorld(lv.bounds, lv.solids)
	if err != nil {
		panic(err)
	}
	return w
}
