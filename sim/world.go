package sim

// The level: the Z of Tetris, drawn as a grid of square floor cells seen from
// above, with the camera at the bottom of the drawing:
//
//	"##."      # = floor, anything else = empty
//	".##"
//
// With 3 m cells and the grid centred on the origin:
//
//	x =     -4.5       -1.5        1.5        4.5
//	z = -3    +----------+----------+
//	          | cell 0,0 | cell 0,1 |
//	z =  0    +----------+          +----------+
//	                     | cell 1,1 | cell 1,2 |
//	z = +3               +----------+----------+
//
// The walls are not typed in: buildWalls puts one along every side of a floor
// cell that faces an empty cell or the outside. Draw another shape in
// levelRows (an L, a T, a whole maze) and the walls follow.
//
// The browser only *draws* tetromino-z.glb, which a Blender script builds from
// the same grid (Assets/source/levels/tetromino-z in the OneDrive folder).
// These numbers are what actually stops the chairs, so change the grid, the
// cell size or the wall thickness in both places together.
//
// Axes as in Three.js and glTF: X to the right, Z towards the camera, Y up
// (unused: everything stays on the floor). Row 0 is the far side (-Z).

// levelRows is the grid, one string per row. Strings are fine here: the grid
// is read once, when the program starts, to build the walls and spawn points;
// it is never part of the simulation state.
var levelRows = []string{
	"##.",
	".##",
}

const (
	cellMM = 3000 // side of one floor cell, in mm
	wallMM = 50   // wall thickness, in mm
)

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

// isFloor reports whether cell (row, col) is floor. Outside the grid is empty,
// so the cells on the border get walls on their outer sides too.
func isFloor(row, col int) bool {
	return row >= 0 && row < len(levelRows) &&
		col >= 0 && col < len(levelRows[row]) &&
		levelRows[row][col] == '#'
}

// cellBoundsMM returns the floor of cell (row, col) in mm. The grid is centred
// on the origin: with 3 columns of 3 m, x goes from -4.5 m to +4.5 m.
func cellBoundsMM(row, col int) (minX, maxX, minZ, maxZ int64) {
	x0 := -int64(len(levelRows[0])) * cellMM / 2 // left edge of the grid
	z0 := -int64(len(levelRows)) * cellMM / 2    // far edge of the grid
	minX = x0 + int64(col)*cellMM
	minZ = z0 + int64(row)*cellMM
	return minX, minX + cellMM, minZ, minZ + cellMM
}

// buildWalls puts a wall wallMM thick, just outside the floor, along every
// side of a floor cell whose neighbour on that side is empty.
//
// The Z gets 10 walls this way. Two cells in a row along the same edge give
// two walls end to end; the chair slides across the joint without catching,
// because touching is not overlapping. At an outside corner the two walls
// leave a 5 x 5 cm notch at the tip, and at an inside corner they overlap.
// Neither matters for collisions: to reach a corner, a chair has to touch one
// of its two walls first. (The Blender model fills the notches and trims the
// overlaps, for looks: overlapping walls render a dark seam.)
func buildWalls() []Rect {
	var walls []Rect
	for row := range len(levelRows) {
		for col := range len(levelRows[row]) {
			if !isFloor(row, col) {
				continue
			}
			minX, maxX, minZ, maxZ := cellBoundsMM(row, col)
			if !isFloor(row-1, col) { // far side (-Z)
				walls = append(walls, rectMM(minX, maxX, minZ-wallMM, minZ))
			}
			if !isFloor(row+1, col) { // near side (+Z)
				walls = append(walls, rectMM(minX, maxX, maxZ, maxZ+wallMM))
			}
			if !isFloor(row, col-1) { // left side (-X)
				walls = append(walls, rectMM(minX-wallMM, minX, minZ, maxZ))
			}
			if !isFloor(row, col+1) { // right side (+X)
				walls = append(walls, rectMM(maxX, maxX+wallMM, minZ, maxZ))
			}
		}
	}
	return walls
}

// walls are the solid rectangles of the level, built once when the program
// starts and never changed after.
var walls = buildWalls()

// point is a position on the floor.
type point struct{ X, Z Fixed }

// spawnPoints are where new chairs appear: the centre of each floor cell, in
// reading order (row by row, left to right). Players who join one after
// another start in different cells, not stacked on the same spot.
var spawnPoints = cellCentres()

func cellCentres() []point {
	var centres []point
	for row := range len(levelRows) {
		for col := range len(levelRows[row]) {
			if isFloor(row, col) {
				minX, _, minZ, _ := cellBoundsMM(row, col)
				centres = append(centres, point{X: FromMM(minX + cellMM/2), Z: FromMM(minZ + cellMM/2)})
			}
		}
	}
	return centres
}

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
