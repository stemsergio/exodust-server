package sim

import (
	"cmp"
	"slices"

	"exodust/server/physics"
)

// Events: what happened in a tick that scripts and the server react to (plan
// step 22, 2026-12-28; ../GAMEPLAY.md, parts 2 to 4). Phase 4 of the tick
// (notice, below) writes them into State.Events, which the next tick empties,
// always in the same order for the same state and inputs:
//
//   - who entered and who left each of the map's areas and each zone entity
//     (an entity whose collider has its zone switch on): known bug 9's first
//     option in ../MAPS.md. Who is inside each one is kept in the state, and
//     the events are worked out from what changed since the tick before, so
//     "who is in the goal now" and "who just came in" always agree. A body is
//     in an area when its origin, under its middle, is (seen from above, every
//     height); in a zone when its body overlaps the zone's, as physics
//     reports. Only driven entities count, Characters and NPCs (Claude's
//     defaults in ../MAPS.md).
//   - who interacted with what: a driven body on the ground whose driver
//     pressed E, with the nearest interactable entity within reach in front of
//     it.
//   - for the server (scripts.go and sim.go): a player's Character removed
//     for good, and a player travelling to another map.

// EventKind says what an Event is about.
type EventKind uint8

const (
	EventEnter    EventKind = iota + 1 // Entity came into Area (or zone entity Other)
	EventLeave                         // Entity left Area (or zone entity Other), or one of them is gone
	EventInteract                      // Entity interacted with Other (E)
	EventRemoved                       // Player's Character left the world for good (its 60 s ran out); Pos and Heading: where it last stood
	EventTravel                        // Player's Character left for another map (scripts.go); Script and Action: the travel action; Pos and Heading: where it stood
	EventDied                          // Entity died (life.go); Other: the first player-driven entity that hurt it
	EventGold                          // Player's run's gold changed (life.go, loot.go): Gold carried, Bank banked, both as changes
	EventItem                          // Player's bag's slot Slot now holds Stack (loot.go): the server saves the stack as it is now
)

// NoArea is Event.Area when the event is not about an area.
const NoArea int32 = -1

// Event is one thing that happened in a tick.
type Event struct {
	Kind    EventKind
	Player  PlayerID // the player whose Character it is about; 0: an NPC, or no one
	Entity  EntityID // who: the Character or NPC
	Other   EntityID // what: the zone entity, or what it interacted with; 0: none
	Area    int32    // which of Content.Areas; NoArea: none
	Pos     physics.Vec3
	Heading physics.Angle

	// EventTravel: the action that sent it, Content.Scripts[Script].Do[Action].
	Script, Action int32

	// EventGold: the changes of the carried gold, the bank and the WarTokens; EventItem: the
	// slot, and what it holds now (Count 0: empty).
	Gold, Bank int64
	WarTokens  int64
	Slot       int32
	Stack      Slot
}

// stay is one driven entity inside one area or zone, as the state keeps it
// from one tick to the next. Sorted by area, then zone, then entity.
type stay struct {
	area   int32    // index into Content.Areas; NoArea for a zone entity
	zone   EntityID // the zone entity; 0 for an area
	entity EntityID
}

func compareStays(a, b stay) int {
	if c := cmp.Compare(a.area, b.area); c != 0 {
		return c
	}
	if c := cmp.Compare(a.zone, b.zone); c != 0 {
		return c
	}
	return cmp.Compare(a.entity, b.entity)
}

// interactReach is how far a prefab's Interactable reaches when its design
// doesn't say: 2 m, origin to origin. interactCone is how far to either side
// of where a body faces something counts as in front of it: 60°, whose cosine
// is one half (Claude's defaults, 2026-12-28, ../GAMEPLAY.md).
const interactReachMM = 2_000

// notice is phase 4's first half: it works out who is inside each area and
// zone now, adds an EventEnter or EventLeave for every change since the tick
// before, then an EventInteract for each driver who pressed E by something
// it can reach. It reads the contacts the physics step of this tick left in
// the scratch space (move.go).
func notice(c *Content, s *State) {
	now := s.scratch.stays[:0]

	// Areas: each driven body's origin against the areas around it.
	for r := range s.controls.rows {
		i := s.controls.owners[r]
		sl := &s.slots[i]
		id := makeID(i, sl.gen)
		pos := s.transforms.rows[sl.rows[transformKind]].Pos
		for _, a := range c.areaCells.near(pos) {
			if c.Areas[a].Contains(pos) {
				now = append(now, stay{area: a, entity: id})
			}
		}
	}

	// Zones: the overlaps physics reported this step, between a zone and a
	// driven body. A pair may come once per step; duplicates go below.
	owners := s.scratch.owners
	for _, ct := range s.scratch.contacts {
		if ct.B == physics.NoBody {
			continue
		}
		a, b := owners[ct.A], owners[ct.B]
		za, zb := s.isZone(a), s.isZone(b)
		switch {
		case za && !zb && s.slots[b].rows[controlKind] >= 0:
			now = append(now, stay{area: NoArea, zone: makeID(a, s.slots[a].gen), entity: makeID(b, s.slots[b].gen)})
		case zb && !za && s.slots[a].rows[controlKind] >= 0:
			now = append(now, stay{area: NoArea, zone: makeID(b, s.slots[b].gen), entity: makeID(a, s.slots[a].gen)})
		}
	}
	slices.SortFunc(now, compareStays)
	now = slices.Compact(now)

	// The changes, in order: walk both sorted lists together.
	before := s.inside
	i, j := 0, 0
	for i < len(before) || j < len(now) {
		switch {
		case j == len(now) || i < len(before) && compareStays(before[i], now[j]) < 0:
			s.Events = append(s.Events, s.stayEvent(EventLeave, before[i]))
			i++
		case i == len(before) || compareStays(before[i], now[j]) > 0:
			s.Events = append(s.Events, s.stayEvent(EventEnter, now[j]))
			j++
		default:
			i++
			j++
		}
	}
	// Keep now as the state's, and the old list as the next tick's work space.
	s.inside, s.scratch.stays = now, before[:0]

	interact(c, s)
}

// isZone reports whether the entity in slot i has a collider whose zone
// switch is on.
func (s *State) isZone(i uint32) bool {
	r := s.slots[i].rows[colliderKind]
	return r >= 0 && s.colliders.rows[r].Zone
}

// stayEvent is the event of a stay beginning or ending: the entity, where it
// is, and its player.
func (s *State) stayEvent(kind EventKind, st stay) Event {
	ev := Event{Kind: kind, Entity: st.entity, Other: st.zone, Area: st.area}
	if sl, ok := s.slotOf(st.entity); ok {
		tr := &s.transforms.rows[sl.rows[transformKind]]
		ev.Pos, ev.Heading = tr.Pos, tr.Heading
		if c := sl.rows[controlKind]; c >= 0 {
			ev.Player = s.controls.rows[c].Player
		}
	}
	return ev
}

// interact adds an EventInteract for every driver who pressed E (a press
// waits in the input buffer, as Space's does) while its body stands on the
// ground, with the nearest interactable entity whose reach takes in the
// body's origin and that stands within 60° of where the body faces. In the
// air the press waits: a jump is committed. Nothing in reach: the press is
// used and nothing happens (later, E attacks then).
func interact(c *Content, s *State) {
	if len(s.interactables.rows) == 0 {
		// Nothing to interact with: presses still go, as below.
		for r := range s.controls.rows {
			takePress(&s.controls.rows[r], KeyInteract, s.Counter)
		}
		return
	}
	for r := range s.controls.rows {
		ctl := &s.controls.rows[r]
		i := s.controls.owners[r]
		sl := &s.slots[i]
		if m := sl.rows[moverKind]; m >= 0 && s.movers.rows[m].Airborne {
			continue // in the air: the press waits in the buffer until it lands
		}
		if id := makeID(i, sl.gen); s.isDead(id) || s.hasStatus(c, id, c.stunned) {
			takePress(ctl, KeyInteract, s.Counter) // dead or stunned: the press is lost
			continue
		}
		if !takePress(ctl, KeyInteract, s.Counter) {
			continue
		}
		tr := &s.transforms.rows[sl.rows[transformKind]]
		if target, ok := s.nearestInteractable(i, tr); ok {
			s.Events = append(s.Events, Event{
				Kind: EventInteract, Player: ctl.Player, Entity: makeID(i, sl.gen), Other: target,
				Area: NoArea, Pos: tr.Pos, Heading: tr.Heading,
			})
		}
	}
}

// nearestInteractable returns the interactable entity, enabled, other than
// the one in slot self, that the body at tr can reach and faces: its origin
// within the interactable's reach of the body's, and within 60° of the body's
// heading seen from above (anything right above or below counts as in
// front). The nearest wins; at the same distance, the lower entity id.
func (s *State) nearestInteractable(self uint32, tr *Transform) (EntityID, bool) {
	facing := physics.HeadingDir(tr.Heading)
	var best EntityID
	var bestDist physics.Fixed
	found := false
	for r := range s.interactables.rows {
		it := &s.interactables.rows[r]
		i := s.interactables.owners[r]
		if i == self || !it.Enabled {
			continue
		}
		sl := &s.slots[i]
		d := s.transforms.rows[sl.rows[transformKind]].Pos.Sub(tr.Pos)
		dist := d.Length()
		if dist > it.Reach {
			continue
		}
		flat := physics.Vec3{X: d.X, Y: d.Y}
		if across := flat.Length(); across > 0 {
			// In front: the part of flat along the heading is at least half of
			// flat's length, cos 60°.
			if along := physics.MulUnit(flat.X, facing.X) + physics.MulUnit(flat.Y, facing.Y); 2*along < across {
				continue
			}
		}
		id := makeID(i, sl.gen)
		if !found || dist < bestDist || dist == bestDist && id < best {
			best, bestDist, found = id, dist, true
		}
	}
	return best, found
}
