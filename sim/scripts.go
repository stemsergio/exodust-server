package sim

import (
	"errors"
	"fmt"

	"exodust/server/physics"
)

// Scripts: the world rules a map configures from data (plan step 22,
// 2026-12-28; ../GAMEPLAY.md, part 4, and ../ARCHITECTURE.md, section 10).
// Sergio chose that day: scripts are data from a fixed vocabulary the engine
// knows, like Source's entity inputs and outputs or Warcraft III's triggers,
// and they live on what sets them off: a placed entity or an area of the map,
// with a prefab giving its entities default scripts that a placement may
// replace. Each script says:
//
//   - when: the event it waits for: "enter" and "leave" (an area, or a zone
//     entity), "interact" (an entity E reaches);
//   - who: who may set it off: "players" (the default: Characters players
//     drive), "npcs" (entities no player drives) or "anyone";
//   - do: its actions, in order. The first is "travel": to another map, the
//     player's Character leaves this world and the server sends its player
//     there (EventTravel); to this map, a teleport, done here.
//
// They run inside the tick, in phase 4, right after the events (events.go):
// deterministic, like every other rule. A new kind of event or action is new
// code here and a new field in the editors.

// The limits of scripts (exodustWeb's MapRules has the same ones).
const (
	MaxScriptsPerThing = 8 // on one entity, area or prefab
	MaxActions         = 8 // in one script
)

// ScriptWhen is the event a script waits for.
type ScriptWhen uint8

const (
	WhenEnter ScriptWhen = iota + 1
	WhenLeave
	WhenInteract
)

// ScriptWho is who may set a script off.
type ScriptWho uint8

const (
	WhoPlayers ScriptWho = iota + 1 // Characters players drive
	WhoNPCs                         // entities with a Control that no player drives
	WhoAnyone
)

// ActionKind says what an action does.
type ActionKind uint8

const (
	ActionTravel ActionKind = iota + 1
	ActionEffect            // since 2026-12-28 (part 6): an effect on whoever set the script off
)

// NextStory is Action.Map for "the next story map": the story map with the
// smallest story number above this map's (the server knows which).
const NextStory int64 = -1

// Script is one script, compiled: numbers, and the arrival's name for the
// server.
type Script struct {
	When ScriptWhen
	Who  ScriptWho
	Do   []Action
}

// Action is one thing a script does.
type Action struct {
	Kind ActionKind

	// Travel: Map is exodustWeb's id of the map to go to; 0, or this map's
	// own id, is this map (a teleport); NextStory, the next story map.
	// Arrival is the name of one of its areas of kind spawn ("": its spawn
	// points); for this map, ArrivalArea is that area (NoArea: the spawn
	// points).
	Map         int64
	Arrival     string
	ArrivalArea int32

	// Effect: its place in Content.Effects.
	Effect int32
}

// ScriptSpec is a script as designed (exodustWeb's map and prefab documents).
type ScriptSpec struct {
	When string // "enter", "leave" or "interact"
	Who  string // "players" ("": the same), "npcs" or "anyone"
	Do   []ActionSpec
}

// ActionSpec is one action as designed: exactly one of its fields is set.
type ActionSpec struct {
	Travel *TravelSpec
	Effect string // an effect's name (since 2026-12-28)
}

// TravelSpec is a travel as designed: to map Map (exodustWeb's id; 0: this
// map) or, with NextStory, to the next story map; arriving in its area called
// Arrival ("": at its spawn points).
type TravelSpec struct {
	Map       int64
	NextStory bool
	Arrival   string
}

// compileScripts checks specs (what, for errors) and adds them to
// c.Scripts, returning their indices. onArea: they sit on an area, which E
// can't reach. Areas must be in c already: a travel to this map must arrive
// in one of them.
func (c *Content) compileScripts(what string, specs []ScriptSpec, onArea bool) ([]int32, error) {
	if len(specs) > MaxScriptsPerThing {
		return nil, fmt.Errorf("%s has %d scripts; at most %d", what, len(specs), MaxScriptsPerThing)
	}
	var out []int32
	for k, ss := range specs {
		where := fmt.Sprintf("%s, script %d", what, k+1)
		sc := Script{}
		switch ss.When {
		case "enter":
			sc.When = WhenEnter
		case "leave":
			sc.When = WhenLeave
		case "interact":
			if onArea {
				return nil, fmt.Errorf("%s: an area can't be interacted with; its scripts wait for enter or leave", where)
			}
			sc.When = WhenInteract
		default:
			return nil, fmt.Errorf("%s: there is no event %q: it is enter, leave or interact", where, ss.When)
		}
		switch ss.Who {
		case "", "players":
			sc.Who = WhoPlayers
		case "npcs":
			sc.Who = WhoNPCs
		case "anyone":
			sc.Who = WhoAnyone
		default:
			return nil, fmt.Errorf("%s: there is no %q: who is players, npcs or anyone", where, ss.Who)
		}
		if len(ss.Do) == 0 || len(ss.Do) > MaxActions {
			return nil, fmt.Errorf("%s does %d things; it does 1 to %d", where, len(ss.Do), MaxActions)
		}
		for a, as := range ss.Do {
			act, err := c.compileAction(as)
			if err != nil {
				return nil, fmt.Errorf("%s, action %d: %w", where, a+1, err)
			}
			sc.Do = append(sc.Do, act)
		}
		c.Scripts = append(c.Scripts, sc)
		out = append(out, int32(len(c.Scripts)-1))
	}
	return out, nil
}

// compileAction checks one action and compiles it.
func (c *Content) compileAction(as ActionSpec) (Action, error) {
	if as.Effect != "" && as.Travel == nil {
		e, ok := c.EffectNamed(as.Effect)
		if !ok {
			return Action{}, fmt.Errorf("there is no effect %q", as.Effect)
		}
		return Action{Kind: ActionEffect, Effect: int32(e)}, nil
	}
	t := as.Travel
	if t == nil || as.Effect != "" {
		return Action{}, errors.New("it does nothing this server knows: an action is a travel or an effect")
	}
	act := Action{Kind: ActionTravel, Map: t.Map, Arrival: t.Arrival, ArrivalArea: NoArea}
	switch {
	case t.NextStory:
		act.Map = NextStory
	case t.Map < 0:
		return Action{}, fmt.Errorf("there is no map %d", t.Map)
	}
	if t.Arrival != "" && !isName(t.Arrival) {
		return Action{}, fmt.Errorf("an arrival names an area: %q is not a name", t.Arrival)
	}
	if act.Map == 0 || act.Map == c.MapID {
		// This map: a teleport, whose arrival is one of the areas here.
		act.Map = 0
		if t.Arrival != "" {
			a, ok := c.AreaNamed(t.Arrival)
			if !ok {
				return Action{}, fmt.Errorf("this map has no area %q to arrive in", t.Arrival)
			}
			if c.Areas[a].Kind != AreaSpawn {
				return Action{}, fmt.Errorf("area %q is not of kind spawn: a travel arrives only in those", t.Arrival)
			}
			act.ArrivalArea = a
		}
	}
	return act, nil
}

// scriptsOf returns the scripts of entity id: its placement's own, if the map
// placed it and gave it some (it is PlacedEntity(i) while it lives), or else
// its prefab's.
func (c *Content) scriptsOf(s *State, id EntityID) []int32 {
	sl, ok := s.slotOf(id)
	if !ok {
		return nil
	}
	if i := id.slot(); id.gen() == firstGen && int(i) < len(c.Placed) && c.Placed[i].OwnScripts {
		return c.Placed[i].Scripts
	}
	return c.Prefab(sl.prefab).Scripts
}

// runScripts is phase 4's second half: every event of this tick (the ones
// notice added) sets off the scripts of what it happened to, in the events'
// order, each script's actions in order.
func runScripts(c *Content, s *State) {
	if len(c.Scripts) == 0 {
		return
	}
	n := len(s.Events) // the actions below may add events; those set nothing off
	for e := 0; e < n; e++ {
		ev := s.Events[e]
		var when ScriptWhen
		var on []int32
		switch ev.Kind {
		case EventEnter, EventLeave:
			when = WhenEnter
			if ev.Kind == EventLeave {
				when = WhenLeave
			}
			if ev.Area != NoArea {
				on = c.Areas[ev.Area].Scripts
			} else {
				on = c.scriptsOf(s, ev.Other)
			}
		case EventInteract:
			when, on = WhenInteract, c.scriptsOf(s, ev.Other)
		default:
			continue
		}
		for _, k := range on {
			sc := &c.Scripts[k]
			if sc.When != when || !s.mayTrigger(sc.Who, ev.Entity) {
				continue
			}
			for a := range sc.Do {
				if !s.act(c, ev.Entity, k, int32(a)) {
					break // the entity is gone (it travelled): its script ends
				}
			}
		}
	}
}

// mayTrigger reports whether entity id, alive, is one that who lets set a
// script off.
func (s *State) mayTrigger(who ScriptWho, id EntityID) bool {
	if s.isDead(id) {
		// A body sets nothing off (final check, 2026-12-28): a dead player's body sliding
		// through a door would travel, and come back to life on the other map.
		return false
	}
	ctl := component(s, &s.controls, controlKind, id)
	switch who {
	case WhoPlayers:
		return ctl != nil && ctl.Player != 0
	case WhoNPCs:
		return ctl != nil && ctl.Player == 0
	case WhoAnyone:
		_, ok := s.slotOf(id)
		return ok
	}
	return false
}

// act does action a of script k to entity id. It returns false if the entity
// is gone afterwards (it travelled to another map).
func (s *State) act(c *Content, id EntityID, k, a int32) bool {
	act := &c.Scripts[k].Do[a]
	switch act.Kind {
	case ActionEffect:
		s.applyEffect(c, id, int(act.Effect), 0) // a script's effect is the world's: no one's damage
		return true
	case ActionTravel:
		if act.Map == 0 {
			s.teleport(c, id, act.ArrivalArea)
			return true
		}
		// Another map: only a player's Character goes; anything else stays.
		ctl := component(s, &s.controls, controlKind, id)
		if ctl == nil || ctl.Player == 0 {
			return true
		}
		ev := Event{Kind: EventTravel, Player: ctl.Player, Entity: id, Area: NoArea, Script: k, Action: a}
		if tr := component(s, &s.transforms, transformKind, id); tr != nil {
			ev.Pos, ev.Heading = tr.Pos, tr.Heading
		}
		s.Events = append(s.Events, ev)
		s.depart(ctl.Player, id)
		delete(s.players, ctl.Player)
		s.despawn(id)
		return false
	}
	return true
}

// teleport puts entity id in area a of this map (NoArea: at a spawn point,
// picked by its slot), standing still, as the world edge does.
func (s *State) teleport(c *Content, id EntityID, a int32) {
	sl, ok := s.slotOf(id)
	if !ok {
		return
	}
	tr := &s.transforms.rows[sl.rows[transformKind]]
	to := c.Spawns[int(id.slot())%len(c.Spawns)]
	if a != NoArea {
		to = c.Areas[a].Arrival(tr.Heading)
	}
	tr.Pos, tr.Heading = to.Pos, to.Heading
	if b := sl.rows[bodyKind]; b >= 0 {
		s.bodies.rows[b].Vel = physics.Vec3{}
	}
	if m := sl.rows[moverKind]; m >= 0 {
		s.movers.rows[m].Grounded, s.movers.rows[m].Airborne = true, false
	}
	// Its driver's yaw stays as the driver sent it (Control.Yaw): a player's
	// camera doesn't jump, so on the ground the body soon turns back to it.
	// A travel to another map starts a new camera where the body faces.
}
