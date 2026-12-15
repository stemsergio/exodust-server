package sim

import (
	"slices"
	"strings"
	"testing"

	"exodust/server/physics"
)

// Design data (spec.go): prefabs and maps from exodustWeb, checked and turned
// into Content. The test Z (sim_test.go) has 3 m cells: x = -4.5..4.5 m,
// y = -3..3 m; cells 0,2 (north-east) and 1,0 (south-west) are empty.

// validSpec returns a fresh spec that NewContent accepts: the test Z with the
// built-in prefabs, character first. Each call has its own pointers, so a
// test may change it freely.
func validSpec() ContentSpec {
	return ContentSpec{Level: testLevel, Prefabs: builtinPrefabs(), Spawns: slices.Clone(testZ.spawns)}
}

func mustContent(t *testing.T, spec ContentSpec) *Content {
	t.Helper()
	c, err := NewContent(spec)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestBuiltinPrefabsKeepTheValuesOfStepFive(t *testing.T) {
	// Written in design units since plan step 6, they must still give the
	// numbers they had when they were written in raw units (plan steps 3 to 5).
	ch := testContent.Prefab(characterPrefab)
	if ch.Name != PlayerPrefab || ch.Model != "keshin-chibi" {
		t.Fatalf("prefab %d is %q drawn as %q, want the character as keshin-chibi", characterPrefab, ch.Name, ch.Model)
	}
	if want := (Body{Mode: physics.Dynamic, InvMass: physics.Div(physics.One, physics.FromInt(60)), Gravity: true}); *ch.Body != want {
		t.Errorf("character body %+v, want %+v", *ch.Body, want)
	}
	wantCollider := Collider{
		Shape:  physics.Capsule(physics.FromMM(251), physics.FromMM(522)),
		Layer:  LayerCharacter,
		Mask:   LayerWorld | LayerCharacter | LayerNPC | LayerProp | LayerProjectile | LayerZone,
		Active: true,
	}
	if *ch.Collider != wantCollider {
		t.Errorf("character collider %+v, want %+v", *ch.Collider, wantCollider)
	}
	wantMover := Mover{
		Walk:     physics.Walker{Speed: walkSpeed, Accel: walkSpeed / 4, Decel: walkSpeed / 3, AirControl: physics.FromMM(300)},
		TurnRate: physics.Degrees(24),
	}
	if *ch.Mover != wantMover {
		t.Errorf("character mover %+v, want %+v", *ch.Mover, wantMover)
	}
	if ch.Control == nil || *ch.Visual != (Visual{Visible: true}) {
		t.Errorf("character control %v, visual %+v; want a control and a visible visual", ch.Control, ch.Visual)
	}

	chair := testContent.Prefab(gardenChairPrefab)
	wantChair := Collider{
		Shape:    physics.BoxOf(physics.BoxMM(-288, 288, -240, 363, 0, 992)),
		Layer:    LayerProp,
		Mask:     LayerWorld | LayerCharacter | LayerNPC | LayerProp | LayerProjectile,
		Friction: physics.FromMM(500),
		Active:   true,
	}
	if chair.Name != "garden-chair" || *chair.Body != (Body{Mode: physics.Static}) || *chair.Collider != wantChair {
		t.Errorf("prefab %d is %q with body %+v and collider %+v, want the static garden chair", gardenChairPrefab, chair.Name, *chair.Body, *chair.Collider)
	}
	if chair.Control != nil || chair.Mover != nil {
		t.Error("the garden chair can be driven")
	}
}

func TestPrefabIDsFollowTheNames(t *testing.T) {
	spec := validSpec()
	slices.Reverse(spec.Prefabs) // garden-chair first: the ids must not care
	c := mustContent(t, spec)
	if c.Prefab(1).Name != PlayerPrefab || c.Prefab(2).Name != "garden-chair" || c.Character != 1 {
		t.Fatalf("got prefabs %q, %q and players as %d", c.Prefab(1).Name, c.Prefab(2).Name, c.Character)
	}
}

func TestNewContentRefusesBadDesigns(t *testing.T) {
	cases := []struct {
		name   string
		change func(s *ContentSpec)
	}{
		{"no level", func(s *ContentSpec) { s.Level = nil }},
		{"no prefab for the players", func(s *ContentSpec) { s.Prefabs = s.Prefabs[1:] }},
		{"a players' prefab nobody can drive", func(s *ContentSpec) { s.Prefabs[0].Control, s.Prefabs[0].Mover = false, nil }},
		{"two prefabs with one name", func(s *ContentSpec) { s.Prefabs[1].Name = PlayerPrefab }},
		{"a name with capitals", func(s *ContentSpec) { s.Prefabs[1].Name = "Garden-Chair" }},
		{"a name with two hyphens in a row", func(s *ContentSpec) { s.Prefabs[1].Name = "garden--chair" }},
		{"a model that is a path", func(s *ContentSpec) { s.Prefabs[1].Visual.Model = "../secret" }},
		{"an unknown body mode", func(s *ContentSpec) { s.Prefabs[0].Body.Mode = "floating" }},
		{"a weightless dynamic body", func(s *ContentSpec) { s.Prefabs[0].Body.MassG = 0 }},
		{"a collider without a body", func(s *ContentSpec) { s.Prefabs[1].Body = nil }},
		{"an unknown shape", func(s *ContentSpec) { s.Prefabs[1].Collider.Shape = "sphere" }},
		{"a capsule shorter than it is wide", func(s *ContentSpec) { s.Prefabs[0].Collider.HeightMM = 400 }},
		{"a box inside out", func(s *ContentSpec) { s.Prefabs[1].Collider.WestMM = 500 }},
		{"a box reaching too far", func(s *ContentSpec) { s.Prefabs[1].Collider.TopMM = maxReachMM + 1 }},
		{"an unknown layer", func(s *ContentSpec) { s.Prefabs[1].Collider.Layer = "ghosts" }},
		{"colliding with an unknown layer", func(s *ContentSpec) {
			s.Prefabs[1].Collider.CollidesWith = append(s.Prefabs[1].Collider.CollidesWith, "ghosts")
		}},
		{"too much friction", func(s *ContentSpec) { s.Prefabs[1].Collider.FrictionMilli = maxFrictionMilli + 1 }},
		{"a mover nobody drives", func(s *ContentSpec) {
			s.Prefabs[1].Mover = &MoverSpec{SpeedMM: 2000, AccelMM: 15000, DecelMM: 20000, TurnMilliDeg: 720000}
		}},
		{"walking too fast", func(s *ContentSpec) { s.Prefabs[0].Mover.SpeedMM = maxSpeedMM + 1 }},
		{"turning too fast", func(s *ContentSpec) { s.Prefabs[0].Mover.TurnMilliDeg = maxTurnMilliDeg + 1 }},
		{"a heading of a full turn", func(s *ContentSpec) {
			s.Spawns = []SpawnSpec{{XMM: -3000, YMM: 1500, HeadingMilliDeg: fullTurnMilliDeg}}
		}},
		{"a spawn point outside the map", func(s *ContentSpec) { s.Spawns = []SpawnSpec{{XMM: -3000, YMM: -3001}} }},
		{"a spawn point too high", func(s *ContentSpec) { s.Spawns = []SpawnSpec{{XMM: -3000, YMM: 1500, ZMM: maxPlacedZMM}} }},
		{"no spawn point", func(s *ContentSpec) { s.Spawns = nil }},
		{"a spawn point far away", func(s *ContentSpec) { s.Spawns = []SpawnSpec{{XMM: 1 << 50}} }},
		{"too many spawn points", func(s *ContentSpec) { s.Spawns = make([]SpawnSpec, MaxSpawns+1) }},
		{"an entity of a prefab that doesn't exist", func(s *ContentSpec) { s.Placed = []PlacementSpec{{Prefab: "barrel"}} }},
		{"an entity outside the map", func(s *ContentSpec) {
			s.Placed = []PlacementSpec{{Prefab: "garden-chair", XMM: 4501, HeadingMilliDeg: 180_000}}
		}},
		{"an entity below the world edge's floor", func(s *ContentSpec) {
			s.Placed = []PlacementSpec{{Prefab: "garden-chair", ZMM: -edgeFloorMM - 1}}
		}},
	}
	for _, tc := range cases {
		spec := validSpec()
		tc.change(&spec)
		if _, err := NewContent(spec); err == nil {
			t.Errorf("%s: got content, want an error", tc.name)
		}
	}
}

func TestPlayersAppearAtTheMapsSpawnPoints(t *testing.T) {
	spec := validSpec()
	spec.Spawns = []SpawnSpec{
		{XMM: 0, YMM: 1500, HeadingMilliDeg: 90_000}, // cell 0,1, facing east
		{XMM: 0, YMM: 0, HeadingMilliDeg: 0},         // on the line between cells 0,1 and 1,1
	}
	c := mustContent(t, spec)
	s := NewState(c)
	Tick(c, s, []Input{{Kind: Join, Player: 1}, {Kind: Join, Player: 2}})
	cases := []struct {
		player  PlayerID
		pos     physics.Vec3
		heading physics.Angle
	}{
		{1, physics.Vec3{Y: physics.FromMM(1500)}, physics.QuarterTurn},
		{2, physics.Vec3{}, 0},
	}
	for _, tc := range cases {
		if tr, _ := characterOf(t, s, tc.player); tr.Pos != tc.pos || tr.Heading != tc.heading {
			t.Errorf("player %d at %v facing %d, want %v facing %d", tc.player, tr.Pos, tr.Heading, tc.pos, tc.heading)
		}
	}
	// The points take turns: the third player gets the first one again. (It
	// lands on player 1, and they push each other apart, so only its heading
	// is sure.)
	Tick(c, s, []Input{{Kind: Join, Player: 3}})
	if tr, _ := characterOf(t, s, 3); tr.Heading != physics.QuarterTurn {
		t.Errorf("player 3 faces %d, want east (%d), as the first spawn point", tr.Heading, physics.QuarterTurn)
	}
}

func TestTheTestZSpawnsInTheMiddleOfItsCells(t *testing.T) {
	// The builder's spawn points for a map with none (grid_test.go): the
	// middle of every floor cell, facing south, in reading order.
	if len(testContent.Spawns) != len(testZ.centres) {
		t.Fatalf("got %d spawn points, want one per floor cell (%d)", len(testContent.Spawns), len(testZ.centres))
	}
	for i, sp := range testContent.Spawns {
		if sp.Pos != testZ.centres[i] || sp.Heading != physics.HalfTurn {
			t.Errorf("spawn point %d is %+v, want the centre of floor cell %d facing south", i, sp, i)
		}
	}
}

func TestPlacedEntitiesKeepTheirOverrides(t *testing.T) {
	off := false
	spec := validSpec()
	spec.Placed = []PlacementSpec{
		{Prefab: "garden-chair", XMM: -3000, YMM: 1500, HeadingMilliDeg: 180_000, Visible: &off, Active: &off},
		{Prefab: "garden-chair", XMM: 3000, YMM: -1500, HeadingMilliDeg: 180_000},
	}
	c := mustContent(t, spec)
	s := NewState(c)
	views := s.AppendVisible(nil)
	if len(views) != 1 || views[0].Pos != (physics.Vec3{X: physics.FromMM(3000), Y: physics.FromMM(-1500)}) {
		t.Fatalf("got %+v, want only the second chair visible", views)
	}
	if s.colliders.rows[0].Active || !s.colliders.rows[1].Active {
		t.Fatalf("colliders active: %v and %v, want false and true", s.colliders.rows[0].Active, s.colliders.rows[1].Active)
	}
}

func TestAnOverrideOfAMissingComponentChangesNothing(t *testing.T) {
	on, off := true, false
	spec := validSpec()
	// A marker: drawn, nothing else.
	spec.Prefabs = append(spec.Prefabs, PrefabSpec{Name: "marker", Visual: &VisualSpec{Model: "garden-chair", Visible: true}})
	spec.Placed = []PlacementSpec{{Prefab: "marker", HeadingMilliDeg: 180_000, Active: &off, Gravity: &on}}
	s := NewState(mustContent(t, spec))
	if s.Entities() != 1 || len(s.AppendVisible(nil)) != 1 || len(s.colliders.rows) != 0 || len(s.bodies.rows) != 0 {
		t.Fatal("the overrides gave the marker components it doesn't have, or hid it")
	}
}

func TestBoxesTurnByQuarterTurns(t *testing.T) {
	// The garden chair, made facing south: its backrest reaches further north
	// (363 mm) than its front reaches south (240 mm). Turned, the backrest is
	// always behind it.
	chair := physics.BoxOf(physics.BoxMM(-288, 288, -240, 363, 0, 992))
	cases := []struct {
		name    string
		heading physics.Angle
		want    physics.Box
	}{
		{"south, as made", physics.HalfTurn, physics.BoxMM(-288, 288, -240, 363, 0, 992)},
		{"north: half a turn", 0, physics.BoxMM(-288, 288, -363, 240, 0, 992)},
		{"west: a quarter turn clockwise", physics.Degrees(270), physics.BoxMM(-240, 363, -288, 288, 0, 992)},
		{"east: a quarter turn anticlockwise", physics.QuarterTurn, physics.BoxMM(-363, 240, -288, 288, 0, 992)},
		{"100°: nearest to east", physics.Degrees(100), physics.BoxMM(-363, 240, -288, 288, 0, 992)},
		{"220°: nearest to south", physics.Degrees(220), physics.BoxMM(-288, 288, -240, 363, 0, 992)},
	}
	for _, tc := range cases {
		if got := facing(chair, tc.heading); got.Box != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got.Box, tc.want)
		}
	}
	capsule := physics.Capsule(physics.FromMM(251), physics.FromMM(522))
	if facing(capsule, physics.QuarterTurn) != capsule {
		t.Error("a capsule turned")
	}

	// Spawning applies it: a chair placed facing east.
	spec := validSpec()
	spec.Placed = []PlacementSpec{{Prefab: "garden-chair", XMM: 3000, YMM: -1500, HeadingMilliDeg: 90_000}}
	s := NewState(mustContent(t, spec))
	if got, want := s.colliders.rows[0].Shape.Box, physics.BoxMM(-363, 240, -288, 288, 0, 992); got != want {
		t.Fatalf("a chair placed facing east collides as %+v, want %+v", got, want)
	}
}

func TestHeadingsFromDegrees(t *testing.T) {
	cases := []struct {
		milliDeg int64
		want     physics.Angle
	}{
		{0, 0},
		{90_000, physics.QuarterTurn},
		{180_000, physics.HalfTurn},
		{270_000, physics.Degrees(270)},
		{45_500, physics.Angle(45_500 << 32 / 360_000)},
	}
	for _, tc := range cases {
		if got, err := headingOf(tc.milliDeg); err != nil || got != tc.want {
			t.Errorf("%d thousandths of a degree: got %d (%v), want %d", tc.milliDeg, got, err, tc.want)
		}
	}
	for _, bad := range []int64{-1, fullTurnMilliDeg} {
		if _, err := headingOf(bad); err == nil {
			t.Errorf("%d thousandths of a degree: got a heading, want an error", bad)
		}
	}
}

func TestNames(t *testing.T) {
	for _, good := range []string{"a", "character", "garden-chair", "box-5x5", strings.Repeat("a", maxNameLength)} {
		if !isName(good) {
			t.Errorf("%q: refused, want a name", good)
		}
	}
	for _, bad := range []string{"", "-a", "a-", "a--b", "A", "á", "a b", "a_b", "../x", "x.glb", strings.Repeat("a", maxNameLength+1)} {
		if isName(bad) {
			t.Errorf("%q: accepted, want refused", bad)
		}
	}
}
