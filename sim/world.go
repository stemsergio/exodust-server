package sim

// The level: the box made in Blender (Assets/source/levels/box-5x5 in the
// OneDrive folder), and the chair that moves inside it.
//
// The browser only *draws* box-5x5.glb and garden-chair.glb. These numbers
// are what actually stops the chairs, so if a model changes in Blender, change
// its numbers here too.
//
// Axes as in Three.js and glTF: X to the right, Z towards the camera, Y up
// (unused: everything stays on the floor). The origin is the centre of the
// inside floor.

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

// The walls: 5 m apart inside, 5 cm thick. North and south run the full
// outer width, so they cover the corners; east and west fit between them.
var (
	wallEast  = Rect{MinX: FromMM(2500), MaxX: FromMM(2550), MinZ: FromMM(-2500), MaxZ: FromMM(2500)}
	wallWest  = Rect{MinX: FromMM(-2550), MaxX: FromMM(-2500), MinZ: FromMM(-2500), MaxZ: FromMM(2500)}
	wallNorth = Rect{MinX: FromMM(-2550), MaxX: FromMM(2550), MinZ: FromMM(-2550), MaxZ: FromMM(-2500)} // far from the camera
	wallSouth = Rect{MinX: FromMM(-2550), MaxX: FromMM(2550), MinZ: FromMM(2500), MaxZ: FromMM(2550)}   // near the camera

	walls = []Rect{wallEast, wallWest, wallNorth, wallSouth}
)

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

// spawnPoints are where new chairs appear: the first one in the middle, the
// next ones around it, so players who join one after another don't start
// stacked on the same spot.
var spawnPoints = []struct{ X, Z Fixed }{
	{0, 0},
	{FromMM(-1500), 0},
	{FromMM(1500), 0},
	{0, FromMM(-1500)},
	{0, FromMM(1500)},
}
