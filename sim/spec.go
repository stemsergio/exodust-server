package sim

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"exodust/server/physics"
)

// Design data: prefabs and maps as exodustWeb's game maker makes them, and
// how NewContent checks them and turns them into the Content an instance
// plays (../ARCHITECTURE.md, section 5; plan step 6, 2026-12-05).
//
// The units are the designers' (metres, kilograms, seconds, degrees), kept as
// whole thousandths so that nothing here is ever a float: millimetres, grams,
// millimetres per second, thousandths of a degree. exodustWeb writes numbers
// with at most three decimals; cmd/server reads them into these integers
// exactly (content.go). Turning them into per-tick fixed-point values happens
// here, once, because only sim knows the tick rate.
//
// Data from outside is checked like any other input: every limit below has a
// twin in exodustWeb (Models/PrefabRules.cs and MapRules.cs), and this side
// never trusts that side to have checked.

// PlayerPrefab is the name of the prefab players spawn as (Claude's default,
// 2026-12-05). It must have a Control: players drive it.
const PlayerPrefab = "character"

// The limits of design data.
const (
	MaxPrefabs = 1024                  // in one Content
	MaxSpawns  = MaxPlayersPerInstance // spawn points per map: one per player at most
	MaxPlaced  = 10_000                // entities one map places

	maxNameLength = 64

	minMassG, maxMassG       = 100, 1_000_000 // 0.1 kg to a tonne
	minRadiusMM, maxRadiusMM = 10, 10_000
	maxHeightMM              = 100_000
	maxReachMM               = 100_000 // how far a box reaches from its entity's origin
	maxFrictionMilli         = 2_000
	maxRestitutionMilli      = 1_000
	minSpeedMM, maxSpeedMM   = 10, 40_000       // 1 cm/s to 40 m/s, physicsConfig's cap
	minAccelMM, maxAccelMM   = 100, 1_000_000   // 0.1 to 1 000 m/s²
	maxTurnMilliDeg          = 3_600_000        // 3 600°/s: 120° per tick, well below half a turn
	fullTurnMilliDeg         = 360_000          // a heading goes from 0 up to this
	halfTurnMilliDeg         = 180_000          // the aim in the air: 180° is no limit
	maxJumpHeightMM          = 20_000           // 20 m: above it, the speed cap would cut the jump short
	maxJumpSpreadMilli       = 500              // the die makes a jump at most half again, or half as high
	maxJumpTiltMilliDeg      = 45_000           // the die tilts a jump at most 45° from straight up
	maxJumpBufferMilli       = 500              // a press of Space waits at most half a second
	maxLandingMilli          = 1_000            // a classic landing, or a dynamic grip, lasts at most a second
	maxPlacedZMM             = edgeCeilMM       // above it, the world edge removes things
	maxCoordinateMM          = MaxSideMM        // no map point is further than this from the origin
	southFacing              = physics.HalfTurn // how prefabs are made, as their models are
	quarterTurnBits          = 30               // an Angle's top two bits count quarter turns
	halfQuarterTurn          = physics.QuarterTurn / 2
)

// PrefabSpec is a prefab as designed: exodustWeb's PrefabDocument. A nil
// component (or a false Control) is one its entities don't get.
type PrefabSpec struct {
	Name     string
	Body     *BodySpec
	Collider *ColliderSpec
	Control  bool // a player or a brain drives its entities
	Visual   *VisualSpec
	Mover    *MoverSpec

	// Since 2026-12-28 (plan step 22): E reaches its entities, and the
	// scripts they have unless a map gives one its own (scripts.go); its
	// stats' bases, in thousandths, by stat name (stats.go); its loot table
	// (loot.go).
	Interactable *InteractableSpec
	Scripts      []ScriptSpec
	Stats        map[string]int64
	Loot         *LootSpec
}

// InteractableSpec is how E reaches a prefab's entities: what players read
// ("Open", "Enter": 1 to 32 characters) and how far, origin to origin (0: the
// default, 2 m).
type InteractableSpec struct {
	Prompt  string
	ReachMM int64
	Enabled bool
}

// maxPromptLength and maxInteractMM: the limits of an InteractableSpec
// (exodustWeb's PrefabRules has the same ones).
const (
	maxPromptLength = 32
	maxInteractMM   = 20_000
)

// BodySpec is how its entities move.
type BodySpec struct {
	Mode    string // "static", "kinematic" or "dynamic"
	MassG   int64  // grams; dynamic bodies only
	Gravity bool
}

// ColliderSpec is the space its entities fill, measured from the entity's
// origin with the entity facing south, and what they collide with.
type ColliderSpec struct {
	Shape string // "capsule", "box", or "boxes" (several boxes: pieces only, pieces.go)

	RadiusMM, HeightMM int64 // a capsule

	// A box: how far it reaches from the origin, each way.
	WestMM, EastMM, SouthMM, NorthMM, BottomMM, TopMM int64

	// "boxes": 1 to maxPieceBoxes of them (exodustWeb takes them from the
	// prefab's model: the boxes named UBX_, or the box around it).
	Boxes []BoxSpec

	Layer            string   // the one layer it is on: "world", "character", "npc", "prop", "projectile" or "zone"
	CollidesWith     []string // the layers it collides with; "world" is added whatever this says
	FrictionMilli    int64
	RestitutionMilli int64
	Active, Zone     bool
}

// BoxSpec is one box of a collider, measured from the origin with the entity
// facing south: how far it reaches each way.
type BoxSpec struct {
	WestMM, EastMM, SouthMM, NorthMM, BottomMM, TopMM int64
}

// VisualSpec is how clients draw its entities.
type VisualSpec struct {
	Model   string // what they draw them as, by name; each client picks the file
	Visible bool
}

// MoverSpec is how its entities walk under their own power.
type MoverSpec struct {
	SpeedMM         int64 // top speed, mm per second
	AccelMM         int64 // speeding up, mm per second²
	DecelMM         int64 // stopping on the ground, mm per second²
	AirControlMilli int64 // thousandths of that push kept in the air; unused since 2026-12-11 (every fall is committed, move.go)
	TurnMilliDeg    int64 // turning to face where it walks, thousandths of a degree per second

	// The jump (jump.go; since plan step 12, 2026-12-10). A height of 0: it
	// can't jump.
	JumpHeightMM     int64 // how high, before the die
	JumpSpreadMilli  int64 // thousandths of the height the die adds or takes, at most
	JumpTiltMilliDeg int64 // the die tilts the jump up to this, thousandths of a degree
	AirAimMilliDeg   int64 // in a jump, the aim turns at most this far from the body, each way; 180 000: no limit
	JumpBufferMilli  int64 // ms a press of Space waits to be used (since 2026-12-11); 0: only on its own tick

	// The landing (since 2026-12-11, known bug 21; both styles for Sergio to
	// test, components.go): "classic" or "dynamic" ("": dynamic), and their
	// numbers.
	Landing          string
	LandingTimeMilli int64 // classic: ms on the ground after landing before the next jump
	LandingGripMilli int64 // dynamic: ms of legs and ground a jump right after landing gets at once
	BraceDecelMM     int64 // dynamic: mm/s² the ground takes while braced (Ctrl); 0: it can't brace
}

// SpawnSpec is a point where players appear: a position on the floor and the
// heading they face, like a compass.
type SpawnSpec struct {
	XMM, YMM, ZMM   int64
	HeadingMilliDeg int64
}

// PlacementSpec is an entity a map puts in the world when it starts.
type PlacementSpec struct {
	Prefab          string // a prefab's name
	XMM, YMM, ZMM   int64
	HeadingMilliDeg int64

	// Overrides of its prefab's switches; nil: as the prefab says. One for a
	// component the prefab doesn't have changes nothing.
	Visible, Active, Gravity *bool
	Interactable             *bool // since 2026-12-28

	// Its own scripts (since 2026-12-28): with HasScripts, these replace its
	// prefab's (an empty list: none at all).
	HasScripts bool
	Scripts    []ScriptSpec
}

// PieceSpec is a piece a map places (pieces.go): a prefab that can be one,
// where, and facing a quarter turn.
type PieceSpec struct {
	Prefab          string // a prefab's name
	XMM, YMM, ZMM   int64
	HeadingMilliDeg int64 // 0, 90 000, 180 000 or 270 000: boxes only turn by quarter turns

	// Overrides of its prefab's switches, as for placed entities; a piece has
	// no gravity to switch.
	Visible, Active *bool
}

// ContentSpec is everything an instance plays, as designed: the level (the
// built map's solids, already checked), the prefabs (every one the map uses,
// the players' included), the spawn points, the placed entities, the pieces
// and the areas (areas.go).
//
// Every position is a point of the world, its z included: the built map
// gives heights as they are (since 2026-12-15; until then a z counted from
// the floor under it, which the map's grid gave).
type ContentSpec struct {
	Level   *Level
	Prefabs []PrefabSpec
	Spawns  []SpawnSpec // at least one: exodustWeb's builder puts one in the middle of every floor cell of a map that has none
	Placed  []PlacementSpec
	Pieces  []PieceSpec
	Areas   []AreaSpec
	MapID   int64 // exodustWeb's id of this map (0: the built-in Z): a travel to it is a teleport

	// The game maker's stats, effects and items (since 2026-12-28, plan step 22).
	Stats   []StatSpec
	Effects []EffectSpec
	Items   []ItemSpec
}

// NewContent checks spec and builds the Content it describes. Anything wrong
// gives an error that says where, never a half-built Content. The prefabs get
// their PrefabIDs in the order of their names, so the same spec always gives
// the same ids.
func NewContent(spec ContentSpec) (*Content, error) {
	lv := spec.Level
	if lv == nil {
		return nil, errors.New("there is no level")
	}
	if len(spec.Prefabs) > MaxPrefabs {
		return nil, fmt.Errorf("%d prefabs; at most %d", len(spec.Prefabs), MaxPrefabs)
	}
	specs := slices.Clone(spec.Prefabs)
	// A game whose stats have HP has deaths, and a death can leave gold on the ground: a bag,
	// the built-in prefab loot-bag (since 2026-12-28, loot.go), unless the game maker made its own.
	hasHP := slices.ContainsFunc(spec.Stats, func(s StatSpec) bool { return s.Name == "hp" })
	if hasHP && !slices.ContainsFunc(specs, func(p PrefabSpec) bool { return p.Name == lootBagPrefab }) {
		specs = append(specs, PrefabSpec{
			Name:         lootBagPrefab,
			Visual:       &VisualSpec{Model: lootBagPrefab, Visible: true},
			Interactable: &InteractableSpec{Prompt: "Loot", Enabled: true},
		})
	}
	slices.SortFunc(specs, func(a, b PrefabSpec) int { return strings.Compare(a.Name, b.Name) })

	c := &Content{Level: lv, Prefabs: make([]Prefab, 0, len(specs)), MapID: spec.MapID}
	// The game maker's lists first: prefabs, effects and scripts name them.
	if err := c.addStats(spec.Stats); err != nil {
		return nil, err
	}
	if err := c.addEffects(spec.Effects); err != nil {
		return nil, err
	}
	if err := c.addItems(spec.Items); err != nil {
		return nil, err
	}
	ids := make(map[string]PrefabID, len(specs)) // only looked up, never walked
	for i, ps := range specs {
		if _, taken := ids[ps.Name]; taken {
			return nil, fmt.Errorf("two prefabs are called %q", ps.Name)
		}
		p, err := ps.build()
		if err != nil {
			return nil, fmt.Errorf("prefab %q: %w", ps.Name, err)
		}
		c.Prefabs = append(c.Prefabs, p)
		ids[ps.Name] = PrefabID(i + 1)
	}

	// Each prefab's stats and loot table (since 2026-12-28), now that the lists are known.
	for i, ps := range specs {
		p := &c.Prefabs[i]
		if hasHP || len(ps.Stats) > 0 {
			stats, err := c.prefabStats(ps.Name, ps.Stats, ps.Control, p.Body)
			if err != nil {
				return nil, err
			}
			p.Stats = stats
		}
		loot, err := c.lootTable(ps.Name, ps.Loot)
		if err != nil {
			return nil, err
		}
		p.Loot = loot
	}
	if id, ok := ids[lootBagPrefab]; ok && hasHP {
		c.lootBag = id
	}

	player, ok := ids[PlayerPrefab]
	if !ok {
		return nil, fmt.Errorf("there is no prefab %q, which players spawn as", PlayerPrefab)
	}
	if c.Prefab(player).Control == nil {
		return nil, fmt.Errorf("prefab %q has no Control, so players couldn't drive it", PlayerPrefab)
	}
	c.Character = player

	if err := c.addSpawns(spec.Spawns); err != nil {
		return nil, err
	}
	if err := c.addPlaced(spec.Placed, ids); err != nil {
		return nil, err
	}
	if err := c.addPieces(spec.Pieces, ids); err != nil {
		return nil, err
	}
	if err := c.addAreas(spec.Areas); err != nil {
		return nil, err
	}
	// Scripts last (since 2026-12-28): a travel to this map arrives in one of
	// its areas, which must be known by then. In the prefabs' order, then the
	// placements', then the areas'.
	for i, ps := range specs {
		scripts, err := c.compileScripts(fmt.Sprintf("prefab %q", ps.Name), ps.Scripts, false)
		if err != nil {
			return nil, err
		}
		c.Prefabs[i].Scripts = scripts
	}
	for i, ps := range spec.Placed {
		if !ps.HasScripts {
			continue
		}
		scripts, err := c.compileScripts(fmt.Sprintf("entity %d (%s)", i+1, ps.Prefab), ps.Scripts, false)
		if err != nil {
			return nil, err
		}
		c.Placed[i].OwnScripts, c.Placed[i].Scripts = true, scripts
	}
	for i, as := range spec.Areas {
		scripts, err := c.compileScripts(fmt.Sprintf("area %d (%s)", i+1, as.Name), as.Scripts, true)
		if err != nil {
			return nil, err
		}
		c.Areas[i].Scripts = scripts
	}
	return c, nil
}

// addSpawns checks the spawn points and keeps them: at least one, inside the
// map.
func (c *Content) addSpawns(spawns []SpawnSpec) error {
	if len(spawns) == 0 {
		return errors.New("there is no spawn point: players would have nowhere to appear")
	}
	if len(spawns) > MaxSpawns {
		return fmt.Errorf("%d spawn points; at most %d", len(spawns), MaxSpawns)
	}
	for i, sp := range spawns {
		what := fmt.Sprintf("spawn point %d", i+1)
		heading, err := headingOf(sp.HeadingMilliDeg)
		if err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}
		pos, err := c.placedAt(what, sp.XMM, sp.YMM, sp.ZMM)
		if err != nil {
			return err
		}
		c.Spawns = append(c.Spawns, Spawn{Pos: pos, Heading: heading})
	}
	return nil
}

// addPlaced checks the placed entities and keeps them. ids finds a prefab by
// its name.
func (c *Content) addPlaced(placed []PlacementSpec, ids map[string]PrefabID) error {
	if len(placed) > MaxPlaced {
		return fmt.Errorf("%d placed entities; at most %d", len(placed), MaxPlaced)
	}
	for i, ps := range placed {
		id, ok := ids[ps.Prefab]
		if !ok {
			return fmt.Errorf("entity %d: there is no prefab %q", i+1, ps.Prefab)
		}
		what := fmt.Sprintf("entity %d (%s)", i+1, ps.Prefab)
		if c.Prefab(id).onlyPiece {
			return fmt.Errorf("%s: its prefab collides as several boxes, which only a piece can do; place it among the map's pieces", what)
		}
		pos, err := c.placedAt(what, ps.XMM, ps.YMM, ps.ZMM)
		if err != nil {
			return err
		}
		heading, err := headingOf(ps.HeadingMilliDeg)
		if err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}
		c.Placed = append(c.Placed, Placement{
			Prefab:       id,
			Pos:          pos,
			Heading:      heading,
			Visible:      overrideOf(ps.Visible),
			Active:       overrideOf(ps.Active),
			Gravity:      overrideOf(ps.Gravity),
			Interactable: overrideOf(ps.Interactable),
		})
	}
	return nil
}

// placedAt checks where the map puts something (what, for the error): inside
// the map's bounds, edges included, and from the world edge's floor up to
// below its ceiling, where the world edge would remove it (rules.go). It
// returns that point.
func (c *Content) placedAt(what string, xMM, yMM, zMM int64) (physics.Vec3, error) {
	b := c.Level.bounds
	if xMM < b.WestMM || xMM > b.EastMM || yMM < b.SouthMM || yMM > b.NorthMM {
		return physics.Vec3{}, fmt.Errorf("%s is outside the map", what)
	}
	if zMM < -edgeFloorMM || zMM >= maxPlacedZMM {
		return physics.Vec3{}, fmt.Errorf("%s is %d mm high; it must be %d to %d", what, zMM, -edgeFloorMM, maxPlacedZMM-1)
	}
	return physics.Vec3{X: physics.FromMM(xMM), Y: physics.FromMM(yMM), Z: physics.FromMM(zMM)}, nil
}

// build checks a prefab's design and turns it into a Prefab.
func (ps PrefabSpec) build() (Prefab, error) {
	if !isName(ps.Name) {
		return Prefab{}, fmt.Errorf("a name is 1 to %d lower-case letters and digits, in groups joined by single hyphens", maxNameLength)
	}
	p := Prefab{Name: ps.Name}
	if ps.Body != nil {
		b, err := ps.Body.build()
		if err != nil {
			return Prefab{}, fmt.Errorf("body: %w", err)
		}
		p.Body = &b
	}
	if ps.Collider != nil {
		if ps.Body == nil {
			return Prefab{}, errors.New("a Collider needs a Body (a static one, if it never moves)")
		}
		col, boxes, err := ps.Collider.build()
		if err != nil {
			return Prefab{}, fmt.Errorf("collider: %w", err)
		}
		p.PieceBoxes = boxes
		p.PieceSolid = col.Active && !col.Zone
		if ps.Collider.Shape == "boxes" {
			p.onlyPiece = true // no single shape: no entity can collide as it
		} else {
			p.Collider = &col
		}
	}
	if ps.Control {
		p.Control = &Control{}
	}
	if ps.Visual != nil {
		// A model is a name, never a path or a file: each client looks it
		// up in its own list. Nothing but a name gets in.
		if !isName(ps.Visual.Model) {
			return Prefab{}, fmt.Errorf("visual: the model %q is not a name", ps.Visual.Model)
		}
		p.Model = ps.Visual.Model
		p.Visual = &Visual{Visible: ps.Visual.Visible}
	}
	if ps.Mover != nil {
		if ps.Body == nil || !ps.Control {
			return Prefab{}, errors.New("a Mover needs a Body and a Control")
		}
		m, err := ps.Mover.build()
		if err != nil {
			return Prefab{}, fmt.Errorf("mover: %w", err)
		}
		p.Mover = &m
	}
	if it := ps.Interactable; it != nil {
		if n := utf8.RuneCountInString(it.Prompt); n < 1 || n > maxPromptLength || strings.ContainsFunc(it.Prompt, unicode.IsControl) {
			return Prefab{}, fmt.Errorf("interactable: its prompt is 1 to %d characters, on one line", maxPromptLength)
		}
		reach := it.ReachMM
		if reach == 0 {
			reach = interactReachMM
		}
		if reach < 0 || reach > maxInteractMM {
			return Prefab{}, fmt.Errorf("interactable: its reach is 0 to %d mm, not %d", maxInteractMM, it.ReachMM)
		}
		p.Interactable = &Interactable{Reach: physics.FromMM(reach), Enabled: it.Enabled}
		p.Prompt = it.Prompt
	}

	p.Piece = ps.canBePiece()
	if !p.Piece {
		p.PieceBoxes, p.PieceSolid = nil, false
		if p.onlyPiece {
			return Prefab{}, errors.New("a collider of several boxes only fits a piece: no Control or Mover, a static body, the world layer, not a zone")
		}
	}
	return p, nil
}

func (b BodySpec) build() (Body, error) {
	var body Body
	switch b.Mode {
	case "static":
		body.Mode = physics.Static
	case "kinematic":
		body.Mode = physics.Kinematic
	case "dynamic":
		body.Mode = physics.Dynamic
		if b.MassG < minMassG || b.MassG > maxMassG {
			return Body{}, fmt.Errorf("a dynamic body weighs %d to %d g, not %d", minMassG, maxMassG, b.MassG)
		}
		// FromMM of grams is kilograms: 60 000 g -> 60 kg -> 1/60 = 1 092 raw.
		body.InvMass = physics.Div(physics.One, physics.FromMM(b.MassG))
	default:
		return Body{}, fmt.Errorf("there is no mode %q", b.Mode)
	}
	body.Gravity = b.Gravity
	return body, nil
}

// build checks a collider's design and turns it into a Collider, with its
// boxes: the one of a "box", the ones of "boxes", none for a capsule. Several
// boxes make no single shape, so for "boxes" the Collider has none: only a
// piece can collide that way (pieces.go).
func (c ColliderSpec) build() (Collider, []physics.Box, error) {
	var shape physics.Shape
	var boxes []physics.Box
	switch c.Shape {
	case "capsule":
		if c.RadiusMM < minRadiusMM || c.RadiusMM > maxRadiusMM {
			return Collider{}, nil, fmt.Errorf("a capsule's radius is %d to %d mm, not %d", minRadiusMM, maxRadiusMM, c.RadiusMM)
		}
		if c.HeightMM < 2*c.RadiusMM || c.HeightMM > maxHeightMM {
			return Collider{}, nil, fmt.Errorf("a capsule's height is twice its radius to %d mm, not %d", maxHeightMM, c.HeightMM)
		}
		shape = physics.Capsule(physics.FromMM(c.RadiusMM), physics.FromMM(c.HeightMM))
	case "box":
		b, err := BoxSpec{c.WestMM, c.EastMM, c.SouthMM, c.NorthMM, c.BottomMM, c.TopMM}.build()
		if err != nil {
			return Collider{}, nil, err
		}
		shape, boxes = physics.BoxOf(b), []physics.Box{b}
	case "boxes":
		if len(c.Boxes) == 0 || len(c.Boxes) > maxPieceBoxes {
			return Collider{}, nil, fmt.Errorf("a collider of boxes has 1 to %d of them, not %d", maxPieceBoxes, len(c.Boxes))
		}
		for i, bs := range c.Boxes {
			b, err := bs.build()
			if err != nil {
				return Collider{}, nil, fmt.Errorf("box %d: %w", i+1, err)
			}
			boxes = append(boxes, b)
		}
	default:
		return Collider{}, nil, fmt.Errorf("there is no shape %q", c.Shape)
	}

	layer, ok := layerNamed(c.Layer)
	if !ok {
		return Collider{}, nil, fmt.Errorf("there is no layer %q", c.Layer)
	}
	mask := LayerWorld // walls always block, whatever the list says
	for _, name := range c.CollidesWith {
		l, ok := layerNamed(name)
		if !ok {
			return Collider{}, nil, fmt.Errorf("there is no layer %q", name)
		}
		mask |= l
	}
	if c.FrictionMilli < 0 || c.FrictionMilli > maxFrictionMilli {
		return Collider{}, nil, fmt.Errorf("friction is 0 to %d thousandths, not %d", maxFrictionMilli, c.FrictionMilli)
	}
	if c.RestitutionMilli < 0 || c.RestitutionMilli > maxRestitutionMilli {
		return Collider{}, nil, fmt.Errorf("restitution is 0 to %d thousandths, not %d", maxRestitutionMilli, c.RestitutionMilli)
	}
	return Collider{
		Shape:       shape,
		Layer:       layer,
		Mask:        mask,
		Friction:    physics.FromMM(c.FrictionMilli), // thousandths, like millimetres: 500 -> 0.5
		Restitution: physics.FromMM(c.RestitutionMilli),
		Active:      c.Active,
		Zone:        c.Zone,
	}, boxes, nil
}

// build checks one box: within reach of the origin, and not inside out.
func (b BoxSpec) build() (physics.Box, error) {
	for _, side := range [...]int64{b.WestMM, b.EastMM, b.SouthMM, b.NorthMM, b.BottomMM, b.TopMM} {
		if side < -maxReachMM || side > maxReachMM {
			return physics.Box{}, fmt.Errorf("a box reaches at most %d mm from its origin", maxReachMM)
		}
	}
	if b.WestMM >= b.EastMM || b.SouthMM >= b.NorthMM || b.BottomMM >= b.TopMM {
		return physics.Box{}, errors.New("a box goes from west to east, south to north and bottom to top")
	}
	return physics.BoxMM(b.WestMM, b.EastMM, b.SouthMM, b.NorthMM, b.BottomMM, b.TopMM), nil
}

func (m MoverSpec) build() (Mover, error) {
	switch {
	case m.SpeedMM < minSpeedMM || m.SpeedMM > maxSpeedMM:
		return Mover{}, fmt.Errorf("the speed is %d to %d mm/s, not %d", minSpeedMM, maxSpeedMM, m.SpeedMM)
	case m.AccelMM < minAccelMM || m.AccelMM > maxAccelMM:
		return Mover{}, fmt.Errorf("the acceleration is %d to %d mm/s², not %d", minAccelMM, maxAccelMM, m.AccelMM)
	case m.DecelMM < minAccelMM || m.DecelMM > maxAccelMM:
		return Mover{}, fmt.Errorf("the deceleration is %d to %d mm/s², not %d", minAccelMM, maxAccelMM, m.DecelMM)
	case m.AirControlMilli < 0 || m.AirControlMilli > 1000:
		return Mover{}, fmt.Errorf("air control is 0 to 1000 thousandths, not %d", m.AirControlMilli)
	case m.TurnMilliDeg < 0 || m.TurnMilliDeg > maxTurnMilliDeg:
		return Mover{}, fmt.Errorf("the turn rate is 0 to %d thousandths of a degree per second, not %d", maxTurnMilliDeg, m.TurnMilliDeg)
	case m.JumpHeightMM < 0 || m.JumpHeightMM > maxJumpHeightMM:
		return Mover{}, fmt.Errorf("the jump height is 0 to %d mm, not %d", maxJumpHeightMM, m.JumpHeightMM)
	case m.JumpSpreadMilli < 0 || m.JumpSpreadMilli > maxJumpSpreadMilli:
		return Mover{}, fmt.Errorf("the jump's spread is 0 to %d thousandths, not %d", maxJumpSpreadMilli, m.JumpSpreadMilli)
	case m.JumpTiltMilliDeg < 0 || m.JumpTiltMilliDeg > maxJumpTiltMilliDeg:
		return Mover{}, fmt.Errorf("the jump's tilt is 0 to %d thousandths of a degree, not %d", maxJumpTiltMilliDeg, m.JumpTiltMilliDeg)
	case m.AirAimMilliDeg < 0 || m.AirAimMilliDeg > halfTurnMilliDeg:
		return Mover{}, fmt.Errorf("the aim in the air is 0 to %d thousandths of a degree, not %d", halfTurnMilliDeg, m.AirAimMilliDeg)
	case m.JumpBufferMilli < 0 || m.JumpBufferMilli > maxJumpBufferMilli:
		return Mover{}, fmt.Errorf("the jump buffer is 0 to %d ms, not %d", maxJumpBufferMilli, m.JumpBufferMilli)
	case m.Landing != "" && m.Landing != "classic" && m.Landing != "dynamic":
		return Mover{}, fmt.Errorf("there is no landing %q: it is classic or dynamic", m.Landing)
	case m.LandingTimeMilli < 0 || m.LandingTimeMilli > maxLandingMilli:
		return Mover{}, fmt.Errorf("the landing time is 0 to %d ms, not %d", maxLandingMilli, m.LandingTimeMilli)
	case m.LandingGripMilli < 0 || m.LandingGripMilli > maxLandingMilli:
		return Mover{}, fmt.Errorf("the landing grip is 0 to %d ms, not %d", maxLandingMilli, m.LandingGripMilli)
	case m.BraceDecelMM < 0 || m.BraceDecelMM > maxAccelMM:
		return Mover{}, fmt.Errorf("the brace's braking is 0 to %d mm/s², not %d", maxAccelMM, m.BraceDecelMM)
	}
	style := LandingDynamic
	if m.Landing == "classic" {
		style = LandingClassic
	}
	return Mover{
		Walk: physics.Walker{
			// Per second -> per tick, and per second² -> per tick²: 2 m/s is
			// 4 369 raw per tick; 15 m/s² is 1 092 raw per tick², full speed
			// in 4 ticks.
			Speed:      PerTick(physics.FromMM(m.SpeedMM)),
			Accel:      PerTick(PerTick(physics.FromMM(m.AccelMM))),
			Decel:      PerTick(PerTick(physics.FromMM(m.DecelMM))),
			AirControl: physics.FromMM(m.AirControlMilli),
		},
		// Thousandths of a degree per second -> an Angle per tick, in one
		// division: 720 000 (720°/s) -> 24° per tick. At most 3 600 000 x 2³²,
		// far inside an int64.
		TurnRate: physics.Angle(m.TurnMilliDeg << 32 / (fullTurnMilliDeg * TickRate)),
		Jump: Jump{
			Height: physics.FromMM(m.JumpHeightMM),
			Spread: physics.FromMM(m.JumpSpreadMilli), // thousandths, like millimetres: 50 -> 0.05
			Tilt:   physics.Angle(m.JumpTiltMilliDeg << 32 / fullTurnMilliDeg),
			// 180° is a half turn, 1 << 31, which an Angle holds exactly.
			AirAim: physics.Angle(m.AirAimMilliDeg << 32 / fullTurnMilliDeg),
			Buffer: ticksOf(m.JumpBufferMilli),
		},
		Landing: Landing{
			Style: style,
			Time:  ticksOf(m.LandingTimeMilli),
			Grip:  ticksOf(m.LandingGripMilli),
			Brace: PerTick(PerTick(physics.FromMM(m.BraceDecelMM))), // like the deceleration: 60 m/s² is 2 m/s a tick
		},
	}, nil
}

// ticksOf turns milliseconds into ticks, to the nearest: 100 ms -> 3 ticks,
// 200 ms -> 6, 150 ms -> 5 (halves go up).
func ticksOf(ms int64) int64 {
	return (ms*TickRate + 500) / 1000
}

// headingOf turns thousandths of a degree, from 0 up to a full turn, into an
// Angle: 180 000 (south) -> physics.HalfTurn.
func headingOf(milliDeg int64) (physics.Angle, error) {
	if milliDeg < 0 || milliDeg >= fullTurnMilliDeg {
		return 0, fmt.Errorf("a heading is 0 up to 360 degrees, not %d thousandths", milliDeg)
	}
	return physics.Angle(milliDeg << 32 / fullTurnMilliDeg), nil
}

// withinMap reports whether a coordinate, in mm, could be on a map at all:
// checked before anything multiplies it.
func withinMap(mm int64) bool { return mm >= -maxCoordinateMM && mm <= maxCoordinateMM }

// overrideOf turns an optional switch from the map into an Override.
func overrideOf(b *bool) Override {
	switch {
	case b == nil:
		return AsPrefab
	case *b:
		return On
	}
	return Off
}

// isName reports whether s is a name: 1 to maxNameLength lower-case letters
// and digits, in groups joined by single hyphens ("garden-chair"), the same
// rule as exodustWeb's PrefabRules.IsName.
func isName(s string) bool {
	if len(s) == 0 || len(s) > maxNameLength || s[0] == '-' || s[len(s)-1] == '-' {
		return false
	}
	for i := range len(s) {
		switch ch := s[i]; {
		case ch >= 'a' && ch <= 'z', ch >= '0' && ch <= '9':
		case ch == '-' && s[i-1] != '-': // never first (checked above), never twice in a row
		default:
			return false
		}
	}
	return true
}

// facing returns shape turned to face heading. Prefabs are made facing south,
// as their models are (../COORDINATES.md). A capsule is round: it stays as it
// is. Physics boxes never turn (they stay aligned with the axes), so a box
// turns by the quarter turn nearest to heading, exactly (Claude's default,
// 2026-12-05). The map editor draws them the same way.
func facing(shape physics.Shape, heading physics.Angle) physics.Shape {
	if shape.Kind != physics.BoxShape {
		return shape
	}
	quarters := (heading - southFacing + halfQuarterTurn) >> quarterTurnBits // 0 to 3, clockwise from south
	b := shape.Box
	for range quarters {
		// A quarter turn clockwise, seen from above: (x, y) -> (y, -x).
		b = physics.Box{
			Min: physics.Vec3{X: b.Min.Y, Y: -b.Max.X, Z: b.Min.Z},
			Max: physics.Vec3{X: b.Max.Y, Y: -b.Min.X, Z: b.Max.Z},
		}
	}
	shape.Box = b
	return shape
}
