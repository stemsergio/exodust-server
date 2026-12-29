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
	Player PlayerID // who drives it; 0: no player, so a brain may (Input.Entity)
	Held   Keys     // keys held now: forward, back, left, right, relative to Yaw

	// Faction is its player's run's faction (since 2026-12-28, prepared: factions come later, chosen
	// once the main story ends, Sergio); 0: none. Loot reads it (loot.go): a player's lost gold is
	// closed to its faction, and the smaller faction online gets a bonus.
	Faction uint8

	// Yaw is where its driver looks (the camera's heading; a phone's stick):
	// "forward" points there, and on the ground the body turns to face it.
	// It is the driver's request, as the last input said, and only inputs
	// change it: rules that limit the aim (in the air, jump.go) work out the
	// aim from it and leave it as it is. Until 2026-12-11 the air's limit
	// was written back here, and a driver whose yaw didn't change never sent
	// it again, so after a jump a phone walked askew (known bug 1). A new
	// entity starts looking the way it faces (entity.go).
	Yaw physics.Angle

	LastPress [keyBits]int64 // per key bit (KeyForward is 0): tick of its last unused press; 0 = none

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

// Interactable is something a driven body can interact with by pressing E
// (since 2026-12-28, plan step 22, events.go): a door, a chest, a lever. What
// players read for it, its prompt ("Open"), stays on the prefab
// (Prefab.Prompt), as the model does: the tick never reads it.
type Interactable struct {
	Reach   physics.Fixed // how far from its origin a body's origin may be, in metres
	Enabled bool          // switch: off, nothing can interact with it (a locked door)
}

// Mover is how an entity walks under its own power: the settings of the
// character controller (physics M4), how fast it turns to face where its
// driver looks, how it jumps (physics M2, jump.go), and whether it stood on
// something at the end of the last tick, or is in the air.
type Mover struct {
	Walk     physics.Walker // top speed, acceleration, deceleration; its air control is unused (move.go)
	TurnRate physics.Angle  // the most its heading turns in one tick
	Jump     Jump           // how it jumps; a Height of 0: it can't
	Landing  Landing        // how it takes its next jump after landing, and its brace
	Grounded bool           // it stood on the ground, or on something, last tick
	Airborne bool           // it jumped or fell, and hasn't landed yet: no control until it does
	LandedAt int64          // the tick it last landed; 0: not since it spawned
	Braking  bool           // this tick it braced on the ground while still sliding (over 0.5 m/s): clients draw marks
}

// LandingStyle is how a Mover takes its next jump after landing (known bug
// 21, 2026-12-11: a jump pressed in the air fired on the landing tick, so the
// ground never slowed the body and its legs never steered it). Both are built
// for Sergio to test; he may keep one.
type LandingStyle uint8

const (
	// LandingClassic (Claude's proposal): after landing it stands on the
	// ground for Landing.Time before it can jump again; its legs and the
	// ground work as ever meanwhile. A press waits in the buffer.
	LandingClassic LandingStyle = iota + 1
	// LandingDynamic (Sergio's): no wait. A jump soon after landing first
	// gets, at once, what the legs and the ground would have done in
	// Landing.Grip on the ground, toward the keys held (braking with none).
	// Bracing (KeyBrace) plants the feet: no walking or jumping, and the
	// ground takes Landing.Brace of speed per tick, to stop a throw fast.
	LandingDynamic
)

// Landing is how a Mover lands: the prefab's numbers, in ticks.
type Landing struct {
	Style LandingStyle
	Time  int64         // Classic: ticks on the ground after landing before the next jump
	Grip  int64         // Dynamic: ticks of legs and ground a jump right after landing gets at once
	Brace physics.Fixed // Dynamic: speed the ground takes per tick while braced, metres per tick; 0: it can't brace
}

// Jump is how a Mover jumps: Sergio's committed jump (2026-12-10). The numbers
// are the prefab's: they differ by the kind of character.
type Jump struct {
	Height physics.Fixed // how high it jumps, before the die
	Spread physics.Fixed // the die makes the height up to this share more or less (One: 100 %)
	Tilt   physics.Angle // the die tilts the jump up to this far from straight up, any way round
	AirAim physics.Angle // in the air (a jump or a fall), the aim turns at most this far from the body, either way; HalfTurn: no limit
	Buffer int64         // ticks a press of Space waits to be used, its own tick included (buffer.go); 0 counts as 1
}
