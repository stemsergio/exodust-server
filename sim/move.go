package sim

// Movement and walls, with a swept test: a body can't jump through a wall,
// however fast it goes. Axes: X east, Y north (see ../COORDINATES.md).
//
// The browser prototype (wwwroot/game/movement.js) and the first Go version
// moved the body first and checked for walls after ("discrete" collision).
// That only looks at where each step ends: a step longer than the body plus a
// wall lands clean on the other side, and nobody notices ("tunnelling").
// Here we look ahead along the path instead ("continuous" collision, CCD):
// which wall would the body reach first, and stop there.
//
// Stopgap until the physics engine (Isaac) exists. Then the walls become
// static bodies there, and this file shrinks to "turn the held arrows into
// a velocity".

// moveChair moves one chair one tick along its held arrows, stopping at the
// walls of level lv. No acceleration: full speed while an arrow is held,
// stopped when released.
func moveChair(lv *Level, c *Chair) {
	east := c.Held&KeyRight != 0
	west := c.Held&KeyLeft != 0
	north := c.Held&KeyUp != 0
	south := c.Held&KeyDown != 0

	// "a != b" on two booleans is true when exactly one of them is true:
	// holding left and right together cancels out, as on a keyboard.
	movesX := east != west
	movesY := north != south
	if !movesX && !movesY {
		return
	}

	// Diagonally, a shorter step on each axis, or the chair would go 41 %
	// faster (the diagonal of a 1 x 1 square is 1.41 long).
	step := chairStep
	if movesX && movesY {
		step = chairDiagonalStep
	}

	// The camera looks north, so the up arrow is north (+Y) and right is east (+X).
	var stepX, stepY Fixed
	if movesX {
		stepX = step
		if west {
			stepX = -step
		}
	}
	if movesY {
		stepY = step
		if south {
			stepY = -step
		}
	}

	// Only walls near the path can stop the chair. The path covers where the
	// chair is now plus the step on each axis; the level hands over the walls
	// of the cells under it (see wallsNear), not every wall of the map.
	body := chairFootprint.At(c.X, c.Y)
	path := Rect{
		MinX: body.MinX + min(stepX, 0), MaxX: body.MaxX + max(stepX, 0),
		MinY: body.MinY + min(stepY, 0), MaxY: body.MaxY + max(stepY, 0),
	}
	var buf [16]Rect // room for the usual handful of walls without allocating
	near := lv.wallsNear(path, buf[:0])

	c.X, c.Y = moveAndCollide(c.X, c.Y, chairFootprint, stepX, stepY, near)
}

// moveAndCollide moves a body by (stepX, stepY), stopping flush against the
// first solid in its way. The body's origin is at (x, y) and fp is its
// rectangle measured from that origin. It returns the new origin.
//
// One axis at a time, X first, then Y. Pushing diagonally into a wall then
// blocks only the axis that hits it, and the body slides along the wall.
// (The path is an L, X then Y, rather than the straight diagonal. Steps are
// a few cm, so the difference never shows; it is also why each axis can be
// swept with only additions and comparisons, no division.)
func moveAndCollide(x, y Fixed, fp Rect, stepX, stepY Fixed, solids []Rect) (Fixed, Fixed) {
	x = sweepX(fp.At(x, y), x, stepX, solids)
	y = sweepY(fp.At(x, y), y, stepY, solids)
	return x, y
}

// sweepX moves a body along X by step and returns its new origin x, stopping
// at the nearest solid in the way. body is the rectangle it covers now.
//
// Picture the body sliding east: the band it sweeps through is its current
// Y range, from its east edge onwards. A wall is in the way if it crosses
// that band and starts at or after the body's east edge. The body can then
// advance at most the gap between the two, and the nearest wall (the
// smallest gap) wins. Moving west is the mirror image.
//
// Nothing is skipped, however long the step: every wall between the start
// and the end is looked at, not just the end.
func sweepX(body Rect, x, step Fixed, solids []Rect) Fixed {
	if step == 0 {
		return x
	}
	target := x + step // where the body would end up with nothing in the way
	for _, w := range solids {
		// Beside the band (touching counts as beside): it can't be hit.
		if w.MaxY <= body.MinY || w.MinY >= body.MaxY {
			continue
		}
		if step > 0 && w.MinX >= body.MaxX {
			gap := w.MinX - body.MaxX // free space between our east edge and the wall
			target = min(target, x+gap)
		}
		if step < 0 && w.MaxX <= body.MinX {
			gap := body.MinX - w.MaxX // free space between the wall and our west edge
			target = max(target, x-gap)
		}
		// Walls behind the body, or already overlapping it, are ignored:
		// they can't be reached by moving this way.
	}
	return target
}

// sweepY is sweepX along the other axis: the band is the body's X range.
func sweepY(body Rect, y, step Fixed, solids []Rect) Fixed {
	if step == 0 {
		return y
	}
	target := y + step
	for _, w := range solids {
		if w.MaxX <= body.MinX || w.MinX >= body.MaxX {
			continue
		}
		if step > 0 && w.MinY >= body.MaxY {
			gap := w.MinY - body.MaxY
			target = min(target, y+gap)
		}
		if step < 0 && w.MaxY <= body.MinY {
			gap := body.MinY - w.MaxY
			target = max(target, y-gap)
		}
	}
	return target
}

// overlaps reports whether a and b overlap: they overlap on X and on Y. On one
// axis, a and b overlap when a starts before b ends and ends after b starts.
//
// Touching is not overlapping, and with integers touching is exact: no
// tolerance needed. Symmetric, overlaps(a, b) == overlaps(b, a), as the project
// rules require of every collision test. Movement no longer uses it (the
// sweep never lets bodies overlap); the tests do, to check that.
func overlaps(a, b Rect) bool {
	return a.MinX < b.MaxX && a.MaxX > b.MinX &&
		a.MinY < b.MaxY && a.MaxY > b.MinY
}
