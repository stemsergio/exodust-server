package sim

import (
	"strings"

	"exodust/server/physics"
)

// A test's shorthand for a built map: the rows of a grid, as the map editor
// draws them, built here as exodustWeb's builder (Models/MapBuilder.cs)
// builds them, except that it merges cells into as few solids as it can and
// this goes cell by cell: to a body the two are the same, since boxes that
// only touch never catch it. Tests only: the server itself knows no grid
// (world.go, since 2026-12-15), and the tests written before that day keep
// their grids through this.
//
// A grid's rows run from north to south and its columns from west to east,
// '#' floor and '.' empty, centred on the origin. Each floor cell is a slab
// from 5 cm below the ground plane up to its level (a quarter metre each,
// one character per cell in levels: '0' to '9', 'a' to 'z', 'A' to 'Z'), and
// each of its sides that faces an empty cell or the grid's edge has an
// endless wall 5 cm thick just outside it. A wall run goes along a line of
// the grid from corner to corner, 5 cm thick and centred on the line,
// reaching 2.5 cm past its ends, each piece rising its height above the
// higher floor beside it, or endless. Players appear in the middle of every
// floor cell, on its floor, facing south, in reading order.

const (
	levelDigits   = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	levelStepMM   = 250
	wallMM        = 50 // a wall's thickness
	wallRunHalfMM = wallMM / 2
	slabBottomMM  = -50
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
	spawns  []SpawnSpec    // the middle of every floor cell, on its floor, facing south
	centres []physics.Vec3 // the same points
	walls   []physics.Box  // the endless walls along the floor's edges, one per cell side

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
			solids = append(solids, SolidSpec{Look: "ground", Collides: true, Box: &BoxSpec{minX, maxX, minY, maxY, slabBottomMM, top}})
			for _, w := range []struct {
				faces                  bool
				minX, maxX, minY, maxY int64
			}{
				{!g.isFloor(row-1, col), minX, maxX, maxY, maxY + wallMM}, // north
				{!g.isFloor(row+1, col), minX, maxX, minY - wallMM, minY}, // south
				{!g.isFloor(row, col-1), minX - wallMM, minX, minY, maxY}, // west
				{!g.isFloor(row, col+1), maxX, maxX + wallMM, minY, maxY}, // east
			} {
				if w.faces {
					endless(w.minX, w.maxX, w.minY, w.maxY)
					g.walls = append(g.walls, physics.BoxMM(w.minX, w.maxX, w.minY, w.maxY, wallBottomMM, wallTopMM))
				}
			}
			centre := physics.Vec3{X: physics.FromMM((minX + maxX) / 2), Y: physics.FromMM((minY + maxY) / 2), Z: physics.FromMM(top)}
			g.spawns = append(g.spawns, SpawnSpec{XMM: (minX + maxX) / 2, YMM: (minY + maxY) / 2, ZMM: top, HeadingMilliDeg: halfTurnMilliDeg})
			g.centres = append(g.centres, centre)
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
				piece(lo, hi, y-half, y+half, max(g.floorMM(i1-1, j), g.floorMM(i1, j)))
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
				piece(x-half, x+half, lo, hi, max(g.floorMM(i, j1-1), g.floorMM(i, j1)))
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

// isFloor reports whether cell (row, col) is floor; outside the grid is empty.
func (g testGrid) isFloor(row, col int) bool {
	return row >= 0 && row < g.depth && col >= 0 && col < g.width && g.rows[row][col] == '#'
}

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

// staticOf is the static world of a level with nothing else in it: its
// solids that collide.
func staticOf(lv *Level) *staticWorld {
	w, err := newStaticWorld(lv.bounds, lv.solids)
	if err != nil {
		panic(err)
	}
	return w
}
