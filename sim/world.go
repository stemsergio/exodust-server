package sim

import (
	"errors"
	"fmt"
	"slices"
)

// The level: the static part of the world. It is made in exodustWeb's map
// editor and arrives here as a grid of square cells seen from above, one
// string per row:
//
//	"##."      # = floor, . = empty. Row 0 is the far side (-Z),
//	".##"      column 0 the left side (-X).
//
// With 5 m cells and the grid centred on the origin, that grid is the Z of
// Tetris:
//
//	x =    -7.5        -2.5        2.5        7.5
//	z = -5    +----------+----------+
//	          | cell 0,0 | cell 0,1 |
//	z =  0    +----------+          +----------+
//	                     | cell 1,1 | cell 1,2 |
//	z = +5               +----------+----------+
//
// Walls are not stored anywhere: NewLevel puts one along every side of a
// floor cell that faces an empty cell or the edge of the grid. The browser
// derives the same walls to draw them (wwwroot/game/level.js in exodustWeb),
// but only these ones stop chairs.
//
// Axes as in Three.js and glTF: X to the right, Z towards the camera, Y up
// (unused: everything stays on the floor).

const (
	// MaxSideMM is the longest a map side may be: 1 km.
	MaxSideMM = 1_000_000
	// MinCellMM is the smallest cell side: 1 m. The map editor uses 5 m.
	MinCellMM = 1_000
	// wallMM is the thickness of every wall: 5 cm.
	wallMM = 50
)

// Level is the map being played. It never changes while the server runs, so
// it lives outside State: Tick only reads it, and every tick shares the same one.
type Level struct {
	rows   []string // the grid as received; never modified
	width  int      // cells per row (along X)
	depth  int      // number of rows (along Z)
	cellMM int64    // side of one cell, in mm

	// walls[row*width+col] are the walls along the sides of that floor cell
	// (none for an empty one). Kept per cell so that finding the walls near a
	// chair means looking at a few cells, not at every wall of the map: see
	// wallsNear.
	walls [][]Rect

	spawns []point // the centre of every floor cell, in reading order
}

// point is a position on the floor.
type point struct{ X, Z Fixed }

// NewLevel builds a level from rows of '#' (floor) and '.' (empty) and the
// side of one cell in mm. A malformed or oversized grid gives an error, never
// a half-built level: the map comes from outside this program, so it is
// checked like any other input.
func NewLevel(rows []string, cellMM int64) (*Level, error) {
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
		rows:   slices.Clone(rows), // our own copy: the caller can't change the level afterwards
		width:  width,
		depth:  depth,
		cellMM: cellMM,
		walls:  make([][]Rect, width*depth),
		spawns: make([]point, 0, floors),
	}
	for row := range depth {
		for col := range width {
			if lv.isFloor(row, col) {
				lv.walls[row*width+col] = lv.wallsOfCell(row, col)
				lv.spawns = append(lv.spawns, lv.centreOfCell(row, col))
			}
		}
	}
	return lv, nil
}

// DefaultLevel is the Tetris Z with 5 m cells: what the server plays when
// exodustWeb has no active map or can't be reached.
func DefaultLevel() *Level {
	lv, err := NewLevel([]string{"##.", ".##"}, 5000)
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

// leftMM and farMM are the grid's left (-X) and far (-Z) edges, in mm. The
// grid is centred on the origin: 3 cells of 5 m span x = -7.5 m to +7.5 m.
func (lv *Level) leftMM() int64 { return -int64(lv.width) * lv.cellMM / 2 }
func (lv *Level) farMM() int64  { return -int64(lv.depth) * lv.cellMM / 2 }

// cellBoundsMM returns the floor of cell (row, col), in mm.
func (lv *Level) cellBoundsMM(row, col int) (minX, maxX, minZ, maxZ int64) {
	minX = lv.leftMM() + int64(col)*lv.cellMM
	minZ = lv.farMM() + int64(row)*lv.cellMM
	return minX, minX + lv.cellMM, minZ, minZ + lv.cellMM
}

// centreOfCell returns the middle of cell (row, col).
func (lv *Level) centreOfCell(row, col int) point {
	minX, _, minZ, _ := lv.cellBoundsMM(row, col)
	return point{X: FromMM(minX + lv.cellMM/2), Z: FromMM(minZ + lv.cellMM/2)}
}

// wallsOfCell puts a wall wallMM thick, just outside the floor, along every
// side of cell (row, col) whose neighbour on that side is empty.
//
// Two floor cells in a row give two walls end to end along their shared
// edge; a chair slides across the joint without catching, because touching is
// not overlapping. At an outside corner of the floor the two walls leave a
// 5 x 5 cm notch at the tip, and at an inside corner they overlap. Neither
// matters for collisions: to reach a corner, a chair has to touch one of its
// two walls first. (The browser fills the notches, for looks.)
func (lv *Level) wallsOfCell(row, col int) []Rect {
	minX, maxX, minZ, maxZ := lv.cellBoundsMM(row, col)
	var walls []Rect
	if !lv.isFloor(row-1, col) { // far side (-Z)
		walls = append(walls, rectMM(minX, maxX, minZ-wallMM, minZ))
	}
	if !lv.isFloor(row+1, col) { // near side (+Z)
		walls = append(walls, rectMM(minX, maxX, maxZ, maxZ+wallMM))
	}
	if !lv.isFloor(row, col-1) { // left side (-X)
		walls = append(walls, rectMM(minX-wallMM, minX, minZ, maxZ))
	}
	if !lv.isFloor(row, col+1) { // right side (+X)
		walls = append(walls, rectMM(maxX, maxX+wallMM, minZ, maxZ))
	}
	return walls
}

// wallsNear appends to buf the walls that could touch the rectangle r, and
// returns the result. It may include walls that don't touch r; it never
// leaves out one that does.
//
// Every wall belongs to the floor cell whose side it runs along, and lies at
// most wallMM outside that cell. So only the cells under r, grown by wallMM on
// every side, can own a wall that touches r. For a chair's path that is a
// handful of cells, whether the map is 15 m or 1 km across.
//
// This kind of shortcut is called a "broadphase": a cheap first pass that
// throws away what can't possibly collide, before the exact test
// (moveAndCollide). Here the grid itself does the job; the physics engine will
// need a general one (PHYSICS.md: hashed grid).
func (lv *Level) wallsNear(r Rect, buf []Rect) []Rect {
	margin := FromMM(wallMM)
	left, far := FromMM(lv.leftMM()), FromMM(lv.farMM())
	col0 := lv.cellIndex(r.MinX-margin-left, lv.width)
	col1 := lv.cellIndex(r.MaxX+margin-left, lv.width)
	row0 := lv.cellIndex(r.MinZ-margin-far, lv.depth)
	row1 := lv.cellIndex(r.MaxZ+margin-far, lv.depth)
	for row := row0; row <= row1; row++ {
		for col := col0; col <= col1; col++ {
			buf = append(buf, lv.walls[row*lv.width+col]...)
		}
	}
	return buf
}

// cellIndex returns which cell a distance d, measured from the grid's edge,
// falls in, clamped to 0..count-1: anything before the grid counts as the
// first cell, anything past it as the last.
func (lv *Level) cellIndex(d Fixed, count int) int {
	if d <= 0 {
		return 0
	}
	// From raw units to cells: d/One is metres, x1000 is mm, /cellMM is cells.
	// Multiplying before dividing keeps it exact; d is positive here, so
	// rounding toward zero is rounding down.
	return min(int(int64(d)*1000/(int64(One)*lv.cellMM)), count-1)
}

// ----------------------------------------------------------------- rectangles

// Rect is a rectangle on the floor seen from above, with its sides along X
// and Z: an "axis-aligned bounding box" (AABB), the simplest collision shape.
type Rect struct {
	MinX, MaxX, MinZ, MaxZ Fixed
}

// At returns r moved so that its origin stands at (x, z). r is a body's
// rectangle measured from the body's own origin; the result is the rectangle
// it covers in the world.
func (r Rect) At(x, z Fixed) Rect {
	return Rect{MinX: x + r.MinX, MaxX: x + r.MaxX, MinZ: z + r.MinZ, MaxZ: z + r.MaxZ}
}

// rectMM builds a Rect from millimetres.
func rectMM(minX, maxX, minZ, maxZ int64) Rect {
	return Rect{MinX: FromMM(minX), MaxX: FromMM(maxX), MinZ: FromMM(minZ), MaxZ: FromMM(maxZ)}
}

// ----------------------------------------------------------------- the chair

// chairFootprint is the rectangle the chair's legs, seat and backrest cover,
// measured from its origin (the middle of the chair, on the floor). Taken from
// garden-chair.glb and rounded out to whole millimetres. The backrest leans
// back, so the chair reaches further behind it (-Z) than in front.
var chairFootprint = Rect{MinX: FromMM(-288), MaxX: FromMM(288), MinZ: FromMM(-363), MaxZ: FromMM(240)}

// Chair speed: 2 m/s, stored per tick because sim counts ticks, not seconds.
var (
	chairStep         = PerTick(FromMM(2000))    // straight: 4 369 raw (0.0667 m) per tick
	chairDiagonalStep = Mul(chairStep, invSqrt2) // diagonal: 3 089 raw on each axis
)

// invSqrt2 is 1/√2 = 0.7071… in Fixed (46 340.95, rounded toward zero).
// A diagonal step moves this share of a straight step on each axis, so its
// total length stays the same (Pythagoras: 0.7071² + 0.7071² = 1).
const invSqrt2 Fixed = 46340
