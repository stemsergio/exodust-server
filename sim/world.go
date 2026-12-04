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
// but only these ones stop chairs.

const (
	// MaxSideMM is the longest a map side may be: 1 km.
	MaxSideMM = 1_000_000
	// MinCellMM is the smallest cell side: 1 m. The map editor uses 5 m.
	MinCellMM = 1_000
	// wallMM is the thickness of every wall: 5 cm.
	wallMM = 50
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
	// chair means looking at a few cells, not at every wall of the map: see
	// wallsNear.
	walls [][]Rect

	// noCollisions: chairs pass through the walls above, and only edges (four
	// walls around the whole grid) stop them, so they can't leave the map.
	noCollisions bool
	edges        []Rect

	spawns []point // the centre of every floor cell, in reading order
}

// point is a position on the floor.
type point struct{ X, Y Fixed }

// LevelConfig is everything a level is built from.
type LevelConfig struct {
	Rows   []string // the grid: '#' floor, '.' empty; row 0 north, column 0 west
	CellMM int64    // side of one cell, in mm

	// NoCollisions lets chairs pass through walls (never past the edge of the
	// map). Its zero value, false, keeps collisions on: forgetting to set it
	// can't switch the walls off by accident.
	NoCollisions bool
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
		rows:         slices.Clone(rows), // our own copy: the caller can't change the level afterwards
		width:        width,
		depth:        depth,
		cellMM:       cellMM,
		walls:        make([][]Rect, width*depth),
		noCollisions: cfg.NoCollisions,
		spawns:       make([]point, 0, floors),
	}
	for row := range depth {
		for col := range width {
			if lv.isFloor(row, col) {
				lv.walls[row*width+col] = lv.wallsOfCell(row, col)
				lv.spawns = append(lv.spawns, lv.centreOfCell(row, col))
			}
		}
	}

	// The edges: a wall just outside each side of the grid's rectangle, the
	// north and south ones long enough to close the corners.
	west, north := lv.westMM(), lv.northMM()
	east := west + int64(width)*cellMM
	south := north - int64(depth)*cellMM
	lv.edges = []Rect{
		rectMM(west-wallMM, east+wallMM, north, north+wallMM), // north
		rectMM(west-wallMM, east+wallMM, south-wallMM, south), // south
		rectMM(west-wallMM, west, south, north),               // west
		rectMM(east, east+wallMM, south, north),               // east
	}
	return lv, nil
}

// DefaultLevel is the Tetris Z with 5 m cells, collisions on: what the server
// plays when exodustWeb has no map for it or can't be reached.
func DefaultLevel() *Level {
	lv, err := NewLevel(LevelConfig{Rows: []string{"##.", ".##"}, CellMM: 5000})
	if err != nil {
		panic(err) // the grid above is wrong: a bug in this file, not bad input
	}
	return lv
}

// Collisions reports whether walls stop chairs on this level.
func (lv *Level) Collisions() bool { return !lv.noCollisions }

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

// centreOfCell returns the middle of cell (row, col).
func (lv *Level) centreOfCell(row, col int) point {
	minX, _, minY, _ := lv.cellBoundsMM(row, col)
	return point{X: FromMM(minX + lv.cellMM/2), Y: FromMM(minY + lv.cellMM/2)}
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
	minX, maxX, minY, maxY := lv.cellBoundsMM(row, col)
	var walls []Rect
	if !lv.isFloor(row-1, col) { // north side
		walls = append(walls, rectMM(minX, maxX, maxY, maxY+wallMM))
	}
	if !lv.isFloor(row+1, col) { // south side
		walls = append(walls, rectMM(minX, maxX, minY-wallMM, minY))
	}
	if !lv.isFloor(row, col-1) { // west side
		walls = append(walls, rectMM(minX-wallMM, minX, minY, maxY))
	}
	if !lv.isFloor(row, col+1) { // east side
		walls = append(walls, rectMM(maxX, maxX+wallMM, minY, maxY))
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
	if lv.noCollisions {
		return append(buf, lv.edges...) // only the edge of the map stops chairs
	}
	margin := FromMM(wallMM)
	west, north := FromMM(lv.westMM()), FromMM(lv.northMM())
	// Columns count from the west edge eastwards (+X); rows from the north
	// edge southwards (-Y), so the north side of r gives the first row.
	col0 := lv.cellIndex(r.MinX-margin-west, lv.width)
	col1 := lv.cellIndex(r.MaxX+margin-west, lv.width)
	row0 := lv.cellIndex(north-(r.MaxY+margin), lv.depth)
	row1 := lv.cellIndex(north-(r.MinY-margin), lv.depth)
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
// (east) and Y (north): an "axis-aligned bounding box" (AABB), the simplest
// collision shape.
type Rect struct {
	MinX, MaxX, MinY, MaxY Fixed
}

// At returns r moved so that its origin stands at (x, y). r is a body's
// rectangle measured from the body's own origin; the result is the rectangle
// it covers in the world.
func (r Rect) At(x, y Fixed) Rect {
	return Rect{MinX: x + r.MinX, MaxX: x + r.MaxX, MinY: y + r.MinY, MaxY: y + r.MaxY}
}

// rectMM builds a Rect from millimetres.
func rectMM(minX, maxX, minY, maxY int64) Rect {
	return Rect{MinX: FromMM(minX), MaxX: FromMM(maxX), MinY: FromMM(minY), MaxY: FromMM(maxY)}
}

// ----------------------------------------------------------------- the chair

// chairFootprint is the rectangle the chair's legs, seat and backrest cover,
// measured from its origin (the middle of the chair, on the floor). Taken from
// garden-chair.glb and rounded out to whole millimetres. The chair faces south
// (towards the camera) and its backrest leans back, so it reaches further
// north (+Y, 363 mm) than south (-Y, 240 mm).
var chairFootprint = Rect{MinX: FromMM(-288), MaxX: FromMM(288), MinY: FromMM(-240), MaxY: FromMM(363)}

// Chair speed: 2 m/s, stored per tick because sim counts ticks, not seconds.
var (
	chairStep         = PerTick(FromMM(2000))    // straight: 4 369 raw (0.0667 m) per tick
	chairDiagonalStep = Mul(chairStep, invSqrt2) // diagonal: 3 089 raw on each axis
)

// invSqrt2 is 1/√2 = 0.7071… in Fixed (46 340.95, rounded toward zero).
// A diagonal step moves this share of a straight step on each axis, so its
// total length stays the same (Pythagoras: 0.7071² + 0.7071² = 1).
const invSqrt2 Fixed = 46340
