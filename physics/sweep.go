package physics

// The sweep against the static world (steps 4 and 5): how a dynamic body
// moves among the map's solids. It started as sim's stopgap (plan step 3) and
// stays in the engine: exact, and no speed tunnels.
//
// Two ways, by what is near the body (since 2026-12-15, when solids at any
// angle came with the built map, ../MAPS.md):
//
//   - Only boxes square to the axes, as on every map yet: the sweep along the
//     axes, one at a time (slide). Exact, with only additions and comparisons.
//   - Anything else: the sweep along the step (slideHull). The body moves
//     straight to the first face it would cross, loses the part of what is
//     left of its step that goes into that face, and slides on with the
//     rest, up to maxSlides faces in one step, as the characters of Quake and
//     Unreal do. Faces square to the axes stay exact there too; the body stops
//     skin away from the others, so that rounding never sinks it into them.

const (
	// maxSlides is the most faces one step slides along. A corner takes two
	// and the floor one more; what is left after the last is dropped.
	maxSlides = 4

	// skin is how far, in raw units, a body stops from a face not square to
	// the axes: 8, about 0.12 mm. Rounding a move along such a face errs by a
	// few raw units at most, and must never end inside the solid.
	skin Fixed = 8
)

// sweptArea is the box a body covers on its way: where it is now, grown by
// its step on every axis. The broadphase finds pairs of bodies by it.
func sweptArea(body Box, step Vec3) Box {
	return Box{
		Min: Vec3{body.Min.X + min(step.X, 0), body.Min.Y + min(step.Y, 0), body.Min.Z + min(step.Z, 0)},
		Max: Vec3{body.Max.X + max(step.X, 0), body.Max.Y + max(step.Y, 0), body.Max.Z + max(step.Z, 0)},
	}
}

// reachArea is the box a body may reach in one step: where it is now, grown
// on every side by the step's length along X, Y and Z together, and a few
// skins more. Sliding along a slanted face can carry a body sideways, out of
// the box its step alone sweeps, but never further than this.
func reachArea(body Box, step Vec3) Box {
	r := abs(step.X) + abs(step.Y) + abs(step.Z) + 16*skin
	grow := Vec3{r, r, r}
	return Box{Min: body.Min.Sub(grow), Max: body.Max.Add(grow)}
}

// slide moves a body whose origin is at pos and whose bounds are bounds by
// step, stopping flush against the first solid in its way. Every solid must
// be a box (allBoxes). It returns where the body ends, and which axes (X, Y,
// Z) were cut short.
//
// One axis at a time: X, then Y, then Z. Pushing diagonally into a wall then
// blocks only the axis that hits it, and the body slides along the wall. (The
// path is an L, X then Y, instead of the straight diagonal. Steps are a few
// cm, so the difference never shows; it is also why each axis is swept with
// only additions and comparisons, no division.)
func slide(pos Vec3, bounds Box, step Vec3, solids []Solid) (Vec3, [3]bool) {
	var hit [3]bool
	x := sweepX(bounds.Offset(pos), pos.X, step.X, solids)
	hit[0] = x != pos.X+step.X
	pos.X = x
	y := sweepY(bounds.Offset(pos), pos.Y, step.Y, solids)
	hit[1] = y != pos.Y+step.Y
	pos.Y = y
	z := sweepZ(bounds.Offset(pos), pos.Z, step.Z, solids)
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
func sweepX(body Box, x, step Fixed, solids []Solid) Fixed {
	if step == 0 {
		return x
	}
	target := x + step // where the body would end with nothing in the way
	for i := range solids {
		s := &solids[i].Bounds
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
func sweepY(body Box, y, step Fixed, solids []Solid) Fixed {
	if step == 0 {
		return y
	}
	target := y + step
	for i := range solids {
		s := &solids[i].Bounds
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

// sweepZ is sweepX along the vertical: the band is the body's X and Y range.
// Falling, a body stops on top of a solid: floors are solids like any other
// (since 2026-12-15; until then the ground was a height under each point).
func sweepZ(body Box, z, step Fixed, solids []Solid) Fixed {
	if step == 0 {
		return z
	}
	target := z + step
	for i := range solids {
		s := &solids[i].Bounds
		if s.Max.X <= body.Min.X || s.Min.X >= body.Max.X || s.Max.Y <= body.Min.Y || s.Min.Y >= body.Max.Y {
			continue
		}
		if step > 0 && s.Min.Z >= body.Max.Z {
			target = min(target, z+(s.Min.Z-body.Max.Z))
		}
		if step < 0 && s.Max.Z <= body.Min.Z {
			target = max(target, z-(body.Min.Z-s.Max.Z))
		}
	}
	return target
}

// slideHull moves a body whose origin is at pos and whose bounds are bounds
// by step, among solids of any kind: straight to the first face it touches,
// then on along it with what is left of the step, at most maxSlides times. It
// returns where the body ends, and hits with the normals of the faces it
// touched on the way appended, in order: each pointing out of its solid,
// towards the body.
func slideHull(pos Vec3, bounds Box, step Vec3, solids []Solid, hits []Dir3) (Vec3, []Dir3) {
	left := step
	for range maxSlides {
		if left == (Vec3{}) {
			return pos, hits
		}
		body := bounds.Offset(pos)
		found := false
		var num, den Fixed
		var normal Dir3
		for i := range solids {
			n, d, nrm, ok := firstTouch(body, left, &solids[i])
			// The earliest touch wins; on a tie, the first solid listed.
			if ok && (!found || cmpProducts(int64(n), int64(den), int64(num), int64(d)) < 0) {
				found, num, den, normal = true, n, d, nrm
			}
		}
		if !found {
			return pos.Add(left), hits
		}
		moved := Vec3{mulDiv(left.X, num, den), mulDiv(left.Y, num, den), mulDiv(left.Z, num, den)}
		pos = pos.Add(moved)
		left = left.Sub(moved)
		hits = append(hits, normal)
		if into := normal.Dot(left); into < 0 {
			left = clip(left, normal, into, skin)
		}
	}
	return pos, hits
}

// firstTouch finds when a body's box, now at body and moving by step, first
// touches solid s: after num/den of the step (0 ≤ num/den < 1), with normal
// pointing out of the solid, towards the body. ok is false if it never
// touches it on the way, or is inside it already: then it is let out, as the
// sweep along the axes lets it out.
//
// Along every direction that may separate them (X, Y and Z, then the hull's
// own), the body's shadow and the solid's give the share of the step at
// which they start to overlap, and the share at which they stop. The body
// touches the solid when they overlap along every direction at once: from
// the latest start, if it comes before the earliest stop and within the step.
// Along the hull's own directions the solid's shadow is grown by skin.
func firstTouch(body Box, step Vec3, s *Solid) (num, den Fixed, normal Dir3, ok bool) {
	var w window
	inside := true // the body overlaps the solid itself, not just its skin
	for _, a := range [3]struct {
		lo, hi, slo, shi, v Fixed
		dir                 Dir3
	}{
		{body.Min.X, body.Max.X, s.Bounds.Min.X, s.Bounds.Max.X, step.X, Dir3{X: UnitOne}},
		{body.Min.Y, body.Max.Y, s.Bounds.Min.Y, s.Bounds.Max.Y, step.Y, Dir3{Y: UnitOne}},
		{body.Min.Z, body.Max.Z, s.Bounds.Min.Z, s.Bounds.Max.Z, step.Z, Dir3{Z: UnitOne}},
	} {
		if !w.add(a.lo, a.hi, a.slo, a.shi, a.v, a.dir) {
			return 0, 0, Dir3{}, false
		}
		inside = inside && a.hi > a.slo && a.lo < a.shi
	}
	if s.hull != nil {
		for i := range s.hull.axes {
			a := &s.hull.axes[i]
			lo, hi := a.dir.span(body)
			if !w.add(lo, hi, a.lo-skin, a.hi+skin, a.dir.Dot(step), a.dir) {
				return 0, 0, Dir3{}, false
			}
			inside = inside && hi > a.lo && lo < a.hi
		}
	}

	switch {
	case inside, !w.hasIn:
		return 0, 0, Dir3{}, false // already inside, or not moving at all
	case w.outNum <= 0, cmpProducts(int64(w.inNum), int64(w.outDen), int64(w.outNum), int64(w.inDen)) >= 0:
		return 0, 0, Dir3{}, false // moving away, or past it without meeting
	case w.inNum >= w.inDen:
		return 0, 0, Dir3{}, false // it would meet it after the step
	case w.inNum >= 0:
		return w.inNum, w.inDen, w.normal, true
	}

	// The body overlaps the solid grown by skin, though not the solid itself:
	// it is within skin of one of the hull's faces (only the hull's
	// directions are grown). It touches that face now if it moves towards it;
	// moving along it or away, it can't reach the solid.
	for i := range s.hull.axes {
		a := &s.hull.axes[i]
		lo, hi := a.dir.span(body)
		v := a.dir.Dot(step)
		switch {
		case hi <= a.lo && v > 0:
			return 0, 1, a.dir.Neg(), true
		case lo >= a.hi && v < 0:
			return 0, 1, a.dir, true
		}
	}
	return 0, 0, Dir3{}, false
}

// window is the share of a step during which a body's shadow overlaps a
// solid's along every direction tried so far: from in to out, each a fraction
// num/den with den above 0.
type window struct {
	inNum, inDen   Fixed
	outNum, outDen Fixed
	hasIn, hasOut  bool
	normal         Dir3 // the direction whose overlap starts last, out of the solid towards the body
}

// add narrows w by one direction, dir: the body's shadow lo..hi moving v
// along it, the solid's slo..shi. It returns false when the two never
// overlap along it, touching included: the body passes beside the solid.
func (w *window) add(lo, hi, slo, shi, v Fixed, dir Dir3) bool {
	if v == 0 {
		return hi > slo && lo < shi
	}
	var in, out Fixed
	normal := dir
	if v > 0 {
		in, out = slo-hi, shi-lo
		normal = dir.Neg()
	} else {
		in, out = lo-shi, hi-slo
	}
	d := abs(v)
	if !w.hasIn || cmpProducts(int64(in), int64(w.inDen), int64(w.inNum), int64(d)) > 0 {
		w.inNum, w.inDen, w.hasIn, w.normal = in, d, true, normal
	}
	if !w.hasOut || cmpProducts(int64(out), int64(w.outDen), int64(w.outNum), int64(d)) < 0 {
		w.outNum, w.outDen, w.hasOut = out, d, true
	}
	return true
}

// clip returns v without its part into a face of normal n (into is n·v, below
// 0), and push more, away from the face. Square to an axis the part goes
// exactly and push is not needed, as in the sweep along the axes. Otherwise
// rounding may leave v a hair into the face, and push makes sure it points a
// hair out instead: the body then slides along the face, never into it.
func clip(v Vec3, n Dir3, into, push Fixed) Vec3 {
	switch {
	case n.Y == 0 && n.Z == 0 && (n.X == UnitOne || n.X == -UnitOne):
		v.X = 0
	case n.X == 0 && n.Z == 0 && (n.Y == UnitOne || n.Y == -UnitOne):
		v.Y = 0
	case n.X == 0 && n.Y == 0 && (n.Z == UnitOne || n.Z == -UnitOne):
		v.Z = 0
	default:
		v = v.Sub(n.Scale(into - push))
	}
	return v
}
