package sim

import (
	"errors"
	"fmt"
	"slices"

	"exodust/server/physics"
)

// The level: the static part of the world. It is made in exodustWeb's map
// editor and arrives here as a grid of square cells seen from above, one
// string per row:
//
//	"##."      # = floor, . = empty. Row 0 is the north edge,
//	".##"      column 0 the west edge.
//
// Axes (../COORDINATES.md): X east, Y north, Z up; the floor is the X/Y plane.
// With 5 m cells and the grid centred on the origin, that grid is the Z of
// Tetris:
//
//	x =    -7.5        -2.5        2.5        7.5
//	y = +5    +----------+----------+                   north
//	          | cell 0,0 | cell 0,1 |                     ^
//	y =  0    +----------+          +----------+          |
//	                     | cell 1,1 | cell 1,2 |
//	y = -5               +----------+----------+
//
// Walls are not stored anywhere: NewLevel puts one along every side of a
// floor cell that faces an empty cell or the edge of the grid. The browser
// derives the same walls to draw them (wwwroot/game/level.js in exodustWeb),
// but only these ones stop bodies. The Level is the grid's part of the static
// world physics moves bodies against: it hands its walls over through
// SolidsNear, and its floor through GroundAt. The map's pieces are the other
// part (pieces.go, since 2026-12-06): the Content's static world asks the
// Level first, then adds their boxes.

const (
	// MaxSideMM is the longest a map side may be: 1 km.
	MaxSideMM = 1_000_000
	// MinCellMM is the smallest cell side: 1 m. The map editor uses 5 m.
	MinCellMM = 1_000
	// Every wall is 5 cm thick and 0.5 m high, as the browser draws it
	// (WALL_M and WALL_HEIGHT_M in wwwroot/game/level.js).
	wallThicknessMM = 50
	wallHeightMM    = 500
)

// Level is the map being played. It never changes while it is played, so it
// lives outside State: Tick only reads it, and every tick shares the same one.
type Level struct {
	rows   []string // the grid as received; never modified
	width  int      // cells per row (west to east)
	depth  int      // number of rows (north to south)
	cellMM int64    // side of one cell, in mm

	// walls[row*width+col] are the walls along the sides of that floor cell
	// (none for an empty one). Kept per cell so that finding the walls near a
	// body means looking at a few cells, not at every wall of the map: see
	// SolidsNear. Solid walls always block: the per-map switch that let bodies
	// through them went away with map documents version 2 (plan step 6).
	walls [][]physics.Box

	// centres are the middle of every floor cell, on the floor, in reading
	// order: where players appear on a map without spawn points.
	centres []physics.Vec3
}

// The Level is the static world of physics.Step.
var _ physics.StaticWorld = (*Level)(nil)

// LevelConfig is everything a level is built from.
type LevelConfig struct {
	Rows   []string // the grid: '#' floor, '.' empty; row 0 north, column 0 west
	CellMM int64    // side of one cell, in mm
}

// NewLevel builds a level from cfg. A malformed or oversized grid gives an
// error, never a half-built level: the map comes from outside this program,
// so it is checked like any other input.
func NewLevel(cfg LevelConfig) (*Level, error) {
	rows, cellMM := cfg.Rows, cfg.CellMM
	if len(rows) == 0 || len(rows[0]) == 0 {
		return nil, errors.New("the grid is empty")
	}
	if cellMM < MinCellMM || cellMM > MaxSideMM {
		return nil, fmt.Errorf("a cell of %d mm is outside %d..%d mm", cellMM, MinCellMM, MaxSideMM)
	}
	width, depth := len(rows[0]), len(rows)
	if int64(width)*cellMM > MaxSideMM || int64(depth)*cellMM > MaxSideMM {
		return nil, fmt.Errorf("%d x %d cells of %d mm is more than %d m per side", width, depth, cellMM, MaxSideMM/1000)
	}

	floors := 0
	for r, row := range rows {
		if len(row) != width {
			return nil, fmt.Errorf("row %d has %d cells, want %d", r, len(row), width)
		}
		for c := range len(row) {
			switch row[c] {
			case '#':
				floors++
			case '.':
			default:
				return nil, fmt.Errorf("cell (%d, %d) is %q: only '#' and '.' are allowed", r, c, row[c])
			}
		}
	}
	if floors == 0 {
		return nil, errors.New("the grid has no floor")
	}

	lv := &Level{
		rows:    slices.Clone(rows), // our own copy: the caller can't change the level afterwards
		width:   width,
		depth:   depth,
		cellMM:  cellMM,
		walls:   make([][]physics.Box, width*depth),
		centres: make([]physics.Vec3, 0, floors),
	}
	for row := range depth {
		for col := range width {
			if lv.isFloor(row, col) {
				lv.walls[row*width+col] = lv.wallsOfCell(row, col)
				lv.centres = append(lv.centres, lv.centreOfCell(row, col))
			}
		}
	}
	return lv, nil
}

// DefaultLevel is the Tetris Z with 5 m cells: what the server plays when
// exodustWeb has no map for it or can't be reached.
func DefaultLevel() *Level {
	lv, err := NewLevel(LevelConfig{Rows: []string{"##.", ".##"}, CellMM: 5000})
	if err != nil {
		panic(err) // the grid above is wrong: a bug in this file, not bad input
	}
	return lv
}

// Rows returns the grid, for sending it to the browsers. It is a copy, so the
// level stays as it is whatever the caller does with it.
func (lv *Level) Rows() []string { return slices.Clone(lv.rows) }

// CellMM returns the side of one cell, in mm.
func (lv *Level) CellMM() int64 { return lv.cellMM }

// isFloor reports whether cell (row, col) is floor. Outside the grid is empty,
// so the cells on the border get walls on their outer sides too.
func (lv *Level) isFloor(row, col int) bool {
	return row >= 0 && row < lv.depth && col >= 0 && col < lv.width && lv.rows[row][col] == '#'
}

// westMM and northMM are the grid's west and north edges, in mm. The grid is
// centred on the origin: 3 cells of 5 m span x = -7.5 m to +7.5 m.
func (lv *Level) westMM() int64  { return -int64(lv.width) * lv.cellMM / 2 }
func (lv *Level) northMM() int64 { return int64(lv.depth) * lv.cellMM / 2 }

// cellBoundsMM returns the floor of cell (row, col), in mm. Rows count from
// the north edge down, so a higher row number means a smaller y.
func (lv *Level) cellBoundsMM(row, col int) (minX, maxX, minY, maxY int64) {
	minX = lv.westMM() + int64(col)*lv.cellMM
	maxY = lv.northMM() - int64(row)*lv.cellMM
	return minX, minX + lv.cellMM, maxY - lv.cellMM, maxY
}

// centreOfCell returns the middle of cell (row, col), on the floor.
func (lv *Level) centreOfCell(row, col int) physics.Vec3 {
	minX, _, minY, _ := lv.cellBoundsMM(row, col)
	return physics.Vec3{X: physics.FromMM(minX + lv.cellMM/2), Y: physics.FromMM(minY + lv.cellMM/2)}
}

// wallsOfCell puts a wall wallThicknessMM thick, just outside the floor,
// along every side of cell (row, col) whose neighbour on that side is empty.
//
// Two floor cells in a row give two walls end to end along their shared
// edge; a body slides across the joint without catching, because touching is
// not overlapping. At an outside corner of the floor the two walls leave a
// 5 x 5 cm notch at the tip, and at an inside corner they overlap. Neither
// matters for collisions: to reach a corner, a body has to touch one of its
// two walls first. (The browser fills the notches, for looks.)
func (lv *Level) wallsOfCell(row, col int) []physics.Box {
	minX, maxX, minY, maxY := lv.cellBoundsMM(row, col)
	var walls []physics.Box
	if !lv.isFloor(row-1, col) { // north side
		walls = append(walls, wallBox(minX, maxX, maxY, maxY+wallThicknessMM))
	}
	if !lv.isFloor(row+1, col) { // south side
		walls = append(walls, wallBox(minX, maxX, minY-wallThicknessMM, minY))
	}
	if !lv.isFloor(row, col-1) { // west side
		walls = append(walls, wallBox(minX-wallThicknessMM, minX, minY, maxY))
	}
	if !lv.isFloor(row, col+1) { // east side
		walls = append(walls, wallBox(maxX, maxX+wallThicknessMM, minY, maxY))
	}
	return walls
}

// SolidsNear appends to into the walls that could touch area, and returns
// the result: the Level's side of the physics.StaticWorld contract. It may
// include walls that don't touch area; it never leaves out one that does.
//
// Every wall belongs to the floor cell whose side it runs along, and lies at
// most wallThicknessMM outside that cell. So only the cells under area, grown
// by that much on every side, can own a wall that touches it. For a body's
// path that is a handful of cells, whether the map is 15 m or 1 km across.
// (Height doesn't matter here: physics checks it.)
//
// This kind of shortcut is called a "broadphase": a cheap first pass that
// throws away what can't possibly collide, before the exact test. Here the
// grid itself does the job; physics M3 (plan step 4) brings a general one for
// bodies against bodies (PHYSICS.md: hashed grid).
func (lv *Level) SolidsNear(area physics.Box, into []physics.Box) []physics.Box {
	col0, col1, row0, row1 := lv.cellRange(area, physics.FromMM(wallThicknessMM))
	for row := row0; row <= row1; row++ {
		for col := col0; col <= col1; col++ {
			into = append(into, lv.walls[row*lv.width+col]...)
		}
	}
	return into
}

// cellRange returns the cells under area grown by margin on every side:
// columns col0 to col1 and rows row0 to row1, both ends included. Anything
// beyond an edge of the grid counts as the cell on that edge. The pieces'
// boxes are indexed by these cells too (pieces.go).
func (lv *Level) cellRange(area physics.Box, margin physics.Fixed) (col0, col1, row0, row1 int) {
	west, north := physics.FromMM(lv.westMM()), physics.FromMM(lv.northMM())
	// Columns count from the west edge eastwards (+X); rows from the north
	// edge southwards (-Y), so the north side of the area gives the first row.
	col0 = lv.cellIndex(area.Min.X-margin-west, lv.width)
	col1 = lv.cellIndex(area.Max.X+margin-west, lv.width)
	row0 = lv.cellIndex(north-(area.Max.Y+margin), lv.depth)
	row1 = lv.cellIndex(north-(area.Min.Y-margin), lv.depth)
	return col0, col1, row0, row1
}

// GroundAt returns the height of the floor under the point (x, y): 0 over a
// floor cell, and none over an empty cell or outside the grid. With
// SolidsNear, it is the Level's side of physics.StaticWorld. A point on the
// line between two cells belongs to the one east or south of it.
//
// A flat floor at z = 0, with no seams between cells for bodies to trip on
// (Claude's option A, chosen by Sergio on 2026-12-04). Ground with heights,
// slopes and steps is physics M2 and M8.
func (lv *Level) GroundAt(x, y physics.Fixed) (physics.Fixed, bool) {
	dx := x - physics.FromMM(lv.westMM())  // from the west edge, eastwards
	dy := physics.FromMM(lv.northMM()) - y // from the north edge, southwards
	if dx < 0 || dy < 0 {
		return 0, false
	}
	cell := int64(physics.One) * lv.cellMM // raw units per cell, times 1000
	col, row := int(int64(dx)*1000/cell), int(int64(dy)*1000/cell)
	if col >= lv.width || row >= lv.depth {
		return 0, false
	}
	return 0, lv.isFloor(row, col)
}

// cellIndex returns which cell a distance d, measured from the grid's edge,
// falls in, clamped to 0..count-1: anything before the grid counts as the
// first cell, anything past it as the last.
func (lv *Level) cellIndex(d physics.Fixed, count int) int {
	if d <= 0 {
		return 0
	}
	// From raw units to cells: d/One is metres, x1000 is mm, /cellMM is cells.
	// Multiplying before dividing keeps it exact; d is positive here, so
	// rounding toward zero is rounding down.
	return min(int(int64(d)*1000/(int64(physics.One)*lv.cellMM)), count-1)
}

// wallBox builds a wall standing on the floor, from millimetres: west, east,
// south, north. Every wall is wallHeightMM high.
func wallBox(minX, maxX, minY, maxY int64) physics.Box {
	return physics.BoxMM(minX, maxX, minY, maxY, 0, wallHeightMM)
}
