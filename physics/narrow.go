package physics

// The narrowphase (step 2): given two bodies the broadphase put together, how
// they face each other. Every function here returns the direction from b
// towards a, a unit vector, and the gap between their surfaces, negative when
// they overlap. Swapping a and b flips the direction and keeps the gap:
// collision is decided per pair, the same both ways (the project's rule 7).

// touch returns how bodies a and b face each other.
func touch(a, b *Body) (Dir3, Fixed) {
	aCapsule, bCapsule := a.Shape.Kind == CapsuleShape, b.Shape.Kind == CapsuleShape
	switch {
	case aCapsule && bCapsule:
		return capsuleCapsule(a.Pos, a.Shape, b.Pos, b.Shape)
	case aCapsule:
		return capsuleBox(a.Pos, a.Shape, b.Shape.Bounds().Offset(b.Pos))
	case bCapsule:
		n, gap := capsuleBox(b.Pos, b.Shape, a.Shape.Bounds().Offset(a.Pos))
		return n.Neg(), gap
	default:
		return boxBox(a.Shape.Bounds().Offset(a.Pos), b.Shape.Bounds().Offset(b.Pos))
	}
}

// capsuleCapsule: both stand upright, so their axes are vertical segments
// and the closest points are simple: across, the line between the two axes;
// up and down, the gap between the segments' heights (none when they share
// heights).
func capsuleCapsule(pa Vec3, a Shape, pb Vec3, b Shape) (Dir3, Fixed) {
	d := Vec3{
		X: pa.X - pb.X,
		Y: pa.Y - pb.Y,
		Z: axisGap(pa.Z+a.Radius, pa.Z+a.Height-a.Radius, pb.Z+b.Radius, pb.Z+b.Height-b.Radius),
	}
	n, ok := d.Normalize()
	if !ok {
		n = Dir3{X: UnitOne} // the same axis: any way out will do, the same one every time
	}
	return n, d.Length() - a.Radius - b.Radius
}

// axisGap returns how far the segment [aLow, aHigh] is above [bLow, bHigh]:
// positive above, negative below, 0 when they share heights.
func axisGap(aLow, aHigh, bLow, bHigh Fixed) Fixed {
	switch {
	case aLow > bHigh:
		return aLow - bHigh
	case bLow > aHigh:
		return aHigh - bLow
	}
	return 0
}

// capsuleBox: a standing capsule at pos and a box. The point of the box
// nearest the capsule's axis is found one axis at a time (clamping), then
// the axis point nearest it. It returns the direction from the box towards
// the capsule.
func capsuleBox(pos Vec3, c Shape, box Box) (Dir3, Fixed) {
	low, high := pos.Z+c.Radius, pos.Z+c.Height-c.Radius // the capsule's axis
	var dz Fixed
	switch {
	case low > box.Max.Z: // the axis is above the box
		dz = low - box.Max.Z
	case high < box.Min.Z: // below
		dz = high - box.Min.Z
	}
	d := Vec3{X: pos.X - clamp(pos.X, box.Min.X, box.Max.X), Y: pos.Y - clamp(pos.Y, box.Min.Y, box.Max.Y), Z: dz}
	if n, ok := d.Normalize(); ok {
		return n, d.Length() - c.Radius
	}
	return deepestExit(pos, c, box)
}

// deepestExit: the capsule's axis runs through the box. It leaves by the
// shortest of the six ways out.
func deepestExit(pos Vec3, c Shape, box Box) (Dir3, Fixed) {
	exits := [6]struct {
		n    Dir3
		dist Fixed
	}{
		{Dir3{X: UnitOne}, box.Max.X + c.Radius - pos.X},
		{Dir3{X: -UnitOne}, pos.X - box.Min.X + c.Radius},
		{Dir3{Y: UnitOne}, box.Max.Y + c.Radius - pos.Y},
		{Dir3{Y: -UnitOne}, pos.Y - box.Min.Y + c.Radius},
		{Dir3{Z: UnitOne}, box.Max.Z - pos.Z},
		{Dir3{Z: -UnitOne}, pos.Z + c.Height - box.Min.Z},
	}
	best := exits[0]
	for _, e := range exits[1:] {
		if e.dist < best.dist {
			best = e
		}
	}
	return best.n, -best.dist
}

// boxBox: two boxes. On each axis, how much they overlap (negative: the gap
// between them). They part along the axis where that is least: the widest
// gap when apart, the shortest way out when overlapping.
func boxBox(a, b Box) (Dir3, Fixed) {
	over := [3]Fixed{
		min(a.Max.X, b.Max.X) - max(a.Min.X, b.Min.X),
		min(a.Max.Y, b.Max.Y) - max(a.Min.Y, b.Min.Y),
		min(a.Max.Z, b.Max.Z) - max(a.Min.Z, b.Min.Z),
	}
	axis := 0
	for k := 1; k < 3; k++ {
		if over[k] < over[axis] {
			axis = k
		}
	}
	// Which way: a's middle against b's (sums of their ends, to stay in integers).
	aMid := [3]Fixed{a.Min.X + a.Max.X, a.Min.Y + a.Max.Y, a.Min.Z + a.Max.Z}
	bMid := [3]Fixed{b.Min.X + b.Max.X, b.Min.Y + b.Max.Y, b.Min.Z + b.Max.Z}
	s := UnitOne
	if aMid[axis] < bMid[axis] {
		s = -UnitOne
	}
	var n Dir3
	switch axis {
	case 0:
		n.X = s
	case 1:
		n.Y = s
	default:
		n.Z = s
	}
	return n, -over[axis]
}
