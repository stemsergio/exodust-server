package physics

// ShapeKind says what a Shape is.
type ShapeKind uint8

const (
	BoxShape     ShapeKind = iota + 1 // an axis-aligned box
	CapsuleShape                      // a standing capsule
)

// Shape is the space a body fills, measured from its origin.
//
// A capsule stands on its origin: a vertical segment from Radius to
// Height − Radius above it, and everything within Radius of that segment.
// Characters are capsules: round, so they slide off each other, with no
// corners to snag. A capsule with Height = 2 × Radius is a sphere.
type Shape struct {
	Kind   ShapeKind
	Box    Box   // BoxShape: the box, measured from the origin
	Radius Fixed // CapsuleShape: how far it reaches from its axis
	Height Fixed // CapsuleShape: from its bottom (the origin) to its top; at least 2 × Radius
}

// Capsule returns a standing capsule shape, radius wide on each side of its
// axis and height tall.
func Capsule(radius, height Fixed) Shape {
	return Shape{Kind: CapsuleShape, Radius: radius, Height: height}
}

// BoxOf returns a box shape.
func BoxOf(b Box) Shape { return Shape{Kind: BoxShape, Box: b} }

// Bounds returns the box around the shape, measured from the origin: for a
// capsule, its square footprint, as tall as it is. Against the static world
// (walls and ground) a body collides as its Bounds: see Space.Step.
func (s Shape) Bounds() Box {
	if s.Kind == CapsuleShape {
		return Box{Min: Vec3{X: -s.Radius, Y: -s.Radius}, Max: Vec3{X: s.Radius, Y: s.Radius, Z: s.Height}}
	}
	return s.Box
}
