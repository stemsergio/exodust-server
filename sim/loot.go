package sim

import (
	"fmt"
	"slices"
	"strings"

	"exodust/server/physics"
)

// Items, loot and the bag (plan step 22, part 7; Sergio's designs "I" and "J" of 2026-12-28,
// ../GAMEPLAY.md):
//
//   - Items come from the game maker's list (exodustWeb's Items table): a max stack to a slot, no
//     weight. A run's bag is BagSlots slots and its carried gold; its bank is a secure balance
//     (life.go: on death the carried gold goes in thirds: on the ground, lost, to the bank).
//   - Loot stays on what left it: an NPC's body (rolled from its prefab's loot table with the
//     server's die when it dies), a bag on the ground (a player's lost gold), a chest (rolled when
//     first opened, its opener counting as its first hit). It is one pool, which opens to each
//     player at its own time: a share of 500 thousandths for the first to hit, and 500 split by
//     damage; a bar counts down from 500 to 0 over 25 s, and a player may take from the pool once
//     its share is at or above it; at 25 s any player with a share; then 15 s for anyone; then it
//     goes (Sergio's design; first come among those it is open to, confirmed that day).
//   - E on it takes everything its taker may and can carry; the rest stays.
// Every item taken has an id of its own, from the instance's seed and a count (Seed, nextItem):
// the results the server saves name it (saver.go), so a rare item is never lost nor duplicated.

// BagSlots is a bag's size (Claude's default; exodustWeb's GameplayRules.BagSlots).
const BagSlots = 30

// MaxLootItems is how many stacks one pool holds.
const MaxLootItems = 32

// The loot's countdown, in ticks: the bar falls over 25 s; then 15 s for anyone; then it goes.
const (
	lootCountdownTicks = 25 * TickRate
	lootPublicTicks    = 15 * TickRate
	lootTicks          = lootCountdownTicks + lootPublicTicks
)

// lootBagPrefab is the built-in prefab of a bag on the ground (a player's lost gold): E reaches it
// ("Loot"); clients draw it as the model "loot-bag" (a placeholder box until there is one).
const lootBagPrefab = "loot-bag"

// ItemSpec is an item as designed (exodustWeb's ItemDocument).
type ItemSpec struct {
	Name     string
	MaxStack int64
	Use      string // an effect's name; "": it can't be used
}

// ItemDef is an item as the game plays it.
type ItemDef struct {
	Name     string
	MaxStack uint16
	Use      uint16 // its effect's place in Content.Effects, plus 1; 0: none
}

// LootSpec is a prefab's loot table as designed; its WarTokens since 2026-12-28.
type LootSpec struct {
	GoldMin, GoldMax           int64
	WarTokensMin, WarTokensMax int64
	Items                      []LootItemSpec
}

// LootItemSpec is one item a loot table may drop: its chance in thousandths, and how many.
type LootItemSpec struct {
	Item        string
	ChanceMilli int64
	Min, Max    int64
}

// LootTable is a prefab's loot table as the game plays it.
type LootTable struct {
	GoldMin, GoldMax           int64
	WarTokensMin, WarTokensMax int64
	Items                      []LootDrop
}

// LootDrop is one item a loot table may drop.
type LootDrop struct {
	Item     uint16 // its place in Content.Items, plus 1
	Chance   int64  // thousandths
	Min, Max uint16
}

// ItemID names one stack of items, for ever: the instance's seed and a count.
type ItemID struct{ Hi, Lo uint64 }

// Slot is one slot of a bag, or one stack of a pool.
type Slot struct {
	Item  uint16 // its item's place in Content.Items, plus 1; 0: empty
	Count uint16
	ID    ItemID
}

// Bag is a player's Character's run's bag: its slots, carried gold and bank, and its WarTokens
// (since 2026-12-28, Sergio: a currency of its own, never transferred between runs or accounts:
// never dropped on death, never looted from a player).
type Bag struct {
	Slots      [BagSlots]Slot
	Gold, Bank int64
	WarTokens  int64
}

// Share is one player's share of a pool, in thousandths.
type Share struct {
	Player      PlayerID
	Thousandths int32
}

// Loot is a pool on an entity.
type Loot struct {
	Items       [MaxLootItems]Slot
	Gold        int64
	WarTokens   int64 // WarTokens (since 2026-12-28)
	Rolled      bool  // its table was rolled (a chest is when first opened)
	OpenedAt    int64 // when its countdown began
	Shares      [MaxLedger]Share
	SharesCount uint8

	// A player's lost gold (since 2026-12-28, Sergio): neither its player nor its player's
	// faction may take it. Owner 0: no one's; OwnerFaction 0: no faction (only its player is kept
	// out).
	Owner        PlayerID
	OwnerFaction uint8
}

// Departure is the bag a player's Character carried as it left the world (State.Departed).
type Departure struct {
	Player PlayerID
	Bag    Bag
}

// depart notes the bag player's Character id carries as it leaves the world.
func (s *State) depart(player PlayerID, id EntityID) {
	if bag := component(s, &s.bags, bagKind, id); bag != nil {
		s.Departed = append(s.Departed, Departure{Player: player, Bag: *bag})
	}
}

// BagContents is what a run's bag holds when its Character joins (the server reads it from the
// run's sheet): slots, carried gold, bank and WarTokens.
type BagContents struct {
	Slots      [BagSlots]Slot
	Gold, Bank int64
	WarTokens  int64
}

// addItems checks the game's items and keeps them, sorted by name. Effects must be in c already.
func (c *Content) addItems(specs []ItemSpec) error {
	specs = slices.Clone(specs)
	slices.SortFunc(specs, func(a, b ItemSpec) int { return strings.Compare(a.Name, b.Name) })
	if len(specs) > 1<<16-1 {
		return fmt.Errorf("%d items; at most %d", len(specs), 1<<16-1)
	}
	for i, is := range specs {
		if !isName(is.Name) || (i > 0 && specs[i-1].Name == is.Name) {
			return fmt.Errorf("item %d: %q is not a name, or is taken", i+1, is.Name)
		}
		def := ItemDef{Name: is.Name, MaxStack: uint16(min(max(is.MaxStack, 1), 9999))}
		if is.Use != "" {
			e, ok := c.EffectNamed(is.Use)
			if !ok {
				return fmt.Errorf("item %q: there is no effect %q", is.Name, is.Use)
			}
			def.Use = uint16(e + 1)
		}
		c.Items = append(c.Items, def)
	}
	return nil
}

// ItemNamed returns the place of item name in Content.Items, and false if there is none.
func (c *Content) ItemNamed(name string) (int, bool) {
	return slices.BinarySearchFunc(c.Items, name, func(d ItemDef, n string) int { return strings.Compare(d.Name, n) })
}

// lootTable checks a prefab's loot table and builds it.
func (c *Content) lootTable(prefab string, spec *LootSpec) (*LootTable, error) {
	if spec == nil {
		return nil, nil
	}
	if spec.GoldMin < 0 || spec.GoldMax < spec.GoldMin || spec.WarTokensMin < 0 || spec.WarTokensMax < spec.WarTokensMin || len(spec.Items) > MaxLootItems {
		return nil, fmt.Errorf("prefab %q: its loot's gold, WarTokens or items are out of range", prefab)
	}
	t := &LootTable{GoldMin: spec.GoldMin, GoldMax: spec.GoldMax, WarTokensMin: spec.WarTokensMin, WarTokensMax: spec.WarTokensMax}
	for _, ls := range spec.Items {
		item, ok := c.ItemNamed(ls.Item)
		if !ok {
			return nil, fmt.Errorf("prefab %q: its loot drops %q, which is no item", prefab, ls.Item)
		}
		if ls.ChanceMilli < 0 || ls.ChanceMilli > 1000 || ls.Min < 1 || ls.Max < ls.Min || ls.Max > 9999 {
			return nil, fmt.Errorf("prefab %q: its loot's %q is out of range", prefab, ls.Item)
		}
		t.Items = append(t.Items, LootDrop{Item: uint16(item + 1), Chance: ls.ChanceMilli, Min: uint16(ls.Min), Max: uint16(ls.Max)})
	}
	return t, nil
}

// rollLoot rolls a loot table with the server's die (deterministic, like the jump's: from the tick
// and the entity) into a pool.
func (s *State) rollLoot(c *Content, t *LootTable, id EntityID) Loot {
	pool := Loot{Rolled: true}
	d := die(s.Counter, id)
	next := func() uint64 { d = d*6364136223846793005 + 1442695040888963407; return d >> 11 }
	if t.GoldMax > 0 {
		pool.Gold = t.GoldMin + int64(next()%uint64(t.GoldMax-t.GoldMin+1))
	}
	if t.WarTokensMax > 0 {
		pool.WarTokens = t.WarTokensMin + int64(next()%uint64(t.WarTokensMax-t.WarTokensMin+1))
	}
	n := 0
	for _, drop := range t.Items {
		if int64(next()%1000) >= drop.Chance || n == MaxLootItems {
			continue
		}
		count := drop.Min + uint16(next()%uint64(drop.Max-drop.Min+1))
		for count > 0 && n < MaxLootItems { // a pool's stacks respect the item's max stack too
			take := min(count, c.Items[drop.Item-1].MaxStack)
			pool.Items[n] = Slot{Item: drop.Item, Count: take, ID: s.newItemID()}
			count -= take
			n++
		}
	}
	return pool
}

// newItemID returns the next id of this instance's items.
func (s *State) newItemID() ItemID {
	s.nextItem++
	return ItemID{Hi: s.Seed, Lo: s.nextItem}
}

// setLoot gives entity id the pool, adding the component if it has none.
func (s *State) setLoot(id EntityID, pool Loot) {
	sl, ok := s.slotOf(id)
	if !ok {
		return
	}
	if r := sl.rows[lootKind]; r >= 0 {
		s.loots.rows[r] = pool
		return
	}
	sl.rows[lootKind] = s.loots.add(id.slot(), pool)
}

// makeInteractable lets E reach entity id (a body to loot), adding the component if it has none.
func (s *State) makeInteractable(id EntityID) {
	sl, ok := s.slotOf(id)
	if !ok {
		return
	}
	if r := sl.rows[interactableKind]; r >= 0 {
		s.interactables.rows[r].Enabled = true
		return
	}
	sl.rows[interactableKind] = s.interactables.add(id.slot(), Interactable{Reach: physics.FromMM(interactReachMM), Enabled: true})
}

// dropBag leaves gold on the ground at pos, a pool for shares (a player's lost gold, life.go),
// which owner and owner's faction may never take.
func (s *State) dropBag(c *Content, pos physics.Vec3, gold int64, shares lootShares, owner PlayerID, ownerFaction uint8) {
	if c.lootBag == 0 {
		return
	}
	id := s.spawn(c, c.lootBag, pos, 0)
	if id == 0 {
		return
	}
	pool := Loot{Rolled: true, Gold: gold, OpenedAt: s.Counter, Shares: shares.list, SharesCount: shares.count, Owner: owner, OwnerFaction: ownerFaction}
	s.setLoot(id, pool)
	if l := component(s, &s.lives, lifeKind, id); l != nil {
		l.Dead, l.DiedAt = true, s.Counter // a bag goes when its loot's time is over, as a body does
	}
}

// mayLoot reports whether player p may take from pool at tick now: its share at or above the bar
// counting down from 500 to 0 over 25 s; then any player with a share; then anyone, for 15 s.
func (pool *Loot) mayLoot(p PlayerID, faction uint8, now int64) bool {
	if pool.Owner != 0 && (p == pool.Owner || (pool.OwnerFaction != 0 && faction == pool.OwnerFaction)) {
		return false // a player's own lost gold: not for it, nor its faction (Sergio, 2026-12-28)
	}
	t := now - pool.OpenedAt
	if t >= lootCountdownTicks {
		return true // every player with a share, and then anyone, until the pool goes
	}
	bar := 500 - 500*t/lootCountdownTicks
	for k := range pool.SharesCount {
		if pool.Shares[k].Player == p {
			return int64(pool.Shares[k].Thousandths) >= bar && pool.Shares[k].Thousandths > 0
		}
	}
	return false
}

// takeLoot is E on a pool (events.go's interact, then this rule): a chest's table is rolled when
// first opened, its opener counting as its first hit; then, if the pool is open to the taker, its
// gold and every stack that fits go into the taker's bag (on top of stacks of the same item first,
// then into empty slots). What is taken becomes events the server saves.
func (s *State) takeLoot(c *Content, taker, from EntityID) {
	ctl := component(s, &s.controls, controlKind, taker)
	bag := component(s, &s.bags, bagKind, taker)
	if ctl == nil || ctl.Player == 0 || bag == nil {
		return
	}
	sl, ok := s.slotOf(from)
	if !ok {
		return
	}
	if sl.rows[lootKind] < 0 {
		pf := c.Prefab(sl.prefab)
		if pf.Loot == nil {
			return // nothing to loot here: a door, a lever
		}
		pool := s.rollLoot(c, pf.Loot, from)
		pool.OpenedAt = s.Counter
		pool.Shares[0], pool.SharesCount = Share{Player: ctl.Player, Thousandths: 1000}, 1
		s.setLoot(from, pool)
		sl, _ = s.slotOf(from)
	}
	pool := &s.loots.rows[sl.rows[lootKind]]
	if !pool.mayLoot(ctl.Player, ctl.Faction, s.Counter) {
		return
	}
	if pool.Gold > 0 || pool.WarTokens > 0 {
		// Gold and WarTokens taken grow by the taker's faction's bonus, when it is the smaller
		// one online (FactionBonus; Sergio, 2026-12-28).
		bonus := s.bonusOf(ctl.Faction)
		gold, warTokens := scaleInt(pool.Gold, bonus), scaleInt(pool.WarTokens, bonus)
		bag.Gold += gold
		bag.WarTokens += warTokens
		s.Events = append(s.Events, Event{Kind: EventGold, Player: ctl.Player, Entity: taker, Area: NoArea, Gold: gold, WarTokens: warTokens})
		pool.Gold, pool.WarTokens = 0, 0
	}
	for k := range pool.Items {
		stack := &pool.Items[k]
		if stack.Item == 0 {
			continue
		}
		s.stow(c, ctl.Player, taker, bag, stack)
	}
}

// stow moves what fits of stack into bag: first on top of stacks of the same item, then into empty
// slots, each a stack of its own with its own id. An event says what each slot touched now holds.
func (s *State) stow(c *Content, player PlayerID, taker EntityID, bag *Bag, stack *Slot) {
	maxStack := c.Items[stack.Item-1].MaxStack
	for k := range bag.Slots {
		if stack.Count == 0 {
			break
		}
		slot := &bag.Slots[k]
		if slot.Item != stack.Item || slot.Count >= maxStack {
			continue
		}
		n := min(stack.Count, maxStack-slot.Count)
		slot.Count += n
		stack.Count -= n
		s.Events = append(s.Events, Event{Kind: EventItem, Player: player, Entity: taker, Area: NoArea, Slot: int32(k), Stack: *slot})
	}
	for k := range bag.Slots {
		if stack.Count == 0 {
			break
		}
		slot := &bag.Slots[k]
		if slot.Item != 0 {
			continue
		}
		n := min(stack.Count, maxStack)
		*slot = Slot{Item: stack.Item, Count: n, ID: stack.ID}
		if n < stack.Count {
			slot.ID = s.newItemID() // the rest keeps the stack's id
		}
		stack.Count -= n
		s.Events = append(s.Events, Event{Kind: EventItem, Player: player, Entity: taker, Area: NoArea, Slot: int32(k), Stack: *slot})
	}
	if stack.Count == 0 {
		*stack = Slot{}
	}
}

// runLoot is the rule after the scripts: every E on something with loot (or a loot table) takes.
func runLoot(c *Content, s *State) {
	n := len(s.Events)
	for e := 0; e < n; e++ {
		if ev := s.Events[e]; ev.Kind == EventInteract {
			s.takeLoot(c, ev.Entity, ev.Other)
		}
	}
}
