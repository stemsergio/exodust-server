package physics

// Box is an axis-aligned box: everything between Min and Max on all three
// axes. Shapes, walls and the space a body sweeps through are Boxes.
type Box struct {
	Min, Max Vec3
}

// BoxMM builds a Box from millimetres, rounding toward zero, in the order
// west, east, south, north, bottom, top.
func BoxMM(minX, maxX, minY, maxY, minZ, maxZ int64) Box {
	return Box{
		Min: Vec3{FromMM(minX), FromMM(minY), FromMM(minZ)},
		Max: Vec3{FromMM(maxX), FromMM(maxY), FromMM(maxZ)},
	}
}

// Offset returns b moved by v: a shape measured from a body's origin, put
// where the body is.
func (b Box) Offset(v Vec3) Box {
	return Box{b.Min.Add(v), b.Max.Add(v)}
}

// Overlaps reports whether b and o overlap: on X, on Y and on Z. On one axis,
// two boxes overlap when each starts before the other ends.
//
// Touching is not overlapping, and with integers touching is exact: no
// tolerance needed. Symmetric, b.Overlaps(o) == o.Overlaps(b), as the
// project's rule 7 demands of every collision test.
func (b Box) Overlaps(o Box) bool {
	return b.Min.X < o.Max.X && b.Max.X > o.Min.X &&
		b.Min.Y < o.Max.Y && b.Max.Y > o.Min.Y &&
		b.Min.Z < o.Max.Z && b.Max.Z > o.Min.Z
}
