package physics

// The contract between physics and the game (../ARCHITECTURE.md, section 9):
// what the game hands over each tick (bodies, the static world, its rules for
// pairs) and what it gets back (the bodies moved, and the contacts).

// BodyKind says how a body moves.
type BodyKind uint8

const (
	Static    BodyKind = iota + 1 // never moves; infinite mass
	Kinematic                     // moves exactly as its velocity says: pushes, is never pushed, walls don't stop it
	Dynamic                       // falls, gets pushed, and the static world stops it
)

// Body is one thing physics moves, as it sees it. The game copies its own
// components into Bodies before each Step, and the results back after it.
type Body struct {
	Kind  BodyKind
	Pos   Vec3  // where its origin is
	Vel   Vec3  // metres per tick
	Shape Shape // the space it fills, measured from Pos

	InvMass      Fixed // 1/kg: how much an impulse changes its speed (Dynamic bodies only)
	GravityScale Fixed // One: full gravity; 0: none (how the game's gravity switch arrives)
	Friction     Fixed // μ: how much it resists sliding along another body
	Restitution  Fixed // e, from 0 to One: how much of its speed a bounce gives back

	// Collision layers (M5): two bodies collide when each one's layer is in
	// the other's mask. The game keeps its world layer in every mask; the
	// static world itself stops every Solid body.
	Layer, Mask uint32
	Solid       bool // it collides: the static world stops it, other bodies push it
	Zone        bool // it only detects: its overlaps are reported, nothing is pushed
}

// invMass is how much an impulse moves b: 0 for what nothing pushes.
func invMass(b *Body) Fixed {
	if b.Kind != Dynamic {
		return 0
	}
	return b.InvMass
}

// Config is how a world's physics behaves. The game sets it once; physics
// knows nothing about seconds, so everything is per tick.
type Config struct {
	Gravity     Fixed // downward acceleration, metres per tick² (9.81 m/s² at 30 Hz: 714 raw)
	MaxSpeed    Fixed // the external speed cap, metres per tick: nothing goes faster; 0: none
	Damping     Fixed // share of every dynamic body's speed lost per tick; 0: none
	BounceSpeed Fixed // impacts slower than this, in metres per tick, don't bounce
	Iterations  int   // solver passes over the contacts: more, less jitter in crowds, more cost
	Slop        Fixed // overlap between bodies left alone, against jitter
	Correction  Fixed // share of the overlap beyond Slop pushed out per tick (One: all of it)
	CellSize    Fixed // side of the broadphase's grid cells; must be above 0
}

// StaticWorld is the part of the world that never moves, as physics sees it:
// the map's walls and its ground. The game provides it (sim's Level).
type StaticWorld interface {
	// SolidsNear appends to into the solid boxes that could touch area and
	// returns the result. It may add boxes that don't touch area, but it must
	// never leave out one that does: that box would become a hole.
	SolidsNear(area Box, into []Box) []Box

	// GroundAt returns the height of the ground under the point (x, y), and
	// false where there is none: a hole, or outside the map.
	GroundAt(x, y Fixed) (Fixed, bool)
}

// NoBody is Contact.B when body A hit the static world.
const NoBody = -1

// Contact is two bodies touching, or about to touch this step; or body A
// hitting the static world.
type Contact struct {
	A, B    int   // body indices; B is NoBody when A hit the static world
	Normal  Dir3  // the way A is pushed: from B towards A
	Depth   Fixed // how far they overlapped when found; negative: the gap left between them
	Impulse Fixed // the push that kept them apart, or that the world took: kg·m per tick

	bounce Fixed // the speed restitution asks them to part at
}

// PairFilter tells whether bodies a and b (their indices) may collide, once
// their layers agree. The game plugs in its own rules here, like the ghost
// rule. It must be symmetric: filter(a, b) == filter(b, a). A nil filter lets
// every pair collide.
type PairFilter func(a, b int) bool
