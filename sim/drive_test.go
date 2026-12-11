package sim

import (
	"testing"

	"exodust/server/physics"
)

// Brains drive entities no player drives, with the same Hold inputs players
// send, addressed to the entity (plan step 7). The brains themselves run in
// the server (cmd/server/brains.go); these tests check sim's side.

// guardSpec is an NPC prefab: the built-in Character on the "npc" layer.
func guardSpec() PrefabSpec {
	guard := builtinPrefabs()[0] // fresh pointers on every call: changing them touches nothing else
	guard.Name = "guard"
	collider := *guard.Collider
	collider.Layer = "npc"
	guard.Collider = &collider
	return guard
}

// guardedState returns a world on the test Z with a guard in the middle of
// cell 0,0, at (-3, +1.5) m, facing south, and its content.
func guardedState(t *testing.T) (*Content, *State) {
	t.Helper()
	spec := validSpec()
	spec.Prefabs = append(spec.Prefabs, guardSpec())
	spec.Placed = []PlacementSpec{{Prefab: "guard", XMM: -3000, YMM: 1500, HeadingMilliDeg: 180_000}}
	c := mustContent(t, spec)
	return c, NewState(c)
}

func TestPlacedEntitiesGetTheirPlacedIDs(t *testing.T) {
	spec := validSpec()
	spec.Placed = []PlacementSpec{
		{Prefab: "garden-chair", XMM: -3000, YMM: 1500, HeadingMilliDeg: 180_000},
		{Prefab: "garden-chair", XMM: 3000, YMM: -1500, HeadingMilliDeg: 180_000},
	}
	c := mustContent(t, spec)
	s := NewState(c)
	for i, p := range c.Placed {
		v, ok := s.View(PlacedEntity(i))
		if !ok || v.Pos != p.Pos || v.Prefab != p.Prefab {
			t.Errorf("placement %d: PlacedEntity names %+v (found %v), want the entity at %v", i, v, ok, p.Pos)
		}
	}
}

func TestABrainDrivesAnNPC(t *testing.T) {
	c, s := guardedState(t)
	guard := PlacedEntity(0)
	// Looking east, "forward" walks east, as the brains walk: into cell 0,1,
	// which is floor.
	Tick(c, s, []Input{{Kind: Hold, Entity: guard, Keys: KeyForward, Yaw: physics.QuarterTurn}})
	for range 30 {
		Tick(c, s, nil)
	}
	v, ok := s.View(guard)
	if !ok {
		t.Fatal("the guard is gone")
	}
	if start := physics.FromMM(-3000); v.Pos.X < start+physics.FromMM(1000) || v.Pos.Y != physics.FromMM(1500) {
		t.Fatalf("after 1 s the guard is at %v, want over a metre east of x = -3 m, at y = 1.5 m", v.Pos)
	}
	if v.Heading != physics.QuarterTurn {
		t.Fatalf("the guard faces %d, want east (%d), where it looks", v.Heading, physics.QuarterTurn)
	}
}

func TestABrainCannotDriveAPlayersCharacter(t *testing.T) {
	s := joined(1)
	character := s.players[1]
	Tick(testContent, s, []Input{{Kind: Hold, Entity: character, Keys: KeyRight}})
	if _, ctl := characterOf(t, s, 1); ctl.Held != 0 {
		t.Fatalf("a brain's input reached player 1's Character: it holds %04b", ctl.Held)
	}
	// Not even while its player is away.
	Tick(testContent, s, []Input{{Kind: Leave, Player: 1}})
	Tick(testContent, s, []Input{{Kind: Hold, Entity: character, Keys: KeyRight}})
	if _, ctl := characterOf(t, s, 1); ctl.Held != 0 {
		t.Fatalf("a brain took over the Character of an absent player: it holds %04b", ctl.Held)
	}
}

func TestABrainCannotDriveWhatHasNoControl(t *testing.T) {
	s := NewState(testContent) // only the garden chair, placement 0
	Tick(testContent, s, []Input{{Kind: Hold, Entity: PlacedEntity(0), Keys: KeyRight}})
	if v, _ := s.View(PlacedEntity(0)); v.Pos != testLevel.centres[len(testLevel.centres)-1] {
		t.Fatalf("the chair moved to %v", v.Pos)
	}
	if len(s.controls.rows) != 0 {
		t.Fatal("driving the chair gave it a Control")
	}
}

func TestViewSeesInvisibleEntities(t *testing.T) {
	off := false
	spec := validSpec()
	spec.Placed = []PlacementSpec{{Prefab: "garden-chair", XMM: 3000, YMM: -1500, HeadingMilliDeg: 180_000, Visible: &off}}
	s := NewState(mustContent(t, spec))
	if len(s.AppendVisible(nil)) != 0 {
		t.Fatal("an invisible chair is in the snapshot")
	}
	if _, ok := s.View(PlacedEntity(0)); !ok {
		t.Fatal("View can't see the invisible chair")
	}
	if _, ok := s.View(PlacedEntity(1)); ok {
		t.Fatal("View sees an entity that was never placed")
	}
}
