package sim

import (
	"slices"
	"strings"

	"exodust/server/physics"
)

// Prefabs: templates for entities (../ARCHITECTURE.md, section 5).
//
// Since plan step 6 (2026-12-05) prefabs are made in exodustWeb's prefab
// editor, and maps place entities made from them; spec.go checks that design
// data and turns it into the types below. The first two prefabs stay here,
// built in, for when the server plays without exodustWeb (DefaultContent).
// exodustWeb seeds the same two (Data/DbInitializer.cs; keep them alike), and
// a guard for brains to drive (plan step 7).

// PrefabID names a prefab: its place in Content.Prefabs, counting from 1.
// 0 is no prefab.
type PrefabID uint16

// Prefab is a template: the components its entities start with, and their
// starting values. Prefabs are data that never change while an instance
// runs, so unlike components they may hold strings and pointers.
type Prefab struct {
	Name  string // what designers and maps call it, e.g. "character"
	Model string // what clients draw it as, by name ("keshin-chibi"), never a file; "" without a Visual

	// The components its entities get, with their starting values; nil: they
	// don't get that component. Every entity also gets a Transform, set where
	// it spawns.
	Body     *Body
	Collider *Collider // nil too when it collides as several boxes: only a piece can
	Control  *Control  // a player or a brain drives it
	Visual   *Visual
	Mover    *Mover // it walks under its own power

	// Interactable (since 2026-12-28): E reaches it; Prompt is what players
	// read for it ("Open"), sent to clients in the welcome, never read by the
	// tick. Scripts are the ones its entities have unless a map gives one its
	// own (scripts.go): indices into Content.Scripts.
	Interactable *Interactable
	Prompt       string
	Scripts      []int32

	// Since 2026-12-28 (plan step 22, parts 5 and 7): the stats its entities start with (nil:
	// none: it can't be hurt), and its loot table (nil: it leaves nothing).
	Stats *Stats
	Loot  *LootTable

	// As a piece (pieces.go): whether it may be one, its boxes facing south
	// (none without a collider), and whether they block (its collider is
	// active). onlyPiece: its collider is several boxes, which no entity can
	// have, so it can only be a piece.
	Piece      bool
	PieceBoxes []physics.Box
	PieceSolid bool
	onlyPiece  bool
}

// Content is what an instance plays: the map and the prefabs its entities are
// made from. It never changes while the instance runs, so it lives outside
// State and every tick only reads it. NewContent (spec.go) builds it from
// design data, checked.
type Content struct {
	Level   *Level
	Prefabs []Prefab // PrefabID 1 is Prefabs[0]; in the order of their names

	Character PrefabID    // the prefab players spawn as (PlayerPrefab)
	Spawns    []Spawn     // where players appear, taking turns; never empty
	Placed    []Placement // the entities the world starts with
	Pieces    []Piece     // the map's pieces, for the clients to draw (pieces.go)
	Areas     []Area      // the map's areas (areas.go): their events since 2026-12-28 (events.go)

	// MapID is exodustWeb's id of the map played (0: the built-in Z): a
	// travel to it is a teleport (scripts.go). Scripts are every script of
	// the map and its prefabs; areas, placements and prefabs name theirs by
	// index (since 2026-12-28, plan step 22).
	MapID   int64
	Scripts []Script

	// The game maker's stats, effects and items (since 2026-12-28, plan step 22), each sorted by
	// name; the statuses effects give; the stats the code knows; the status "stunned" (its index
	// plus 1; 0: none); and the built-in prefab of a bag on the ground (0: none, a game without HP).
	Stats    []StatDef
	Effects  []EffectDef
	Items    []ItemDef
	Statuses []string
	engine   engineStats
	stunned  uint8
	lootBag  PrefabID

	// static is what physics moves bodies against: the level, and the boxes
	// of the pieces, baked in once by NewContent (pieces.go). areaCells
	// finds the areas over a point (areas.go).
	static    *staticWorld
	areaCells areaIndex
}

// Spawn is a point where players appear, and the way they face there.
type Spawn struct {
	Pos     physics.Vec3
	Heading physics.Angle
}

// Placement is an entity a map puts in the world when it starts, and the
// switches it changes of its prefab.
type Placement struct {
	Prefab  PrefabID
	Pos     physics.Vec3
	Heading physics.Angle

	Visible      Override // Visual.Visible
	Active       Override // Collider.Active
	Gravity      Override // Body.Gravity
	Interactable Override // Interactable.Enabled (since 2026-12-28)

	// Its own scripts (since 2026-12-28): when OwnScripts, these replace its
	// prefab's, none included. Indices into Content.Scripts.
	OwnScripts bool
	Scripts    []int32
}

// Override is what a placed entity says about one of its prefab's switches.
type Override uint8

const (
	AsPrefab Override = iota // the prefab's value
	On
	Off
)

// apply sets the switch at v as o says.
func (o Override) apply(v *bool) {
	switch o {
	case On:
		*v = true
	case Off:
		*v = false
	}
}

// Prefab returns prefab id, which must be one of c's: from 1 to len(c.Prefabs).
func (c *Content) Prefab(id PrefabID) *Prefab { return &c.Prefabs[id-1] }

// PrefabNamed returns the id of the prefab called name, and false if c has
// none: the server finds a character's species with it (since 2026-12-28).
// The prefabs are sorted by name, so it is a binary search.
func (c *Content) PrefabNamed(name string) (PrefabID, bool) {
	i, found := slices.BinarySearchFunc(c.Prefabs, name, func(p Prefab, n string) int { return strings.Compare(p.Name, n) })
	if !found {
		return 0, false
	}
	return PrefabID(i + 1), true
}

// Fits reports whether a body of prefab p, facing heading, can stand at pos
// without being inside anything solid of the static world: the server asks
// before putting a Character back where it was saved (2026-12-28), since the
// map may have been edited since. Touching a floor or a wall is fitting. A
// prefab without a collider fits anywhere inside the map. It only reads.
func (c *Content) Fits(p PrefabID, pos physics.Vec3, heading physics.Angle) bool {
	b := c.Level.bounds
	if pos.X < physics.FromMM(b.WestMM) || pos.X > physics.FromMM(b.EastMM) ||
		pos.Y < physics.FromMM(b.SouthMM) || pos.Y > physics.FromMM(b.NorthMM) ||
		pos.Z < physics.FromMM(-edgeFloorMM) || pos.Z >= physics.FromMM(maxPlacedZMM) {
		return false
	}
	pf := c.Prefab(p)
	if pf.Collider == nil {
		return true
	}
	box := facing(pf.Collider.Shape, heading).Bounds().Offset(pos)
	for _, s := range c.static.SolidsNear(box, nil) {
		if s.Overlaps(box) {
			return false
		}
	}
	return true
}

// The built-in prefabs' ids in builtinContent: sorted by name, "character"
// comes first.
const (
	characterPrefab   PrefabID = 1
	gardenChairPrefab PrefabID = 2
)

// DefaultContent is what the server plays when exodustWeb has no map for it
// or can't be reached: the built-in Z, players as keshin-chibi Characters
// appearing in the middle of its cells, and a garden chair in the middle of
// its south-east cell.
func DefaultContent() *Content { return builtinContent(DefaultLevel(), zSpawns) }

// builtinContent plays level lv with the built-in prefabs, players appearing
// at spawns, and one garden chair at the last spawn point, facing south. The
// data is this package's own, so an error is a bug here, not bad input: it
// panics.
func builtinContent(lv *Level, spawns []SpawnSpec) *Content {
	c, err := NewContent(ContentSpec{Level: lv, Prefabs: builtinPrefabs(), Spawns: spawns})
	if err != nil {
		panic(err)
	}
	c.Placed = append(c.Placed, Placement{Prefab: gardenChairPrefab, Pos: c.Spawns[len(c.Spawns)-1].Pos, Heading: southFacing})
	return c
}

// builtinPrefabs returns the built-in prefabs, as designed. Their shapes come
// from the models' sizes (measured from the .glb files on 2026-12-04), facing
// south as the models do.
func builtinPrefabs() []PrefabSpec {
	return []PrefabSpec{
		// What players drive. A 60 kg dynamic body: it falls, stands on the
		// ground, and pushes and gets pushed by mass.
		{
			Name: PlayerPrefab,
			Body: &BodySpec{Mode: "dynamic", MassG: 60_000, Gravity: true},
			Collider: &ColliderSpec{
				// keshin-chibi.glb is 0.50 x 0.41 x 0.52 m: a capsule around it,
				// round, so it slides off other Characters. Against walls it
				// collides as its square footprint (physics.Space.Step).
				Shape:        "capsule",
				RadiusMM:     251,
				HeightMM:     522,
				Layer:        "character",
				CollidesWith: []string{"character", "npc", "prop", "projectile", "zone"},
				// No friction: walking is the controller's job (physics M4),
				// not the floor's (PHYSICS.md 2.6).
				Active: true,
			},
			Control: true,
			Visual:  &VisualSpec{Model: "keshin-chibi", Visible: true},
			Mover: &MoverSpec{
				SpeedMM:         2_000,   // 2 m/s
				AccelMM:         15_000,  // full speed in 4 ticks (0.13 s)
				DecelMM:         20_000,  // stopped in 3 ticks (0.1 s); a knockback lasts longer
				AirControlMilli: 300,     // 30 % of that push in the air: unused since every fall is committed (2026-12-11)
				TurnMilliDeg:    720_000, // 720° per second: a half turn in 0.25 s
				// The committed jump (plan step 12; Claude's defaults, 2026-12-10):
				// 1 m, give or take 5 %, tilted up to 5°; in the air the aim
				// turns up to 60° from the body either way.
				JumpHeightMM:     1_000,
				JumpSpreadMilli:  50,
				JumpTiltMilliDeg: 5_000,
				AirAimMilliDeg:   60_000,
				// The landing (known bug 21; Claude's defaults, 2026-12-11, for
				// Sergio to test both styles): Dynamic, which Claude
				// recommended; a classic landing of 0.1 s, a dynamic grip of
				// 0.2 s, braced braking of 60 m/s² (2 m/s a tick), and a press
				// of Space waiting 0.2 s, as the input buffer always did.
				JumpBufferMilli:  200,
				Landing:          "dynamic",
				LandingTimeMilli: 100,
				LandingGripMilli: 200,
				BraceDecelMM:     60_000,
			},
		},
		// A prop: the garden chair, what the game drew for players until 2026-12-04.
		{
			Name: "garden-chair",
			Body: &BodySpec{Mode: "static"},
			Collider: &ColliderSpec{
				// garden-chair.glb, facing south: 0.58 x 0.60 x 0.99 m. Its
				// backrest leans back, so it reaches further north (363 mm)
				// than south (240 mm).
				Shape:         "box",
				WestMM:        -288,
				EastMM:        288,
				SouthMM:       -240,
				NorthMM:       363,
				BottomMM:      0,
				TopMM:         992,
				Layer:         "prop",
				CollidesWith:  []string{"character", "npc", "prop", "projectile"},
				FrictionMilli: 500, // wood: 0.5
				Active:        true,
			},
			Visual: &VisualSpec{Model: "garden-chair", Visible: true},
		},
	}
}
