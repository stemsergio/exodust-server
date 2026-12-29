package physics

import "math/bits"

// Solids: the shapes of the static world (since 2026-12-15). The game plays
// its maps built into one piece of world geometry, and Sergio chose convex
// solids as its first kind of shape (../MAPS.md, "The built map"). A solid is
// convex: flat faces and no dents. A box square to the axes is the commonest,
// and the cheapest; any other (a wedge, a prism cut along a diagonal, a box
// turned to any heading) is a hull. Other kinds of shape (terrain heights,
// triangle meshes) may join later, as kinds of their own.
//
// Whether a body's box touches a hull is told by the separating axis test:
// two convex shapes don't overlap exactly when some direction separates them,
// that is, seen along it their shadows don't overlap. For a box and a convex
// solid the directions worth trying are few: the box's three axes, the
// solid's faces, and the crosses of the solid's edges with the box's axes.
// Bodies only ever turn about the vertical and collide with the static world
// as boxes square to the axes, so a hull can work out its directions once,
// when the map loads.

// Solid is one convex piece of the static world. Bounds is the box around it;
// a box solid is exactly its Bounds.
type Solid struct {
	Bounds Box
	hull   *hull // nil: a box
}

// hull is what a solid that is not a box adds to its Bounds: the directions,
// other than X, Y and Z, that can separate a body's box from it, and how far
// it reaches along each.
type hull struct {
	axes []axis
}

// axis is one direction that can separate a body's box from a hull, and the
// hull's shadow along it: from lo to hi, the least and the most of dir·p over
// its corners p.
type axis struct {
	dir    Dir3
	lo, hi Fixed
}

// parallelTolerance is how far, in Units, the cross of two directions may be
// from zero for them to count as one: rounding leaves a few Units, and two
// faces a millionth of a radian apart test the same.
const parallelTolerance Unit = 1 << 8

// BoxSolid returns the solid that is box b.
func BoxSolid(b Box) Solid { return Solid{Bounds: b} }

// IsBox reports whether s is a box square to the axes: its Bounds, and
// nothing more.
func (s Solid) IsBox() bool { return s.hull == nil }

// Overlaps reports whether box b and solid s overlap: some part of b is
// inside s. Touching is not overlapping. It is the separating axis test of
// the top of this file: no direction separates them. The game asks it before
// putting a body back where it was saved (2026-12-28, ../GAMEPLAY.md): a map
// edited since may have a wall there now.
func (s Solid) Overlaps(b Box) bool {
	if !s.Bounds.Overlaps(b) {
		return false // the box's own three axes: the hull's shadows along them are its Bounds
	}
	if s.hull == nil {
		return true
	}
	for _, a := range s.hull.axes {
		lo, hi := a.dir.span(b)
		if hi <= a.lo || lo >= a.hi {
			return false
		}
	}
	return true
}

// HullSolid returns the convex solid with these corners and faces, each face
// the indices of its corners in counter-clockwise order seen from outside. It
// trusts them: the caller checks first that they close a convex solid with
// some volume (sim does, on the map's whole millimetres). A hull whose faces
// are all square to the axes is a box, and comes back as one.
func HullSolid(corners []Vec3, faces [][]int) Solid {
	s := Solid{Bounds: Box{Min: corners[0], Max: corners[0]}}
	for _, c := range corners[1:] {
		s.Bounds.Min = Vec3{min(s.Bounds.Min.X, c.X), min(s.Bounds.Min.Y, c.Y), min(s.Bounds.Min.Z, c.Z)}
		s.Bounds.Max = Vec3{max(s.Bounds.Max.X, c.X), max(s.Bounds.Max.Y, c.Y), max(s.Bounds.Max.Z, c.Z)}
	}

	var dirs []Dir3
	keep := func(v Vec3) {
		d, ok := v.Normalize()
		if !ok || alongAnAxis(d) {
			return
		}
		for _, k := range dirs {
			if parallel(k, d) {
				return
			}
		}
		dirs = append(dirs, d)
	}
	for _, f := range faces {
		keep(faceNormal(corners, f))
	}
	for _, f := range faces {
		for i, a := range f {
			e, ok := corners[f[(i+1)%len(f)]].Sub(corners[a]).Normalize()
			if !ok {
				continue
			}
			// The crosses of the edge with X, Y and Z, written out: e × X is
			// (0, e.Z, -e.Y), and so on.
			keep(Vec3{0, Fixed(e.Z), Fixed(-e.Y)})
			keep(Vec3{Fixed(-e.Z), 0, Fixed(e.X)})
			keep(Vec3{Fixed(e.Y), Fixed(-e.X), 0})
		}
	}
	if len(dirs) == 0 {
		return s // every face square to the axes: a box
	}

	h := &hull{axes: make([]axis, len(dirs))}
	for i, d := range dirs {
		lo := d.Dot(corners[0])
		hi := lo
		for _, c := range corners[1:] {
			p := d.Dot(c)
			lo, hi = min(lo, p), max(hi, p)
		}
		h.axes[i] = axis{dir: d, lo: lo, hi: hi}
	}
	s.hull = h
	return s
}

// faceNormal returns a vector out of face f (corners' indices, counter-
// clockwise seen from outside), by Newell's method: it sums over the face's
// edges, so a face with many corners, or one corner a hair off its plane,
// still gets a sound normal. Measured from the face's first corner, so the
// numbers stay as small as the face: a face 2 km across with 64 corners sums
// below 2⁶², inside an int64.
func faceNormal(corners []Vec3, f []int) Vec3 {
	o := corners[f[0]]
	var n Vec3
	for i := range f {
		a := corners[f[i]].Sub(o)
		b := corners[f[(i+1)%len(f)]].Sub(o)
		n.X += (a.Y - b.Y) * (a.Z + b.Z)
		n.Y += (a.Z - b.Z) * (a.X + b.X)
		n.Z += (a.X - b.X) * (a.Y + b.Y)
	}
	return n
}

// alongAnAxis reports whether d is X, Y or Z, either way: directions the
// solid's Bounds already test.
func alongAnAxis(d Dir3) bool {
	small := func(u Unit) bool { return u >= -parallelTolerance && u <= parallelTolerance }
	return (small(d.X) && small(d.Y)) || (small(d.Y) && small(d.Z)) || (small(d.X) && small(d.Z))
}

// parallel reports whether a and b are the same direction, either way.
func parallel(a, b Dir3) bool {
	small := func(u Unit) bool { return u >= -parallelTolerance && u <= parallelTolerance }
	return small(a.Y.Mul(b.Z)-a.Z.Mul(b.Y)) && small(a.Z.Mul(b.X)-a.X.Mul(b.Z)) && small(a.X.Mul(b.Y)-a.Y.Mul(b.X))
}

// allBoxes reports whether every solid is a box: then the sweep along the
// axes, exact and cheap, does the whole job.
func allBoxes(solids []Solid) bool {
	for i := range solids {
		if solids[i].hull != nil {
			return false
		}
	}
	return true
}

// span returns the shadow of box b along d: the least and the most of d·p
// over its corners.
func (d Dir3) span(b Box) (lo, hi Fixed) {
	parts := [3]struct {
		from, to Fixed
		u        Unit
	}{{b.Min.X, b.Max.X, d.X}, {b.Min.Y, b.Max.Y, d.Y}, {b.Min.Z, b.Max.Z, d.Z}}
	for _, p := range parts {
		a, c := MulUnit(p.from, p.u), MulUnit(p.to, p.u)
		lo += min(a, c)
		hi += max(a, c)
	}
	return lo, hi
}

// cmpProducts returns the sign of a·b − c·d, exactly: the products go
// through 128 bits. It compares two fractions without dividing: n1/d1 is
// below n2/d2 exactly when n1·d2 is below n2·d1, for d1 and d2 above 0.
func cmpProducts(a, b, c, d int64) int {
	h1, l1, n1 := mul128(a, b)
	h2, l2, n2 := mul128(c, d)
	if n1 != n2 {
		if n1 {
			return -1
		}
		return 1
	}
	m := 0
	switch {
	case h1 != h2:
		m = cmpUint(h1, h2)
	default:
		m = cmpUint(l1, l2)
	}
	if n1 {
		return -m
	}
	return m
}

// mul128 returns |a·b| as two 64-bit halves, and whether a·b is below 0.
func mul128(a, b int64) (hi, lo uint64, negative bool) {
	hi, lo = bits.Mul64(abs64(a), abs64(b))
	return hi, lo, (a < 0) != (b < 0) && hi|lo != 0
}

func cmpUint(a, b uint64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// mulDiv returns x·num/den, rounding toward zero, for 0 ≤ num ≤ den and
// den > 0: the share num/den of x. The product goes through 128 bits, and the
// result is never longer than x.
func mulDiv(x, num, den Fixed) Fixed {
	hi, lo := bits.Mul64(abs64(int64(x)), uint64(num))
	q, _ := bits.Div64(hi, lo, uint64(den))
	if x < 0 {
		return -Fixed(q)
	}
	return Fixed(q)
}
