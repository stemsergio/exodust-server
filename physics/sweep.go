package physics

// The sweep against the static world (steps 4 and 5): how a dynamic body
// moves among the map's walls and over its ground. It started as sim's
// stopgap (plan step 3) and stays in the engine: exact, and no speed tunnels.

// sweptArea is the box a body covers on its way: where it is now, grown by
// its step on every axis.
func sweptArea(body Box, step Vec3) Box {
	return Box{
		Min: Vec3{body.Min.X + min(step.X, 0), body.Min.Y + min(step.Y, 0), body.Min.Z + min(step.Z, 0)},
		Max: Vec3{body.Max.X + max(step.X, 0), body.Max.Y + max(step.Y, 0), body.Max.Z + max(step.Z, 0)},
	}
}

// slide moves a body whose origin is at pos and whose bounds are bounds by
// step, stopping flush against the first solid in its way and on the ground
// of world. It returns where the body ends, and which axes (X, Y, Z) were cut
// short.
//
// One axis at a time: X, then Y, then Z. Pushing diagonally into a wall then
// blocks only the axis that hits it, and the body slides along the wall. (The
// path is an L, X then Y, instead of the straight diagonal. Steps are a few
// cm, so the difference never shows; it is also why each axis is swept with
// only additions and comparisons, no division.)
func slide(pos Vec3, bounds Box, step Vec3, solids []Box, world StaticWorld) (Vec3, [3]bool) {
	var hit [3]bool
	x := sweepX(bounds.Offset(pos), pos.X, step.X, solids)
	hit[0] = x != pos.X+step.X
	pos.X = x
	y := sweepY(bounds.Offset(pos), pos.Y, step.Y, solids)
	hit[1] = y != pos.Y+step.Y
	pos.Y = y
	z := sweepZ(bounds.Offset(pos), pos, step.Z, solids, world)
	hit[2] = z != pos.Z+step.Z
	pos.Z = z
	return pos, hit
}

// sweepX moves a body along X by step and returns its new x, stopping at the
// nearest solid in the way. body is the box it fills now.
//
// Picture the body sliding east: the band it sweeps through is its Y and Z
// range, from its east face onwards. A solid is in the way if it crosses that
// band and starts at or after the body's east face. The body can then advance
// at most the gap between the two, and the nearest solid (the smallest gap)
// wins. Moving west is the mirror image.
//
// Nothing is skipped, however long the step: every solid between the start
// and the end is looked at, not just the end. Moving first and checking after
// ("discrete" collision) lets a step longer than the body plus a wall land
// clean on the other side ("tunnelling"); looking ahead along the path is
// "continuous" collision (CCD).
func sweepX(body Box, x, step Fixed, solids []Box) Fixed {
	if step == 0 {
		return x
	}
	target := x + step // where the body would end with nothing in the way
	for _, s := range solids {
		if s.Max.Y <= body.Min.Y || s.Min.Y >= body.Max.Y || s.Max.Z <= body.Min.Z || s.Min.Z >= body.Max.Z {
			continue // beside the band (touching counts as beside): it can't be hit
		}
		if step > 0 && s.Min.X >= body.Max.X {
			target = min(target, x+(s.Min.X-body.Max.X)) // the free space up to it
		}
		if step < 0 && s.Max.X <= body.Min.X {
			target = max(target, x-(body.Min.X-s.Max.X))
		}
		// Solids behind the body, or already overlapping it, are ignored:
		// moving this way can't reach them.
	}
	return target
}

// sweepY is sweepX along the other axis: the band is the body's X and Z range.
func sweepY(body Box, y, step Fixed, solids []Box) Fixed {
	if step == 0 {
		return y
	}
	target := y + step
	for _, s := range solids {
		if s.Max.X <= body.Min.X || s.Min.X >= body.Max.X || s.Max.Z <= body.Min.Z || s.Min.Z >= body.Max.Z {
			continue
		}
		if step > 0 && s.Min.Y >= body.Max.Y {
			target = min(target, y+(s.Min.Y-body.Max.Y))
		}
		if step < 0 && s.Max.Y <= body.Min.Y {
			target = max(target, y-(body.Min.Y-s.Max.Y))
		}
	}
	return target
}

// sweepZ moves a body up or down by step and returns its new z: rising, it
// stops under a solid; falling, on top of a solid or on the ground under its
// origin (pos). The ground holds only a body that is on or above it: one that
// already fell below it keeps falling.
func sweepZ(body Box, pos Vec3, step Fixed, solids []Box, world StaticWorld) Fixed {
	if step == 0 {
		return pos.Z
	}
	target := pos.Z + step
	for _, s := range solids {
		if s.Max.X <= body.Min.X || s.Min.X >= body.Max.X || s.Max.Y <= body.Min.Y || s.Min.Y >= body.Max.Y {
			continue
		}
		if step > 0 && s.Min.Z >= body.Max.Z {
			target = min(target, pos.Z+(s.Min.Z-body.Max.Z))
		}
		if step < 0 && s.Max.Z <= body.Min.Z {
			target = max(target, pos.Z-(body.Min.Z-s.Max.Z))
		}
	}
	if step < 0 {
		if h, ok := world.GroundAt(pos.X, pos.Y); ok && body.Min.Z >= h {
			target = max(target, pos.Z-(body.Min.Z-h))
		}
	}
	return target
}
