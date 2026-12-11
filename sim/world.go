package sim

import (
	"errors"
	"fmt"
	"slices"
	"strings"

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
// world physics moves bodies against: it hands its solids over through
// SolidsNear, and its floor through GroundAt. The map's pieces are the other
// part (pieces.go, since 2026-12-06): the Content's static world asks the
// Level first, then adds their boxes.
//
// These walls are the map's edges, and they have no end (Sergio, 2026-12-11,
// known bug 2 in exodustWeb's KNOWN_BUGS.md): nothing leaves the map over
// them, whether it jumps, stands on a piece or on someone's head, or is
// pushed. They go from below the world edge's floor to above its ceiling
// (rules.go), so they also close every way under the floor: an empty cell
// was the only one, and no body can reach one now. Until then they were
// 0.5 m high, and a 1 m jump cleared them. The browser still draws them
// 0.5 m high, a kerb that shows where the map ends.
//
// Since map documents version 3 (the layered grid of ../MAPS.md: Claude's
// recommendation, chosen by Sergio on 2026-12-11) a level has three more
// things, all optional:
//
//   - Levels. Each floor cell stands at its own level, a whole number of
//     quarter metres (LevelStepMM), one character per cell in rows like the
//     grid's: '0' to '9', then 'a' to 'z' (10 to 35), then 'A' to 'Z' (36 to
//     61, 15.25 m). A raised cell is a solid block from the ground plane up to
//     its level: a body stands on top of it, and its sides are cliffs that
//     stop a body on a lower cell, all with today's exact sweep of boxes.
//   - Wall runs. Straight walls along the grid's lines, from corner to corner,
//     5 cm thick and centred on the line, each with a height above the higher
//     floor beside it (a fence you can jump, a wall you can't), or endless
//     like the map's edges.
//   - Areas, which are not geometry: spec.go keeps them.
//
// Diagonal half cells and ramps are part of version 3 too ('1', '3', '7',
// '9' and '2', '4', '6', '8' in the grid), but this server refuses them until
// physics can play them: a wall at 45° needs a new sweep, and a ramp needs
// slopes (../MAPS.md, the order to build it).

const (
	// MaxSideMM is the longest a map side may be: 1 km.
	MaxSideMM = 1_000_000
	// MinCellMM is the smallest cell side: 1 m. The map editor uses 5 m.
	MinCellMM = 1_000
	// Every wall is 5 cm thick, as the browser draws it (WALL_M in
	// wwwroot/game/level.js), and endless up and down: from 1 m below the
	// world edge's floor to 1 m above its ceiling. A body beyond either is
	// already gone (rules.go), so no body ever finds an end to a wall.
	wallThicknessMM = 50
	wallBottomMM    = -edgeFloorMM - edgeMarginMM // -11 m
	wallTopMM       = edgeCeilMM + edgeMarginMM   // 1 001 m

	// LevelStepMM is one level: a quarter metre. A 0.25 m step is one level;
	// the built-in 1 m jump always clears three.
	LevelStepMM = 250
	// MaxLevel is the highest level, 'Z': 15.25 m.
	MaxLevel = len(LevelDigits) - 1

	// MaxWalls is the most wall runs a map has (exodustWeb's MapRules.MaxWalls).
	MaxWalls = 10_000
	// A wall run with a height rises 5 cm to 100 m above the higher floor
	// beside it (exodustWeb's MapRules has the same limits, in metres).
	minWallHeightMM = 50
	maxWallHeightMM = 100_000
	// A wall run is centred on its line: half its thickness each side.
	wallRunHalfMM = wallThicknessMM / 2
)

// LevelDigits are the characters of a map's levels, in order: '0' is level 0,
// 'a' level 10, 'A' level 36, 'Z' level 61. exodustWeb's MapRules.LevelDigits
// is the same string.
const LevelDigits = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

// Level is the map being played. It never changes while it is played, so it
// lives outside State: Tick only reads it, and every tick shares the same one.
type Level struct {
	rows      []string   // the grid as received; never modified
	levelRows []string   // the levels as received; nil: every cell at level 0
	levels    []uint8    // levels[row*width+col]: that cell's level, 0 to MaxLevel
	wallRuns  []WallSpec // the wall runs as received
	width     int        // cells per row (west to east)
	depth     int        // number of rows (north to south)
	cellMM    int64      // side of one cell, in mm

	// solids[row*width+col] are the boxes that cell owns: the walls along the
	// sides of a floor cell (none for an empty one), the block of a raised
	// cell, and the pieces of wall runs along its sides. Kept per cell so that
	// finding the solids near a body means looking at a few cells, not at
	// every wall of the map: see SolidsNear. Solid walls always block: the
	// per-map switch that let bodies through them went away with map documents
	// version 2 (plan step 6).
	solids [][]physics.Box

	// centres are the middle of every floor cell, on its floor (at its
	// level), in reading order: where players appear on a map without spawn
	// points.
	centres []physics.Vec3
}

// The Level is the static world of physics.Step.
var _ physics.StaticWorld = (*Level)(nil)

// LevelConfig is everything a level is built from.
type LevelConfig struct {
	Rows   []string // the grid: '#' floor, '.' empty; row 0 north, column 0 west
	CellMM int64    // side of one cell, in mm

	// Since map documents version 3, both optional:
	Levels []string   // each cell's level, one LevelDigits character per cell, rows like Rows; none: all at 0
	Walls  []WallSpec // the wall runs
}

// WallSpec is a wall run: a straight wall along one of the grid's lines.
type WallSpec struct {
	X1MM, Y1MM, X2MM, Y2MM int64 // its ends: corners of the grid, in a line along X or along Y
	HeightMM               int64 // how far it rises above the higher floor beside it
	Endless                bool  // it has no end, up or down, like the map's edges; HeightMM is not used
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
			case '1', '3', '7', '9', '2', '4', '6', '8':
				return nil, fmt.Errorf("cell (%d, %d) is %q: half cells and ramps are not played yet", r, c, row[c])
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
		levels:  make([]uint8, width*depth),
		width:   width,
		depth:   depth,
		cellMM:  cellMM,
		solids:  make([][]physics.Box, width*depth),
		centres: make([]physics.Vec3, 0, floors),
	}
	if err := lv.readLevels(cfg.Levels); err != nil {
		return nil, err
	}
	for row := range depth {
		for col := range width {
			if lv.isFloor(row, col) {
				lv.solids[row*width+col] = lv.solidsOfCell(row, col)
				lv.centres = append(lv.centres, lv.centreOfCell(row, col))
			}
		}
	}
	if err := lv.addWallRuns(cfg.Walls); err != nil {
		return nil, err
	}
	return lv, nil
}

// readLevels checks the levels' rows and keeps each cell's level. No rows:
// every cell at level 0. A level on an empty cell means nothing (the editor
// writes '0' there).
func (lv *Level) readLevels(rows []string) error {
	if len(rows) == 0 {
		return nil
	}
	if len(rows) != lv.depth {
		return fmt.Errorf("the levels have %d rows, want %d", len(rows), lv.depth)
	}
	for r, row := range rows {
		if len(row) != lv.width {
			return fmt.Errorf("levels row %d has %d cells, want %d", r, len(row), lv.width)
		}
		for c := range len(row) {
			level := strings.IndexByte(LevelDigits, row[c])
			if level < 0 {
				return fmt.Errorf("the level of cell (%d, %d) is %q: a level is one of %s", r, c, row[c], LevelDigits)
			}
			lv.levels[r*lv.width+c] = uint8(level)
		}
	}
	lv.levelRows = slices.Clone(rows)
	return nil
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

// LevelRows returns the levels' rows as received, for sending them to the
// browsers; nil when every cell is at level 0. A copy, like Rows.
func (lv *Level) LevelRows() []string { return slices.Clone(lv.levelRows) }

// WallRuns returns the wall runs as received, for sending them to the
// browsers. A copy, like Rows.
func (lv *Level) WallRuns() []WallSpec { return slices.Clone(lv.wallRuns) }

// CellMM returns the side of one cell, in mm.
func (lv *Level) CellMM() int64 { return lv.cellMM }

// isFloor reports whether cell (row, col) is floor. Outside the grid is empty,
// so the cells on the border get walls on their outer sides too.
func (lv *Level) isFloor(row, col int) bool {
	return row >= 0 && row < lv.depth && col >= 0 && col < lv.width && lv.rows[row][col] == '#'
}

// floorMM returns how high the floor of cell (row, col) is, in mm: its level
// times LevelStepMM; 0 for an empty cell or one outside the grid.
func (lv *Level) floorMM(row, col int) int64 {
	if !lv.isFloor(row, col) {
		return 0
	}
	return int64(lv.levels[row*lv.width+col]) * LevelStepMM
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

// centreOfCell returns the middle of cell (row, col), on its floor.
func (lv *Level) centreOfCell(row, col int) physics.Vec3 {
	minX, _, minY, _ := lv.cellBoundsMM(row, col)
	return physics.Vec3{
		X: physics.FromMM(minX + lv.cellMM/2),
		Y: physics.FromMM(minY + lv.cellMM/2),
		Z: physics.FromMM(lv.floorMM(row, col)),
	}
}

// solidsOfCell returns the boxes floor cell (row, col) owns to begin with:
// its walls, and its block if it is raised.
//
// A wall stands just outside the floor, wallThicknessMM thick, along every
// side whose neighbour is empty. Two floor cells in a row give two walls end
// to end along their shared edge; a body slides across the joint without
// catching, because touching is not overlapping. At an outside corner of the
// floor the two walls leave a 5 x 5 cm notch at the tip, and at an inside
// corner they overlap. Neither matters for collisions: to reach a corner, a
// body has to touch one of its two walls first. (The browser fills the
// notches, for looks.)
//
// A raised cell (level above 0) is a solid block over its whole square, from
// the ground plane up to its floor: bodies stand on top of it, and its sides
// stop bodies on lower cells. Two neighbours at the same level make one flat
// floor: a body crosses from one block to the next without catching, for the
// same reason as at the walls' joints.
func (lv *Level) solidsOfCell(row, col int) []physics.Box {
	minX, maxX, minY, maxY := lv.cellBoundsMM(row, col)
	var solids []physics.Box
	if !lv.isFloor(row-1, col) { // north side
		solids = append(solids, wallBox(minX, maxX, maxY, maxY+wallThicknessMM))
	}
	if !lv.isFloor(row+1, col) { // south side
		solids = append(solids, wallBox(minX, maxX, minY-wallThicknessMM, minY))
	}
	if !lv.isFloor(row, col-1) { // west side
		solids = append(solids, wallBox(minX-wallThicknessMM, minX, minY, maxY))
	}
	if !lv.isFloor(row, col+1) { // east side
		solids = append(solids, wallBox(maxX, maxX+wallThicknessMM, minY, maxY))
	}
	if top := lv.floorMM(row, col); top > 0 {
		solids = append(solids, physics.BoxMM(minX, maxX, minY, maxY, 0, top))
	}
	return solids
}

// addWallRuns checks the wall runs and adds their boxes: one per cell side the
// run passes, so each piece can rise above the higher floor beside it. Each
// piece belongs to a cell beside its line, the one south of a line along X
// and the one east of a line along Y (north and west on the grid's south and
// east edges), and lies at most half a wall's thickness outside it, so
// SolidsNear finds it as it finds the walls. The run's two ends reach half a
// thickness past its corners, so two runs that meet at a corner leave no
// notch between them.
func (lv *Level) addWallRuns(walls []WallSpec) error {
	if len(walls) > MaxWalls {
		return fmt.Errorf("%d wall runs; at most %d", len(walls), MaxWalls)
	}
	for k, w := range walls {
		i1, j1, ok1 := lv.cornerOf(w.X1MM, w.Y1MM)
		i2, j2, ok2 := lv.cornerOf(w.X2MM, w.Y2MM)
		switch {
		case !ok1 || !ok2:
			return fmt.Errorf("wall run %d: its ends must be corners of the grid's cells, inside the map", k+1)
		case (i1 == i2) == (j1 == j2):
			return fmt.Errorf("wall run %d: it must run along X or along Y, and be at least one cell long", k+1)
		case !w.Endless && (w.HeightMM < minWallHeightMM || w.HeightMM > maxWallHeightMM):
			return fmt.Errorf("wall run %d: its height is %d to %d mm, not %d", k+1, minWallHeightMM, maxWallHeightMM, w.HeightMM)
		}
		west, north, cell, half := lv.westMM(), lv.northMM(), lv.cellMM, int64(wallRunHalfMM)
		if i1 == i2 { // along X, on the line between rows i-1 and i
			y := north - int64(i1)*cell
			row := min(i1, lv.depth-1)
			j0, jn := min(j1, j2), max(j1, j2)
			for j := j0; j < jn; j++ {
				lo, hi := west+int64(j)*cell, west+int64(j+1)*cell
				if j == j0 {
					lo -= half
				}
				if j == jn-1 {
					hi += half
				}
				base := max(lv.floorMM(i1-1, j), lv.floorMM(i1, j))
				lv.solids[row*lv.width+j] = append(lv.solids[row*lv.width+j], wallRunBox(lo, hi, y-half, y+half, base, w))
			}
		} else { // along Y, on the line between columns j-1 and j
			x := west + int64(j1)*cell
			col := min(j1, lv.width-1)
			i0, in := min(i1, i2), max(i1, i2)
			for i := i0; i < in; i++ {
				lo, hi := north-int64(i+1)*cell, north-int64(i)*cell // south and north ends of this piece
				if i == in-1 {
					lo -= half
				}
				if i == i0 {
					hi += half
				}
				base := max(lv.floorMM(i, j1-1), lv.floorMM(i, j1))
				lv.solids[i*lv.width+col] = append(lv.solids[i*lv.width+col], wallRunBox(x-half, x+half, lo, hi, base, w))
			}
		}
	}
	lv.wallRuns = slices.Clone(walls)
	return nil
}

// cornerOf returns which corner of the grid the point (x, y), in mm, is: the
// corner row i (0 on the north edge, depth on the south) and column j (0 on
// the west edge, width on the east), and false if it isn't one, or is outside.
func (lv *Level) cornerOf(xMM, yMM int64) (i, j int, ok bool) {
	if !withinMap(xMM) || !withinMap(yMM) {
		return 0, 0, false
	}
	dx, dy := xMM-lv.westMM(), lv.northMM()-yMM
	if dx < 0 || dy < 0 || dx%lv.cellMM != 0 || dy%lv.cellMM != 0 {
		return 0, 0, false
	}
	i, j = int(dy/lv.cellMM), int(dx/lv.cellMM)
	return i, j, i <= lv.depth && j <= lv.width
}

// wallRunBox builds one piece of wall run w, from millimetres: west, east,
// south, north, standing on the ground plane and rising w.HeightMM above
// baseMM, the higher floor beside it; or endless, like the map's edges.
func wallRunBox(minX, maxX, minY, maxY, baseMM int64, w WallSpec) physics.Box {
	if w.Endless {
		return wallBox(minX, maxX, minY, maxY)
	}
	return physics.BoxMM(minX, maxX, minY, maxY, 0, baseMM+w.HeightMM)
}

// SolidsNear appends to into the solids that could touch area, and returns
// the result: the Level's side of the physics.StaticWorld contract. It may
// include solids that don't touch area; it never leaves out one that does.
//
// Every solid belongs to a cell, and lies at most wallThicknessMM outside
// that cell. So only the cells under area, grown by that much on every side,
// can own a solid that touches it. For a body's path that is a handful of
// cells, whether the map is 15 m or 1 km across. (Height doesn't matter here:
// physics checks it.)
//
// This kind of shortcut is called a "broadphase": a cheap first pass that
// throws away what can't possibly collide, before the exact test. Here the
// grid itself does the job; physics M3 (plan step 4) brings a general one for
// bodies against bodies (PHYSICS.md: hashed grid).
func (lv *Level) SolidsNear(area physics.Box, into []physics.Box) []physics.Box {
	col0, col1, row0, row1 := lv.cellRange(area, physics.FromMM(wallThicknessMM))
	for row := row0; row <= row1; row++ {
		for col := col0; col <= col1; col++ {
			into = append(into, lv.solids[row*lv.width+col]...)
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

// GroundAt returns the height of the floor under the point (x, y): its cell's
// level over a floor cell, and none over an empty cell or outside the grid.
// With SolidsNear, it is the Level's side of physics.StaticWorld. A point on
// the line between two cells belongs to the one east or south of it.
//
// The floor of the cells at level 0 is one flat plane at z = 0, with no seams
// between cells for bodies to trip on (Claude's option A, chosen by Sergio on
// 2026-12-04). A raised cell's block holds bodies up at its level, as any box
// does; this height is the same, for the code that places things on the
// floor (spec.go). Slopes and steps are physics M8.
func (lv *Level) GroundAt(x, y physics.Fixed) (physics.Fixed, bool) {
	dx := x - physics.FromMM(lv.westMM())  // from the west edge, eastwards
	dy := physics.FromMM(lv.northMM()) - y // from the north edge, southwards
	if dx < 0 || dy < 0 {
		return 0, false
	}
	cell := int64(physics.One) * lv.cellMM // raw units per cell, times 1000
	col, row := int(int64(dx)*1000/cell), int(int64(dy)*1000/cell)
	if col >= lv.width || row >= lv.depth || !lv.isFloor(row, col) {
		return 0, false
	}
	return physics.FromMM(lv.floorMM(row, col)), true
}

// floorUnderMM is GroundAt for design data, in millimetres: how high the
// floor under the point (x, y) is, and false over an empty cell or outside
// the grid. The same cell as GroundAt's: whole millimetres land on the grid's
// lines exactly. The caller checks first that x and y are within the map.
func (lv *Level) floorUnderMM(xMM, yMM int64) (int64, bool) {
	dx, dy := xMM-lv.westMM(), lv.northMM()-yMM
	if dx < 0 || dy < 0 {
		return 0, false
	}
	col, row := int(dx/lv.cellMM), int(dy/lv.cellMM)
	if col >= lv.width || row >= lv.depth || !lv.isFloor(row, col) {
		return 0, false
	}
	return lv.floorMM(row, col), true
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

// wallBox builds a wall from millimetres: west, east, south, north. Every
// wall is endless: it goes from wallBottomMM to wallTopMM.
func wallBox(minX, maxX, minY, maxY int64) physics.Box {
	return physics.BoxMM(minX, maxX, minY, maxY, wallBottomMM, wallTopMM)
}
