package sim

import (
	"maps"
	"slices"

	"exodust/server/physics"
)

// How entities are stored (decision B of 2026-12-04, ../ARCHITECTURE.md,
// section 4): one array per component, each holding only the entities that
// have that component, packed with no gaps. A system walks the arrays it
// needs and nothing else: moving bodies never pulls keys or models through
// the processor's cache, and a new component doesn't make every entity
// bigger.
//
// Each entity lives in a slot. The slot says which prefab it came from and
// where its row is in each array (-1: it doesn't have that component). When
// an entity goes, its slot is free for the next one, with a new generation.

// EntityID names one entity: its slot (the low 20 bits) and the slot's
// generation (the high 12). When an entity goes, its slot's generation goes
// up, so an id kept after its entity is gone never names the next entity in
// that slot. Generations start at 1, so 0 is never an entity.
type EntityID uint32

const (
	slotBits = 20
	maxSlots = 1 << slotBits        // 1 048 576 entities at once, per instance
	maxGen   = 1<<(32-slotBits) - 1 // 4 095; after it, generations wrap back to firstGen
	firstGen = 1                    // the generation of a slot's first entity
	noRow    = -1                   // in slot.rows: the entity doesn't have that component
)

// makeID packs slot i and generation gen into an EntityID.
func makeID(i uint32, gen uint16) EntityID { return EntityID(uint32(gen)<<slotBits | i) }

func (id EntityID) slot() uint32 { return uint32(id) & (maxSlots - 1) }
func (id EntityID) gen() uint16  { return uint16(uint32(id) >> slotBits) }

// kind numbers the component arrays, to index slot.rows.
type kind uint8

const (
	transformKind kind = iota
	bodyKind
	colliderKind
	controlKind
	visualKind
	moverKind
	interactableKind // since 2026-12-28 (plan step 22)
	statsKind        // stats.go
	effectsKind      // effects.go
	lifeKind         // life.go
	lootKind         // loot.go
	bagKind          // loot.go
	kindCount
)

// slot is one place an entity can live in.
type slot struct {
	gen    uint16           // the generation of the entity living here, or of the next one
	alive  bool             // an entity lives here now
	prefab PrefabID         // the prefab it was made from
	rows   [kindCount]int32 // its row in each component array; noRow: it doesn't have it
}

// table is one component's array: rows packed with no gaps, in no
// particular order, and the slot that owns each row.
type table[C any] struct {
	rows   []C
	owners []uint32
}

// add appends c, owned by slot s, and returns its row.
func (t *table[C]) add(s uint32, c C) int32 {
	t.rows = append(t.rows, c)
	t.owners = append(t.owners, s)
	return int32(len(t.rows) - 1)
}

// remove deletes row r by moving the last row into its place, so the array
// stays packed. It returns the slot whose row moved into r, and false if
// none did (r was the last row).
func (t *table[C]) remove(r int32) (moved uint32, ok bool) {
	last := int32(len(t.rows) - 1)
	if r != last {
		t.rows[r] = t.rows[last]
		t.owners[r] = t.owners[last]
		moved, ok = t.owners[r], true
	}
	t.rows = t.rows[:last]
	t.owners = t.owners[:last]
	return moved, ok
}

// clone returns a copy of t that shares nothing with it.
func (t *table[C]) clone() table[C] {
	return table[C]{rows: slices.Clone(t.rows), owners: slices.Clone(t.owners)}
}

// State is the whole world at one tick: every entity and its components.
//
// Tick changes it in place (decision C), and only the instance's loop
// goroutine may touch it. Clone makes an independent copy, for tests and
// replays.
type State struct {
	Counter int64 // ticks since the world started

	slots []slot
	free  []uint32 // empty slots, reused last-in first-out

	transforms    table[Transform]
	bodies        table[Body]
	colliders     table[Collider]
	controls      table[Control]
	visuals       table[Visual]
	movers        table[Mover]
	interactables table[Interactable]
	statses       table[Stats]
	effectses     table[Effects]
	lives         table[Life]
	loots         table[Loot]
	bags          table[Bag]

	// Seed and nextItem make the ids of the items taken in this world (loot.go): the server sets
	// Seed, from its own randomness, when it makes the state.
	Seed     uint64
	nextItem uint64

	// bonus is each faction's loot bonus (factions.go), as the last Balance input set it; 0: none.
	bonus [MaxFactions]physics.Fixed

	// players finds the Character each player drives. Only ever looked up,
	// never walked through: Go visits a map in random order.
	players map[PlayerID]EntityID

	// Events is what happened in the last tick (events.go), in order: what
	// the server reads after Tick (a Character removed, a travel), and what
	// scripts reacted to. Tick empties it first.
	Events []Event

	// Departed is what each player's Character carried as it left the world in
	// the last tick (a travel, or its 60 s ran out), in order (since
	// 2026-12-28): the server keeps it for the Character's next appearance,
	// since exodustWeb may not have saved its last loot yet. Tick empties it.
	Departed []Departure

	// inside is who is in each area and zone entity, as the last tick left
	// them, sorted (events.go): the events are worked out from its changes.
	inside []stay

	// scratch is work space for Tick, kept between ticks to avoid allocating.
	// It is not part of the world: never compared, never cloned.
	scratch struct {
		bodies   []physics.Body
		owners   []uint32
		space    physics.Space
		contacts []physics.Contact // the last step's, as physics returned them (it owns them): for events.go
		stays    []stay            // events.go's work space
	}
}

// NewState returns a world where content's placed entities stand where its
// map puts them, and no player has joined yet. It spawns them in order, into
// the first slots, so the entity of c.Placed[i] is PlacedEntity(i).
func NewState(c *Content) *State {
	s := &State{players: map[PlayerID]EntityID{}}
	for _, p := range c.Placed {
		s.place(c, p)
	}
	return s
}

// PlacedEntity returns the id of the entity NewState makes for placement i of
// its content (Content.Placed[i]): slot i, first generation. The server hands
// it to the brain that drives that entity.
func PlacedEntity(i int) EntityID { return makeID(uint32(i), firstGen) }

// place spawns the entity of placement p, with the switches p changes of its
// prefab. A switch of a component the prefab doesn't have changes nothing.
func (s *State) place(c *Content, p Placement) {
	id := s.spawn(c, p.Prefab, p.Pos, p.Heading)
	if v := component(s, &s.visuals, visualKind, id); v != nil {
		p.Visible.apply(&v.Visible)
	}
	if col := component(s, &s.colliders, colliderKind, id); col != nil {
		p.Active.apply(&col.Active)
	}
	if b := component(s, &s.bodies, bodyKind, id); b != nil {
		p.Gravity.apply(&b.Gravity)
	}
	if it := component(s, &s.interactables, interactableKind, id); it != nil {
		p.Interactable.apply(&it.Enabled)
	}
}

// Clone returns a copy of s that shares nothing with it.
func (s *State) Clone() *State {
	return &State{
		Counter:       s.Counter,
		slots:         slices.Clone(s.slots),
		free:          slices.Clone(s.free),
		transforms:    s.transforms.clone(),
		bodies:        s.bodies.clone(),
		colliders:     s.colliders.clone(),
		controls:      s.controls.clone(),
		visuals:       s.visuals.clone(),
		movers:        s.movers.clone(),
		interactables: s.interactables.clone(),
		statses:       s.statses.clone(),
		effectses:     s.effectses.clone(),
		lives:         s.lives.clone(),
		loots:         s.loots.clone(),
		bags:          s.bags.clone(),
		Seed:          s.Seed,
		nextItem:      s.nextItem,
		bonus:         s.bonus,
		players:       maps.Clone(s.players),
		Events:        slices.Clone(s.Events),
		Departed:      slices.Clone(s.Departed),
		inside:        slices.Clone(s.inside),
	}
}

// spawn makes an entity from prefab p at pos, facing heading, and returns
// its id: 0 if every slot is taken.
func (s *State) spawn(c *Content, p PrefabID, pos physics.Vec3, heading physics.Angle) EntityID {
	var i uint32
	if n := len(s.free); n > 0 {
		i = s.free[n-1]
		s.free = s.free[:n-1]
	} else {
		if len(s.slots) >= maxSlots {
			return 0
		}
		i = uint32(len(s.slots))
		s.slots = append(s.slots, slot{gen: firstGen})
	}

	sl := &s.slots[i]
	sl.alive = true
	sl.prefab = p
	for k := range sl.rows {
		sl.rows[k] = noRow
	}

	pf := c.Prefab(p)
	sl.rows[transformKind] = s.transforms.add(i, Transform{Pos: pos, Heading: heading})
	if pf.Body != nil {
		sl.rows[bodyKind] = s.bodies.add(i, *pf.Body)
	}
	if pf.Collider != nil {
		col := *pf.Collider
		col.Mask |= LayerWorld                 // walls stop everything that collides: no prefab can opt out
		col.Shape = facing(col.Shape, heading) // prefabs are made facing south (spec.go)
		sl.rows[colliderKind] = s.colliders.add(i, col)
	}
	if pf.Control != nil {
		// Its driver starts looking the way it faces: on the ground a body
		// turns to face where its driver looks (move.go), and it must not
		// turn before anyone asks it to.
		ctl := *pf.Control
		ctl.Yaw = heading
		sl.rows[controlKind] = s.controls.add(i, ctl)
	}
	if pf.Visual != nil {
		sl.rows[visualKind] = s.visuals.add(i, *pf.Visual)
	}
	if pf.Mover != nil {
		// It starts standing where it is put: spawn points and maps put
		// things on the floor, and its first tick must not count as a fall
		// (move.go). One put in the air finds out on its first step, and falls.
		mv := *pf.Mover
		mv.Grounded = true
		sl.rows[moverKind] = s.movers.add(i, mv)
	}
	if pf.Interactable != nil {
		sl.rows[interactableKind] = s.interactables.add(i, *pf.Interactable)
	}
	if pf.Stats != nil {
		// Whatever has stats can take effects, be hurt and die (since 2026-12-28).
		sl.rows[statsKind] = s.statses.add(i, *pf.Stats)
		sl.rows[effectsKind] = s.effectses.add(i, Effects{})
		sl.rows[lifeKind] = s.lives.add(i, Life{})
	} else if p == c.lootBag && p != 0 {
		sl.rows[lifeKind] = s.lives.add(i, Life{}) // a bag on the ground goes when its loot's time is over
	}
	return makeID(i, sl.gen)
}

// despawn removes entity id and every component it has. Its slot goes to the
// free list with the next generation. An id that names no entity does nothing.
func (s *State) despawn(id EntityID) {
	sl, ok := s.slotOf(id)
	if !ok {
		return
	}
	removeRow(s, &s.transforms, transformKind, sl.rows[transformKind])
	removeRow(s, &s.bodies, bodyKind, sl.rows[bodyKind])
	removeRow(s, &s.colliders, colliderKind, sl.rows[colliderKind])
	removeRow(s, &s.controls, controlKind, sl.rows[controlKind])
	removeRow(s, &s.visuals, visualKind, sl.rows[visualKind])
	removeRow(s, &s.movers, moverKind, sl.rows[moverKind])
	removeRow(s, &s.interactables, interactableKind, sl.rows[interactableKind])
	removeRow(s, &s.statses, statsKind, sl.rows[statsKind])
	removeRow(s, &s.effectses, effectsKind, sl.rows[effectsKind])
	removeRow(s, &s.lives, lifeKind, sl.rows[lifeKind])
	removeRow(s, &s.loots, lootKind, sl.rows[lootKind])
	removeRow(s, &s.bags, bagKind, sl.rows[bagKind])

	sl.alive = false
	sl.prefab = 0
	for k := range sl.rows {
		sl.rows[k] = noRow
	}
	sl.gen++
	if sl.gen > maxGen {
		sl.gen = firstGen
	}
	s.free = append(s.free, id.slot())
}

// removeRow deletes row r of table t, when there is one (r >= 0), and points
// the entity whose row moved into its place at its new row.
func removeRow[C any](s *State, t *table[C], k kind, r int32) {
	if r < 0 {
		return
	}
	if moved, ok := t.remove(r); ok {
		s.slots[moved].rows[k] = r
	}
}

// slotOf returns the slot of entity id, if that entity is alive.
// The pointer is good until the next spawn.
func (s *State) slotOf(id EntityID) (*slot, bool) {
	i := id.slot()
	if int(i) >= len(s.slots) {
		return nil, false
	}
	sl := &s.slots[i]
	if !sl.alive || sl.gen != id.gen() {
		return nil, false
	}
	return sl, true
}

// component returns entity id's row in table t (the array of component kind
// k), or nil if the entity is gone or doesn't have that component. The
// pointer is good until the next spawn or despawn.
func component[C any](s *State, t *table[C], k kind, id EntityID) *C {
	sl, ok := s.slotOf(id)
	if !ok || sl.rows[k] < 0 {
		return nil
	}
	return &t.rows[sl.rows[k]]
}

// ----------------------------------------------------------------- what the server may read

// HasPlayer reports whether player p has a Character in this world,
// connected or waiting for them to come back.
func (s *State) HasPlayer(p PlayerID) bool {
	_, ok := s.players[p]
	return ok
}

// Players returns how many players have a Character in this world.
func (s *State) Players() int { return len(s.players) }

// Entities returns how many entities there are.
func (s *State) Entities() int { return len(s.transforms.rows) }

// EntityView is what the server may read of one entity, to send it to the
// browsers.
type EntityView struct {
	ID       EntityID
	Prefab   PrefabID
	Pos      physics.Vec3
	Heading  physics.Angle
	Player   PlayerID // who drives it; 0: nobody, or a brain
	Airborne bool     // in the air, jumping or falling (move.go): its driver has no control until it lands
	Braking  bool     // braced on the ground and still sliding (move.go): clients draw marks
	Dead     bool     // since 2026-12-28 (life.go): it died; a player's Character comes back soon
}

// View returns what the server may read of entity id, visible or not, and
// false if that entity is gone. Brains read the entities they drive with it.
func (s *State) View(id EntityID) (EntityView, bool) {
	if _, ok := s.slotOf(id); !ok {
		return EntityView{}, false
	}
	return s.view(id.slot()), true
}

// PlayerView returns what the server may read of player p's Character, and
// false if p has none here: the server saves where it stands (since
// 2026-12-28).
func (s *State) PlayerView(p PlayerID) (EntityView, bool) {
	id, ok := s.players[p]
	if !ok {
		return EntityView{}, false
	}
	return s.View(id)
}

// addBag gives a player's Character its run's bag (since 2026-12-28, loot.go).
func (s *State) addBag(id EntityID, contents BagContents) {
	sl, ok := s.slotOf(id)
	if !ok || sl.rows[bagKind] >= 0 {
		return
	}
	sl.rows[bagKind] = s.bags.add(id.slot(), Bag{Slots: contents.Slots, Gold: contents.Gold, Bank: contents.Bank, WarTokens: contents.WarTokens})
}

// PlayerHUD is what a player's own screen shows of its Character (since 2026-12-28): its stats'
// values and bars, by the stat's place in Content.Stats, its statuses, its bag and its gold.
type PlayerHUD struct {
	Stats    Stats
	HasStats bool
	Statuses []uint8 // indices into Content.Statuses, plus 1
	Bag      Bag
	HasBag   bool
	Dead     bool
}

// HUDOf returns what player p's screen shows, and false if p has no Character here.
func (s *State) HUDOf(c *Content, p PlayerID) (PlayerHUD, bool) {
	id, ok := s.players[p]
	if !ok {
		return PlayerHUD{}, false
	}
	var hud PlayerHUD
	if st := component(s, &s.statses, statsKind, id); st != nil {
		hud.Stats, hud.HasStats = *st, true
	}
	if fx := component(s, &s.effectses, effectsKind, id); fx != nil {
		for k := range fx.Count {
			if status := c.Effects[fx.Active[k].Effect-1].Status; status != 0 && !slices.Contains(hud.Statuses, status) {
				hud.Statuses = append(hud.Statuses, status)
			}
		}
	}
	if bag := component(s, &s.bags, bagKind, id); bag != nil {
		hud.Bag, hud.HasBag = *bag, true
	}
	hud.Dead = s.isDead(id)
	return hud, true
}

// view is what the server may read of the entity in slot i, a living one.
func (s *State) view(i uint32) EntityView {
	sl := &s.slots[i]
	tr := &s.transforms.rows[sl.rows[transformKind]]
	view := EntityView{ID: makeID(i, sl.gen), Prefab: sl.prefab, Pos: tr.Pos, Heading: tr.Heading}
	if c := sl.rows[controlKind]; c >= 0 {
		view.Player = s.controls.rows[c].Player
	}
	if m := sl.rows[moverKind]; m >= 0 {
		view.Airborne = s.movers.rows[m].Airborne
		view.Braking = s.movers.rows[m].Braking
	}
	if l := sl.rows[lifeKind]; l >= 0 && sl.rows[statsKind] >= 0 {
		view.Dead = s.lives.rows[l].Dead
	}
	return view
}

// AppendVisible appends a view of every visible entity to into and returns
// the result, in the order of the Transform array: the same order every run.
func (s *State) AppendVisible(into []EntityView) []EntityView {
	for _, i := range s.transforms.owners {
		if v := s.slots[i].rows[visualKind]; v < 0 || !s.visuals.rows[v].Visible {
			continue
		}
		into = append(into, s.view(i))
	}
	return into
}
