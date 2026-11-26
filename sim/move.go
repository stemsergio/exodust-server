package sim

// Movement and walls: the same algorithm the browser prototype had
// (wwwroot/game/movement.js), now in integers and on the server.
//
// Stopgap until the physics engine (Isaac) exists. Then the walls become
// static bodies there, and this file shrinks to "turn the held arrows into
// a velocity".

// moveChair moves one chair one tick along its held arrows, stopping at walls.
// No acceleration: full speed while an arrow is held, stopped when released.
func moveChair(c *Chair) {
	right := c.Held&KeyRight != 0
	left := c.Held&KeyLeft != 0
	down := c.Held&KeyDown != 0
	up := c.Held&KeyUp != 0

	// "a != b" on two booleans is true when exactly one of them is true:
	// holding left and right together cancels out, as on a keyboard.
	movesX := right != left
	movesZ := down != up
	if !movesX && !movesZ {
		return
	}

	// Diagonally, a shorter step on each axis, or the chair would go 41 %
	// faster (the diagonal of a 1 x 1 square is 1.41 long).
	step := chairStep
	if movesX && movesZ {
		step = chairDiagonalStep
	}

	// Up on the screen is away from the camera: -Z. Right is +X.
	var stepX, stepZ Fixed
	if movesX {
		stepX = step
		if left {
			stepX = -step
		}
	}
	if movesZ {
		stepZ = step
		if up {
			stepZ = -step
		}
	}

	c.X, c.Z = moveAndCollide(c.X, c.Z, chairFootprint, stepX, stepZ, walls)
}

// moveAndCollide moves a body by (stepX, stepZ) and stops it flush against any
// of the solids it would enter. The body's origin is at (x, z) and fp is its
// rectangle measured from that origin. It returns the new origin.
//
// One axis at a time, X first, then Z. Pushing diagonally into a wall then
// blocks only the axis that hits it, and the body slides along the wall.
//
// Only where each step ends is checked, not the path. A step longer than the
// body plus the wall (about 0.6 m + 0.05 m) could land clean on the other side
// ("tunnelling"). The chair steps 0.067 m per tick, far below that.
func moveAndCollide(x, z Fixed, fp Rect, stepX, stepZ Fixed, solids []Rect) (Fixed, Fixed) {
	if stepX != 0 {
		x += stepX
		for _, w := range solids {
			if !overlaps(fp.At(x, z), w) {
				continue
			}
			// We went into w: put the body back, flush against the side it came
			// from. Moving right, our right edge (x + fp.MaxX) must end exactly
			// on the wall's left side (w.MinX). Moving left, the mirror image.
			if stepX > 0 {
				x = w.MinX - fp.MaxX
			} else {
				x = w.MaxX - fp.MinX
			}
		}
	}

	if stepZ != 0 {
		z += stepZ
		for _, w := range solids {
			if !overlaps(fp.At(x, z), w) {
				continue
			}
			if stepZ > 0 {
				z = w.MinZ - fp.MaxZ
			} else {
				z = w.MaxZ - fp.MinZ
			}
		}
	}

	return x, z
}

// overlaps reports whether a and b overlap: they overlap on X and on Z. On one
// axis, a and b overlap when a starts before b ends and ends after b starts.
//
// Touching is not overlapping, and with integers touching is exact: no
// tolerance needed. Symmetric, overlaps(a, b) == overlaps(b, a), as the project
// rules require of every collision test.
func overlaps(a, b Rect) bool {
	return a.MinX < b.MaxX && a.MaxX > b.MinX &&
		a.MinZ < b.MaxZ && a.MaxZ > b.MinZ
}
