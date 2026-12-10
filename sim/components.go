package sim

import "exodust/server/physics"

// The components: flat data about one aspect of an entity, numbers only, no
// pointers or strings. An entity has only the components its prefab gives it,
// each kept in that component's own array (entity.go). The systems that read
// and write them are plain functions (move.go). Design: ../ARCHITECTURE.md,
// section 4.
//
// Each aspect has its own switches (gravity, active, visible): there is no
// "physics off" (Sergio, 2026-12-04).

// Transform is where an entity is and where it faces. Every entity has one.
type Transform struct {
	Pos     physics.Vec3  // its origin: on the floor, under its middle
	Heading physics.Angle // where it faces, like a compass: 0 north, a quarter turn east
}

// Body is how an entity moves.
type Body struct {
	Mode    physics.BodyKind // Static (never moves), Kinematic (moves as told, pushes) or Dynamic (falls, gets pushed)
	Vel     physics.Vec3     // metres per tick
	InvMass physics.Fixed    // 1/kg: how much a push changes its speed (Dynamic bodies)
	Gravity bool             // switch: gravity pulls it
}

// Layer is a set of collision layers, one bit each (../ARCHITECTURE.md,
// section 6). A Collider is on one layer and collides with the layers in
// its mask.
type Layer uint32

const (
	LayerWorld      Layer = 1 << iota // the map's walls: in every mask, always
	LayerCharacter                    // bodies players drive
	LayerNPC                          // bodies brains drive (plan step 7)
	LayerProp                         // things nobody drives
	LayerProjectile                   // physics M6
	LayerZone                         // areas that detect who is inside
)

// layerNames are the layers' names in design data (exodustWeb's
// PrefabRules.Layers), in the order of their bits.
var layerNames = [...]string{"world", "character", "npc", "prop", "projectile", "zone"}

// layerNamed returns the layer design data calls name.
func layerNamed(name string) (Layer, bool) {
	for i, n := range layerNames {
		if n == name {
			return Layer(1) << i, true
		}
	}
	return 0, false
}

// Collider is the space an entity fills, what it collides with, and its
// material.
type Collider struct {
	Shape       physics.Shape // a capsule or a box, measured from the entity's origin
	Layer       Layer         // the one layer it is on
	Mask        Layer         // the layers it collides with; spawning adds LayerWorld, whatever the prefab says
	Friction    physics.Fixed // μ against other bodies; the walls and the ground have none
	Restitution physics.Fixed // how much a bounce gives back, from 0 to One
	Active      bool          // switch: off, it collides with nothing (it keeps its shape)
	Zone        bool          // switch: it detects overlaps without pushing
}

// Control is who drives an entity, and what they ask for.
//
// A key has two sides, and systems pick the one they need:
//   - Held: the key is down right now. A state, for things that last
//     (walking, blocking): they act every tick until the key is released.
//   - LastPress: the tick the key last went down, kept until a system uses
//     it (see buffer.go). An event, for things that happen once per press
//     (attacking, jumping): holding the key down does not repeat them.
type Control struct {
	Player    PlayerID      // who drives it; 0: no player, so a brain may (Input.Entity)
	Held      Keys          // keys held now: forward, back, left, right, relative to Yaw
	Yaw       physics.Angle // where its driver looks (the camera's heading): "forward" points there
	LastPress [8]int64      // per key bit (KeyForward is 0): tick of its last unused press; 0 = none

	// DisconnectedAt is the tick its player's last tab closed; 0 = connected.
	// A disconnected Character stays in the world, still and vulnerable, for
	// ReconnectTicks: if the player comes back in time, they take it over
	// right where it is. Leaving mid-fight must not save anyone.
	DisconnectedAt int64
}

// Visual says whether clients draw the entity. What they draw it as, its
// prefab's model name (Prefab.Model), stays on the prefab: the tick never
// reads it.
type Visual struct {
	Visible bool // switch: off, snapshots leave the entity out
}

// Mover is how an entity walks under its own power: the settings of the
// character controller (physics M4), how fast it turns to face where it
// walks, how it jumps (physics M2, jump.go), and whether it stood on
// something at the end of the last tick, or is in the middle of a jump.
type Mover struct {
	Walk     physics.Walker // top speed, acceleration, deceleration, air control
	TurnRate physics.Angle  // the most its heading turns in one tick
	Jump     Jump           // how it jumps; a Height of 0: it can't
	Grounded bool           // it stood on the ground, or on something, last tick
	Jumping  bool           // it jumped and hasn't landed yet: no control until it does
}

// Jump is how a Mover jumps: Sergio's committed jump (2026-12-10). The numbers
// are the prefab's: they differ by the kind of character.
type Jump struct {
	Height physics.Fixed // how high it jumps, before the die
	Spread physics.Fixed // the die makes the height up to this share more or less (One: 100 %)
	Tilt   physics.Angle // the die tilts the jump up to this far from straight up, any way round
	AirAim physics.Angle // in a jump, the aim turns at most this far from the body, either way; HalfTurn: no limit
}
