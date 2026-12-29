package sim

import (
	"testing"

	"exodust/server/physics"
)

// Tests of plan step 22's interactions and scripts (events.go, scripts.go;
// ../GAMEPLAY.md, parts 3 and 4), written by Claude on 2026-12-28 for Sergio
// to run. They play on the test Z (sim_test.go): the first Character appears
// in the middle of cell 0,0, at (-3, +1.5) m, facing south.

// contentWith is the test Z with the built-in prefabs and a door (a static
// box E reaches, prompt "Open"), with extra prefabs, placed entities and areas.
func contentWith(t *testing.T, placed []PlacementSpec, areas []AreaSpec, prefabs ...PrefabSpec) *Content {
	t.Helper()
	door := PrefabSpec{
		Name: "door",
		Body: &BodySpec{Mode: "static"},
		Collider: &ColliderSpec{Shape: "box", WestMM: -500, EastMM: 500, SouthMM: -100, NorthMM: 100, TopMM: 2000,
			Layer: "prop", CollidesWith: []string{"character"}, Active: true},
		Interactable: &InteractableSpec{Prompt: "Open", ReachMM: 2000, Enabled: true},
	}
	c, err := NewContent(ContentSpec{
		Level:   testLevel,
		Prefabs: append(append(builtinPrefabs(), door), prefabs...),
		Spawns:  testZ.spawns,
		Placed:  placed,
		Areas:   areas,
		MapID:   7,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// tickEvents ticks s on content c with inputs, and returns this tick's events.
func tickEvents(c *Content, s *State, inputs ...Input) []Event {
	Tick(c, s, inputs)
	return s.Events
}

// eventsOf returns the events of kind k among evs.
func eventsOf(evs []Event, k EventKind) []Event {
	var out []Event
	for _, ev := range evs {
		if ev.Kind == k {
			out = append(out, ev)
		}
	}
	return out
}

func TestAnAreaSeesWhoComesAndGoes(t *testing.T) {
	c := contentWith(t, nil, []AreaSpec{{Name: "pad", Kind: "trigger", Shape: "circle", XMM: -3000, YMM: 1500, RadiusMM: 1000}})
	s := NewState(c)
	evs := tickEvents(c, s, Input{Kind: Join, Player: 1})
	if got := eventsOf(evs, EventEnter); len(got) != 1 || got[0].Area != 0 || got[0].Player != 1 {
		t.Fatalf("joining inside the pad: enter events %+v, want one for player 1 in area 0", got)
	}
	if got := tickEvents(c, s); len(got) != 0 {
		t.Fatalf("standing still in it: events %+v, want none", got)
	}
	// Walk south, away from the pad's middle, until the wall at y = 0 stops it.
	tickEvents(c, s, Input{Kind: Hold, Player: 1, Keys: KeyForward, Yaw: physics.HalfTurn})
	left := false
	for range 60 {
		if len(eventsOf(tickEvents(c, s), EventLeave)) == 1 {
			left = true
			break
		}
	}
	if !left {
		t.Fatalf("walking 1.25 m south out of a 1 m circle: no leave event (at %v)", s.Events)
	}
}

func TestEInteractsWithWhatIsInFront(t *testing.T) {
	// The door 1 m south of where the Character appears, facing south.
	c := contentWith(t, []PlacementSpec{{Prefab: "door", XMM: -3000, YMM: 500, HeadingMilliDeg: 180_000}}, nil)
	s := NewState(c)
	tickEvents(c, s, Input{Kind: Join, Player: 1})
	evs := tickEvents(c, s, Input{Kind: Hold, Player: 1, Pressed: KeyInteract, Yaw: physics.HalfTurn})
	got := eventsOf(evs, EventInteract)
	if len(got) != 1 || got[0].Other != PlacedEntity(0) || got[0].Player != 1 {
		t.Fatalf("E facing the door: interact events %+v, want one with entity %v", got, PlacedEntity(0))
	}

	// Turned to face north, the door is behind it: E reaches nothing.
	tickEvents(c, s, Input{Kind: Hold, Player: 1, Yaw: 0})
	for range 10 { // 720°/s: a half turn takes 8 ticks
		tickEvents(c, s)
	}
	if got := eventsOf(tickEvents(c, s, Input{Kind: Hold, Player: 1, Pressed: KeyInteract}), EventInteract); len(got) != 0 {
		t.Fatalf("E with the door behind: interact events %+v, want none", got)
	}
}

func TestATeleportMovesWhoEnters(t *testing.T) {
	// Stepping on the pad sends players to the exit, in cell 2,1: (3, -1.5) m.
	travel := []ScriptSpec{{When: "enter", Do: []ActionSpec{{Travel: &TravelSpec{Arrival: "exit"}}}}}
	c := contentWith(t, nil, []AreaSpec{
		{Name: "pad", Kind: "trigger", Shape: "circle", XMM: -3000, YMM: 1500, RadiusMM: 1000, Scripts: travel},
		{Name: "exit", Kind: "spawn", Shape: "rect", XMM: 3000, YMM: -1500, WidthMM: 2000, DepthMM: 2000},
	})
	s := NewState(c)
	tickEvents(c, s, Input{Kind: Join, Player: 1})
	at := posOf(t, s, 1)
	if want := (physics.Vec3{X: physics.FromMM(3000), Y: physics.FromMM(-1500)}); at.X != want.X || at.Y != want.Y {
		t.Fatalf("joining on the pad: at %v, want the exit's middle %v", at, want)
	}
}

func TestATravelToAnotherMapLeavesTheWorld(t *testing.T) {
	travel := []ScriptSpec{{When: "enter", Do: []ActionSpec{{Travel: &TravelSpec{Map: 12, Arrival: "from-town"}}}}}
	c := contentWith(t, nil, []AreaSpec{{Name: "portal", Kind: "trigger", Shape: "circle", XMM: -3000, YMM: 1500, RadiusMM: 1000, Scripts: travel}})
	s := NewState(c)
	evs := tickEvents(c, s, Input{Kind: Join, Player: 1})
	got := eventsOf(evs, EventTravel)
	if len(got) != 1 || got[0].Player != 1 {
		t.Fatalf("joining in the portal: travel events %+v, want one for player 1", got)
	}
	if act := c.Scripts[got[0].Script].Do[got[0].Action]; act.Map != 12 || act.Arrival != "from-town" {
		t.Fatalf("the travel names map %d, arrival %q; want 12, \"from-town\"", act.Map, act.Arrival)
	}
	if s.HasPlayer(1) {
		t.Fatal("a Character that travelled is still in this world")
	}
}

func TestATravelToThisMapNeedsItsArrival(t *testing.T) {
	_, err := NewContent(ContentSpec{
		Level: testLevel, Prefabs: builtinPrefabs(), Spawns: testZ.spawns, MapID: 7,
		Areas: []AreaSpec{{Name: "pad", Kind: "trigger", Shape: "circle", XMM: -3000, YMM: 1500, RadiusMM: 1000,
			Scripts: []ScriptSpec{{When: "enter", Do: []ActionSpec{{Travel: &TravelSpec{Map: 7, Arrival: "nowhere"}}}}}}},
	})
	if err == nil {
		t.Fatal("a teleport to an area this map doesn't have was accepted")
	}
}

func TestACharacterFitsOnTheFloorNotInAWall(t *testing.T) {
	c := testContent
	spawn := c.Spawns[0]
	if !c.Fits(c.Character, spawn.Pos, spawn.Heading) {
		t.Fatal("a Character doesn't fit where it spawns")
	}
	// Cell 1,0 (west of the second row) is empty: its edge with cell 0,0 is an
	// endless wall along y = 0, from x = -4.5 to -1.5. Half a body into it:
	inWall := physics.Vec3{X: physics.FromMM(-3000), Y: physics.FromMM(100)}
	if c.Fits(c.Character, inWall, spawn.Heading) {
		t.Fatal("a Character fits half inside the wall")
	}
}

func TestJoinPlacesTheCharacterAndItsSpecies(t *testing.T) {
	c := contentWith(t, nil, nil)
	at := Spawn{Pos: physics.Vec3{X: physics.FromMM(3000), Y: physics.FromMM(-1500)}, Heading: physics.QuarterTurn}
	s := NewState(c)
	tickEvents(c, s, Input{Kind: Join, Player: 1, Prefab: c.Character, Placed: true, At: at})
	tr, _ := characterOf(t, s, 1)
	if tr.Pos.X != at.Pos.X || tr.Pos.Y != at.Pos.Y || tr.Heading != at.Heading {
		t.Fatalf("joined at %v facing %v; want %v facing %v", tr.Pos, tr.Heading, at.Pos, at.Heading)
	}
}

func TestAHullOverlapsOnlyWhatIsInsideIt(t *testing.T) {
	box := physics.BoxMM(0, 1000, 0, 1000, 0, 1000)
	solid := physics.BoxSolid(box)
	if solid.Overlaps(physics.BoxMM(1000, 2000, 0, 1000, 0, 1000)) {
		t.Fatal("two boxes that only touch overlap")
	}
	if !solid.Overlaps(physics.BoxMM(500, 1500, 0, 1000, 0, 1000)) {
		t.Fatal("two boxes half inside each other don't overlap")
	}
}
