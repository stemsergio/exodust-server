package main

import (
	"log"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"exodust/server/physics"
	"exodust/server/sim"
)

// A realm is one game world, like a realm in WoW: its own players, its open
// world (the instance playing the realm's world map, chosen in exodustWeb's
// game maker), and, since 2026-12-28 (plan step 22, part 4; ../../GAMEPLAY.md),
// copies of the other maps players travel to, opened when someone goes there
// and closed once nobody is left. Which copy a player lands in depends on the
// map's kind (Sergio's choice "E" that day): World maps are shared (the
// realm's world map is its open world), Story and Instance maps get a copy per
// player (per party later), PvP and Custom maps one shared copy each.
//
// Every arrival goes the same way (choice "D"): a tab connects, and the realm
// sends it where its player's Character is, or was saved, or travelled to.
// A travel closes the tab with code 4004, and the page connects again at
// once, without reloading.
type realm struct {
	id    int
	src   mapSource // exodustWeb: the maps of copies, and characters' sheets
	saver *saver    // nil: nothing is saved

	// world is the open-world instance. An atomic pointer: many connection
	// goroutines read it while replace swaps it.
	world atomic.Pointer[instance]

	mu           sync.Mutex
	lastInstance int                    // the last instance number handed out
	copies       map[copyKey]*instance  // every instance but the open world
	loaded       map[int64]playedMap    // the maps those copies play, by exodustWeb's id: the newest version known
	presence     map[string]*instance   // account -> the instance its Character is in, connected or waiting for it
	recent       map[string]recentState // run (or account) -> the state last saved for it here
	bags         map[string]recentBag   // run -> what its Character carried when it last left an instance here

	// Factions (since 2026-12-28, prepared: factions come later). factions is each present
	// account's run's faction; lastBonus, the bonuses balance last worked out from them; bonus,
	// the same for instances' loops to read (each sends sim a Balance when it changes).
	factions  map[string]uint8
	lastBonus [sim.MaxFactions]physics.Fixed
	bonus     atomic.Pointer[[sim.MaxFactions]physics.Fixed]
}

// copyKey names a copy of a map: the map and, for a private copy, its owner.
type copyKey struct {
	mapID int64
	owner string // the account a private copy is for; "": shared
}

// recentState is a state saved here lately: the realm prefers it to the
// sheet's, which exodustWeb may not have caught up with yet (a player who
// reconnects a second after a travel or a map change).
type recentState struct {
	state savedState
	at    time.Time
}

// recentBag is the bag a run's Character carried when it left an instance here (a travel, a map
// reloading, its 60 s running out), by item name, so any map can read it: the realm prefers it to
// the sheet's for recentFor, as it does states (final check, 2026-12-28). exodustWeb may not have
// applied the last loot yet, and a bag read without it hid that loot until the next load, and let
// a new one take its slot.
type recentBag struct {
	sheet runSheet // its gold, bank, WarTokens and bag only
	at    time.Time
}

// recentFor is how long the realm prefers a state it saved to the sheet's:
// 2 minutes (Claude's default; the travel's destination is kept that long).
const recentFor = 2 * time.Minute

// The map kinds that get a copy per player (exodustWeb's MapRules.Kinds).
// The others (world, pvp, custom) get one shared copy per map.
const (
	kindStory    = "story"
	kindInstance = "instance"
	kindWorld    = "world" // a realm's open world: never copied (instanceFor)
)

// newRealm starts realm id with its open world playing m.
func newRealm(id int, m playedMap, src mapSource, sv *saver) *realm {
	r := &realm{
		id:       id,
		src:      src,
		saver:    sv,
		copies:   map[copyKey]*instance{},
		loaded:   map[int64]playedMap{},
		presence: map[string]*instance{},
		recent:   map[string]recentState{},
		bags:     map[string]recentBag{},
		factions: map[string]uint8{},
	}
	r.lastBonus = bonuses(r.factions)
	r.mu.Lock()
	r.world.Store(r.openInstance(openWorld, "", m))
	r.mu.Unlock()
	return r
}

// openInstance starts a new instance for the realm. The caller holds r.mu.
func (r *realm) openInstance(kind instanceKind, owner string, m playedMap) *instance {
	r.lastInstance++
	return newInstance(r.lastInstance, kind, m, r, owner)
}

// worldMapID is exodustWeb's id of the map the open world plays (0: the
// built-in Z).
func (r *realm) worldMapID() int64 { return int64(r.world.Load().played.id) }

// enter puts tab c where its player belongs (place) and returns the instance
// it entered, or why it couldn't: full (no room), or ended (the server is
// stopping).
func (r *realm) enter(c *client) (*instance, entry) {
	for {
		inst, plan := r.place(c)
		switch result := inst.enter(c, plan); result {
		case entered, full:
			return inst, result
		case ended:
			// That instance ended while we knocked (its map was replaced, or
			// a copy closed): ask again. Unless the open world itself has
			// ended: only the server stopping does that, and asking again
			// would find it again, forever (final check, 2026-12-28).
			if r.world.Load().ended() {
				return nil, ended
			}
		}
	}
}

// joinPlan is where and as what a player's Character appears when it joins
// an instance that doesn't hold it already.
type joinPlan struct {
	prefab sim.PrefabID     // its species; 0: the players' prefab
	placed bool             // at at; otherwise at the next spawn point
	at     sim.Spawn        //
	bag    *sim.BagContents // its run's bag and gold (since 2026-12-28); nil: empty
	// faction is its run's faction (since 2026-12-28, prepared; 0: none).
	faction uint8
}

// place decides which instance tab c goes to, and where in it, in this
// order: where its player's Character is now (it reconnects within its 60
// s); where it was last saved here or travelled to (recent); where its sheet
// says it was saved; the starting map, for a character never saved; the
// open world. A map that can't be loaded sends it to the open world.
func (r *realm) place(c *client) (*instance, joinPlan) {
	r.mu.Lock()
	inst := r.presence[c.userID]
	recent, hasRecent := r.recent[c.stateKey()]
	r.mu.Unlock()
	if inst != nil && !inst.ended() {
		return inst, joinPlan{} // its Character is there: it takes it back where it stands
	}

	var st savedState
	found := false
	switch {
	case hasRecent && time.Since(recent.at) < recentFor:
		st, found = recent.state, true
	case c.sheet != nil:
		st, found = c.sheet.saved()
		if !found && c.sheet.StartingMap != nil {
			st, found = savedState{V: savedStateVersion, Map: *c.sheet.StartingMap}, true
		}
	}
	if !found {
		return r.planned(r.world.Load(), c, savedState{})
	}
	target, err := r.instanceFor(st.Map, c.userID)
	if err != nil {
		log.Printf("realm %d: account %s goes to the open world: %v", r.id, c.userID, err)
		return r.planned(r.world.Load(), c, savedState{})
	}
	return target, r.plan(target, c, st)
}

// planned is place's answer for instance inst and state st.
func (r *realm) planned(inst *instance, c *client, st savedState) (*instance, joinPlan) {
	return inst, r.plan(inst, c, st)
}

// plan works out where and as what c's Character appears in inst, for state
// st: where it was saved, if that is this map and the body fits there (the
// map may have been edited since); else the area it travelled to; else the
// spawn points. Content never changes, so reading it from a tab's goroutine
// is safe.
func (r *realm) plan(inst *instance, c *client, st savedState) joinPlan {
	content := inst.content
	var plan joinPlan
	if c.sheet != nil {
		plan.bag = r.bagFor(c).bagOf(content)
		plan.faction = c.sheet.Faction
		leader := c.sheet.leader() // the character its player controls: the first of its party
		if id, ok := content.PrefabNamed(leader); ok && content.Prefab(id).Control != nil {
			plan.prefab = id
		} else if leader != "" {
			log.Printf("realm %d: map %q has no playable prefab %q for account %s; it plays %q", r.id, inst.played.name, leader, c.userID, sim.PlayerPrefab)
		}
	}
	species := plan.prefab
	if species == 0 {
		species = content.Character
	}
	if st.Map != int64(inst.played.id) {
		return plan
	}
	switch {
	case st.Placed:
		at := st.spawnOf()
		if content.Fits(species, at.Pos, at.Heading) {
			plan.placed, plan.at = true, at
		}
	case st.Arrival != "":
		if a, ok := content.AreaNamed(st.Arrival); ok {
			plan.placed, plan.at = true, content.Areas[a].Arrival(physics.Angle(st.Heading))
		}
	}
	return plan
}

// instanceFor returns the instance a player of account goes to on map mapID,
// opening it if needed: the open world for the realm's world map (and for 0,
// the built-in Z), else a copy of the map, by its kind.
func (r *realm) instanceFor(mapID int64, account string) (*instance, error) {
	if mapID == 0 || mapID == r.worldMapID() {
		return r.world.Load(), nil
	}
	m, err := r.mapOf(mapID)
	if err != nil {
		return nil, err
	}
	if m.kind == kindWorld {
		// A realm has one open world: a world map that isn't this realm's
		// (saved before another was chosen, or another realm's) sends its
		// players to this realm's (Claude's default, 2026-12-28).
		return r.world.Load(), nil
	}
	key := copyKey{mapID: mapID}
	if m.kind == kindStory || m.kind == kindInstance {
		key.owner = account // a copy of its own
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if inst := r.copies[key]; inst != nil && !inst.ended() {
		return inst, nil
	}
	if have, ok := r.loaded[mapID]; ok {
		m = have // the newest version known, should it have changed meanwhile
	} else {
		r.loaded[mapID] = m // the watch forgot it, unused, a moment ago
	}
	inst := r.openInstance(temporary, key.owner, m)
	r.copies[key] = inst
	return inst, nil
}

// mapOf returns map id as loaded for copies, asking exodustWeb the first time.
// The copies' watch (watchCopies) keeps it current.
func (r *realm) mapOf(id int64) (playedMap, error) {
	r.mu.Lock()
	m, ok := r.loaded[id]
	r.mu.Unlock()
	if ok {
		return m, nil
	}
	m, _, err := r.src.fetchMap(id, "")
	if err != nil {
		return playedMap{}, err
	}
	r.mu.Lock()
	if have, ok := r.loaded[id]; ok {
		m = have // someone else loaded it meanwhile: one version for everyone
	} else {
		r.loaded[id] = m
	}
	r.mu.Unlock()
	return m, nil
}

// watchCopies asks exodustWeb every mapCheckEvery whether a map that copies
// play changed; a new version replaces them: everyone in them is saved and
// reconnects into the new version, where they were. Maps no copy plays any
// more are forgotten. It runs for as long as the server does.
func (r *realm) watchCopies() {
	ticker := time.NewTicker(mapCheckEvery)
	defer ticker.Stop()
	for range ticker.C {
		r.mu.Lock()
		ids := make([]int64, 0, len(r.loaded))
		for id := range r.loaded {
			used := false
			for key, inst := range r.copies {
				if key.mapID == id && !inst.ended() {
					used = true
				}
			}
			if used {
				ids = append(ids, id)
			} else {
				delete(r.loaded, id)
			}
		}
		r.mu.Unlock()
		slices.Sort(ids)

		for _, id := range ids {
			r.mu.Lock()
			current := r.loaded[id]
			r.mu.Unlock()
			fetched, unchanged, err := r.src.fetchMap(id, current.etag)
			switch {
			case err != nil, unchanged:
				continue // couldn't ask, or nothing changed: keep playing
			case fetched.sameVersion(current):
				r.mu.Lock()
				current.etag, current.nextStory = fetched.etag, fetched.nextStory
				r.loaded[id] = current
				r.mu.Unlock()
				continue
			}
			log.Printf("realm %d: map %q (id %d) has a new version; its copies reload", r.id, fetched.name, id)
			r.mu.Lock()
			r.loaded[id] = fetched
			var old []*instance
			for key, inst := range r.copies {
				if key.mapID == id {
					old = append(old, inst)
					delete(r.copies, key)
				}
			}
			r.mu.Unlock()
			for _, inst := range old {
				inst.close(closeMapChanged, "the map changed")
			}
		}
	}
}

// replace swaps the open world for a new instance playing m. The new instance
// starts first and becomes the one new tabs enter; then the old one saves
// everyone in it and closes, disconnecting them with closeMapChanged. Their
// browsers reconnect and land in the new map where they were, if they fit.
func (r *realm) replace(m playedMap) {
	r.mu.Lock()
	old := r.world.Swap(r.openInstance(openWorld, "", m))
	r.mu.Unlock()
	// Never while holding r.mu: its loop takes it to save. Another map
	// chosen for the realm: everyone goes to the new one's spawn points (a
	// new version of the same map: they stay where they are).
	var remap int64
	if old.played.id != m.id {
		remap = int64(m.id)
	}
	old.closeTo(closeMapChanged, "the map changed", remap)
}

// closeAll ends every instance, the open world last: the server is stopping.
// Each saves everyone in it first.
func (r *realm) closeAll(code websocket.StatusCode, reason string) {
	r.mu.Lock()
	var all []*instance
	for _, inst := range r.copies {
		all = append(all, inst)
	}
	r.mu.Unlock()
	for _, inst := range all {
		inst.close(code, reason)
	}
	r.world.Load().close(code, reason)
}

// dropCopy forgets copy inst: it closed itself, empty.
func (r *realm) dropCopy(inst *instance) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for key, other := range r.copies {
		if other == inst {
			delete(r.copies, key)
		}
	}
}

// setPresence records that account's Character, of faction, is in inst.
func (r *realm) setPresence(account string, faction uint8, inst *instance) {
	r.mu.Lock()
	r.presence[account] = inst
	r.factions[account] = faction
	r.balance()
	r.mu.Unlock()
}

// clearPresence records that account's Character left inst (unless it is
// already somewhere else).
func (r *realm) clearPresence(account string, inst *instance) {
	r.mu.Lock()
	if r.presence[account] == inst {
		delete(r.presence, account)
		delete(r.factions, account)
		r.balance()
	}
	r.mu.Unlock()
}

// balance works out the factions' loot bonuses from who is online in the realm (sim.FactionBonus;
// Sergio, 2026-12-28: the smaller faction gets up to 2x, at 80-20) and, when they changed, hands
// them to the instances. The caller holds r.mu.
func (r *realm) balance() {
	b := bonuses(r.factions)
	if b == r.lastBonus {
		return
	}
	r.lastBonus = b
	r.bonus.Store(&b)
}

// bonuses is each faction's loot bonus, given each present account's faction.
func bonuses(factions map[string]uint8) [sim.MaxFactions]physics.Fixed {
	var online [sim.MaxFactions]int
	for _, f := range factions {
		if int(f) < sim.MaxFactions {
			online[f]++
		}
	}
	var b [sim.MaxFactions]physics.Fixed
	for f := 1; f < sim.MaxFactions; f++ {
		b[f] = sim.FactionBonus(online, uint8(f))
	}
	return b
}

// saveState keeps st as the newest state of the run seated in s, and sends it
// to be saved (if it is a run exodustWeb knows: the load bot's aren't). Called
// from instances' loops: it never waits.
func (r *realm) saveState(s seat, st savedState) {
	r.mu.Lock()
	r.recent[s.stateKey()] = recentState{state: st, at: time.Now()}
	// Forget what is old, now and then: one look over the map per save.
	if len(r.recent) > 4*len(r.presence)+64 {
		for key, rs := range r.recent {
			if time.Since(rs.at) > recentFor {
				delete(r.recent, key)
			}
		}
	}
	r.mu.Unlock()
	if s.run != 0 {
		r.saver.submit(result{Run: s.run, Session: s.session, Kind: "state", State: &st})
	}
}

// rememberBag keeps bag, carried by the Character of the run seated in s as it left an instance
// whose content is c, for its next appearance (recentBag). Called from instances' loops.
func (r *realm) rememberBag(s seat, c *sim.Content, bag sim.Bag) {
	if s.run == 0 {
		return // the load bot's: nothing is saved, so nothing to wait for
	}
	sheet := runSheet{Gold: bag.Gold, BankGold: bag.Bank, WarTokens: bag.WarTokens}
	for k, slot := range bag.Slots {
		if slot.Item != 0 && slot.Count > 0 {
			sheet.Bag = append(sheet.Bag, itemFact{ID: itemIDText(slot.ID), Item: c.Items[slot.Item-1].Name, Count: int(slot.Count), Slot: k})
		}
	}
	r.mu.Lock()
	r.bags[s.stateKey()] = recentBag{sheet: sheet, at: time.Now()}
	if len(r.bags) > 4*len(r.presence)+64 { // forget what is old, now and then
		for key, rb := range r.bags {
			if time.Since(rb.at) > recentFor {
				delete(r.bags, key)
			}
		}
	}
	r.mu.Unlock()
}

// bagFor is what c's Character carries in: the bag it last left an instance here with, if that
// was lately (recentFor), else its sheet's. c has a sheet.
func (r *realm) bagFor(c *client) runSheet {
	r.mu.Lock()
	rb, ok := r.bags[c.stateKey()]
	r.mu.Unlock()
	if ok && time.Since(rb.at) < recentFor {
		return rb.sheet
	}
	return *c.sheet
}

// saveFact sends a fact about the run seated in s to be saved (gold, an item: plan step 22, part
// 7). The load bot's aren't. Called from instances' loops: it never waits.
func (r *realm) saveFact(s seat, fact result) {
	if s.run != 0 {
		fact.Run, fact.Session = s.run, s.session
		r.saver.submit(fact)
	}
}
