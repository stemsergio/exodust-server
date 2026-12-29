package sim

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"exodust/server/physics"
)

// testZ is the Tetris Z with 3 m cells, built (grid_test.go): it spans x =
// -4.5..4.5 m (west to east) and y = -3..3 m (south to north); world.go
// builds the same Z with 5 m cells. The expected numbers in the tests below
// come from it. Axes: X east, Y north (../COORDINATES.md).
var (
	testZ       = gridOf([]string{"##.", ".##"}, 3000)
	testLevel   = testZ.level
	testContent = builtinContent(testLevel, testZ.spawns)

	// characterShape is the Character's capsule; characterBox, the square
	// footprint the walls stop it by (its Bounds), measured from its origin.
	characterShape = testContent.Prefab(testContent.Character).Collider.Shape
	characterBox   = characterShape.Bounds()

	// walkSpeed is how fast the built-in Character walks: 2 m/s, per tick
	// because sim counts ticks. 131 072 / 30 = 4 369 raw (0.0667 m) per tick.
	walkSpeed = PerTick(physics.FromMM(2000))
)

// joinedOn returns a new world on content c where player p has just joined.
func joinedOn(c *Content, p PlayerID) *State {
	s := NewState(c)
	Tick(c, s, []Input{{Kind: Join, Player: p}})
	return s
}

// joined returns a new world on the test Z where player p has just joined.
// Being the first Character, it stands at the first spawn: the centre of
// cell 0,0, at (-3, +1.5) m.
func joined(p PlayerID) *State { return joinedOn(testContent, p) }

// holding ticks s n times with player p holding keys, and returns it. The
// Hold input goes in on the first of those ticks.
func holding(s *State, p PlayerID, keys Keys, n int) *State {
	Tick(testContent, s, []Input{{Kind: Hold, Player: p, Keys: keys}})
	for i := 1; i < n; i++ {
		Tick(testContent, s, nil)
	}
	return s
}

// run ticks s n times with no inputs, and returns it.
func run(s *State, n int) *State {
	for i := 0; i < n; i++ {
		Tick(testContent, s, nil)
	}
	return s
}

// tap ticks s once with player p pressing keys (and maybe releasing them
// already: Keys is empty), and returns it.
func tap(s *State, p PlayerID, keys Keys) *State {
	Tick(testContent, s, []Input{{Kind: Hold, Player: p, Pressed: keys}})
	return s
}

// characterOf returns copies of player p's Character's Transform and Control.
func characterOf(t *testing.T, s *State, p PlayerID) (Transform, Control) {
	t.Helper()
	id, ok := s.players[p]
	tr := component(s, &s.transforms, transformKind, id)
	ctl := component(s, &s.controls, controlKind, id)
	if !ok || tr == nil || ctl == nil {
		t.Fatalf("player %d has no Character", p)
	}
	return *tr, *ctl
}

// posOf returns where player p's Character is.
func posOf(t *testing.T, s *State, p PlayerID) physics.Vec3 {
	t.Helper()
	tr, _ := characterOf(t, s, p)
	return tr.Pos
}

// sameState reports whether a and b hold the same world. States can't use
// ==: they hold slices and a map.
func sameState(a, b *State) bool {
	return a.Counter == b.Counter &&
		slices.Equal(a.slots, b.slots) && slices.Equal(a.free, b.free) &&
		sameTable(a.transforms, b.transforms) && sameTable(a.bodies, b.bodies) &&
		sameTable(a.colliders, b.colliders) && sameTable(a.controls, b.controls) &&
		sameTable(a.visuals, b.visuals) && sameTable(a.movers, b.movers) &&
		sameTable(a.interactables, b.interactables) &&
		slices.Equal(a.Events, b.Events) && slices.Equal(a.Departed, b.Departed) && slices.Equal(a.inside, b.inside) &&
		sameTable(a.statses, b.statses) && sameTable(a.effectses, b.effectses) &&
		sameTable(a.lives, b.lives) && sameTable(a.loots, b.loots) && sameTable(a.bags, b.bags) &&
		a.Seed == b.Seed && a.nextItem == b.nextItem && a.bonus == b.bonus &&
		maps.Equal(a.players, b.players)
}

func sameTable[C comparable](a, b table[C]) bool {
	return slices.Equal(a.rows, b.rows) && slices.Equal(a.owners, b.owners)
}

// ----------------------------------------------------------------- ticking

func TestTickIncrementsCounter(t *testing.T) {
	s := NewState(testContent)
	for i := int64(1); i <= 3; i++ {
		Tick(testContent, s, nil)
		if s.Counter != i {
			t.Fatalf("after %d ticks: got Counter=%d, want %d", i, s.Counter, i)
		}
	}
}

func TestTickIsDeterministic(t *testing.T) {
	in := []Input{{Kind: Hold, Player: 1, Keys: KeyForward | KeyRight}}
	a, b := joined(1), joined(1)
	Tick(testContent, a, in)
	Tick(testContent, b, in)
	if !sameState(a, b) {
		t.Fatal("same state and inputs produced different results")
	}
}

func TestCloneSharesNothing(t *testing.T) {
	s := joined(1)
	before := s.Clone()
	if !sameState(s, before) {
		t.Fatal("a clone differs from its original")
	}
	Tick(testContent, s, []Input{{Kind: Hold, Player: 1, Keys: KeyRight}, {Kind: Join, Player: 2}})
	if before.Counter != 1 || before.Players() != 1 || posOf(t, before, 1) == posOf(t, s, 1) {
		t.Fatal("ticking the original changed its clone")
	}
}

// ----------------------------------------------------------------- entities

func TestTheWorldStartsWithTheChair(t *testing.T) {
	views := NewState(testContent).AppendVisible(nil)
	want := testZ.centres[len(testZ.centres)-1] // the centre of cell 1,2: (+3, -1.5) m
	if len(views) != 1 || views[0].Prefab != gardenChairPrefab || views[0].Pos != want || views[0].Player != 0 {
		t.Fatalf("got %+v, want only the garden chair at %v", views, want)
	}
}

func TestFirstCharacterSpawnsInTheFirstCell(t *testing.T) {
	s := joined(7)
	tr, ctl := characterOf(t, s, 7)
	want := physics.Vec3{X: physics.FromMM(-3000), Y: physics.FromMM(1500)}
	if tr.Pos != want || tr.Heading != physics.HalfTurn || ctl.Player != 7 {
		t.Fatalf("got %+v driven by %d, want at %v facing south, driven by 7", tr, ctl.Player, want)
	}
}

func TestCharactersSpawnApart(t *testing.T) {
	s := NewState(testContent)
	Tick(testContent, s, []Input{{Kind: Join, Player: 1}, {Kind: Join, Player: 2}})
	if s.Players() != 2 {
		t.Fatalf("got %d players, want 2", s.Players())
	}
	if posOf(t, s, 1) == posOf(t, s, 2) {
		t.Fatal("both Characters spawned in the same place")
	}
}

func TestJoinTwiceKeepsOneCharacter(t *testing.T) {
	s := joined(1)
	Tick(testContent, s, []Input{{Kind: Join, Player: 1}})
	if s.Players() != 1 || s.Entities() != 2 { // the Character and the chair
		t.Fatalf("got %d players and %d entities, want 1 and 2", s.Players(), s.Entities())
	}
}

func TestEveryColliderHasTheWorldLayer(t *testing.T) {
	// A prefab whose mask forgets the walls still gets them: nothing walks
	// through walls by mistake.
	c := builtinContent(testLevel, testZ.spawns)
	c.Prefabs[characterPrefab-1].Collider = &Collider{Shape: characterShape, Layer: LayerCharacter, Active: true}
	s := joinedOn(c, 1)
	for _, col := range s.colliders.rows {
		if col.Mask&LayerWorld == 0 {
			t.Fatalf("collider %+v has no World layer", col)
		}
	}
}

// checkRows fails unless every row of an array (its owners and kind k)
// belongs to a living entity whose slot points back at that same row.
func checkRows(t *testing.T, s *State, owners []uint32, k kind) {
	t.Helper()
	for r, i := range owners {
		if sl := s.slots[i]; !sl.alive || sl.rows[k] != int32(r) {
			t.Fatalf("kind %d: row %d says slot %d owns it, but that slot points at row %d (alive %v)", k, r, i, sl.rows[k], sl.alive)
		}
	}
}

func TestDespawnKeepsTheArraysPacked(t *testing.T) {
	s := NewState(testContent) // the chair
	Tick(testContent, s, []Input{{Kind: Join, Player: 1}, {Kind: Join, Player: 2}, {Kind: Join, Player: 3}})
	s.despawn(s.players[2]) // one in the middle: another entity's row moves into its place
	delete(s.players, 2)
	if s.Entities() != 3 {
		t.Fatalf("got %d entities, want 3", s.Entities())
	}
	checkRows(t, s, s.transforms.owners, transformKind)
	checkRows(t, s, s.bodies.owners, bodyKind)
	checkRows(t, s, s.colliders.owners, colliderKind)
	checkRows(t, s, s.controls.owners, controlKind)
	checkRows(t, s, s.visuals.owners, visualKind)
	if posOf(t, s, 1) == posOf(t, s, 3) {
		t.Fatal("the Characters that stayed got mixed up")
	}
}

func TestStaleIDsNameNothing(t *testing.T) {
	s := joined(1)
	old := s.players[1]
	// The Character goes (its player waited out the window) and the next
	// entity takes its slot: the old id must not reach the new entity.
	Tick(testContent, s, []Input{{Kind: Leave, Player: 1}})
	run(s, ReconnectTicks)
	if s.HasPlayer(1) {
		t.Fatal("the Character is still there")
	}
	Tick(testContent, s, []Input{{Kind: Join, Player: 2}})
	fresh := s.players[2]
	if fresh.slot() != old.slot() || fresh == old {
		t.Fatalf("old id %d, new id %d: want the same slot with a new generation", old, fresh)
	}
	if component(s, &s.transforms, transformKind, old) != nil {
		t.Fatal("the old id still finds an entity")
	}
}

// ----------------------------------------------------------------- joining and leaving

// leftAfter returns a world where player 1 walked east for `walk` ticks,
// let go and came to a stop, then lost the connection.
func leftAfter(walk int) *State {
	s := holding(joined(1), 1, KeyRight, walk)
	holding(s, 1, 0, 10) // it slows down for a few ticks after letting go
	Tick(testContent, s, []Input{{Kind: Leave, Player: 1}})
	return s
}

func TestLeaveKeepsTheCharacterStillInTheWorld(t *testing.T) {
	s := leftAfter(10)
	where := posOf(t, s, 1)
	run(s, 30)
	if tr, ctl := characterOf(t, s, 1); tr.Pos != where || ctl.Held != 0 {
		t.Fatalf("disconnected Character moved or still holds keys: %v -> %v, held %04b", where, tr.Pos, ctl.Held)
	}
}

func TestReconnectInTimeKeepsThePosition(t *testing.T) {
	s := leftAfter(10)
	where := posOf(t, s, 1)
	run(s, ReconnectTicks-2) // still inside the window
	Tick(testContent, s, []Input{{Kind: Join, Player: 1}})
	tr, ctl := characterOf(t, s, 1)
	if s.Players() != 1 || tr.Pos != where || ctl.DisconnectedAt != 0 {
		t.Fatalf("got %+v, %d players; want the same Character back at %v, connected", tr, s.Players(), where)
	}
}

func TestCharacterIsRemovedWhenTheWindowEnds(t *testing.T) {
	s := leftAfter(10)
	run(s, ReconnectTicks)
	if s.HasPlayer(1) || s.Entities() != 1 { // only the chair is left
		t.Fatalf("after %d ticks disconnected: player there %v, %d entities; want gone, 1", ReconnectTicks, s.HasPlayer(1), s.Entities())
	}
	Tick(testContent, s, []Input{{Kind: Join, Player: 1}}) // too late: a new Character at the spawn
	if got, want := posOf(t, s, 1), testZ.centres[0]; got != want {
		t.Fatalf("late rejoin at %v, want the spawn %v", got, want)
	}
}

func TestLeaveDropsBufferedPresses(t *testing.T) {
	s := tap(joined(1), 1, KeyForward)
	Tick(testContent, s, []Input{{Kind: Leave, Player: 1}})
	_, ctl := characterOf(t, s, 1)
	if takePress(&ctl, KeyForward, s.Counter) {
		t.Fatal("a disconnected player's press was still usable")
	}
}

func TestInputsForPlayersWithoutACharacterChangeNothing(t *testing.T) {
	s := joined(1)
	before := s.Clone()
	Tick(testContent, s, []Input{{Kind: Hold, Player: 2, Keys: KeyRight}, {Kind: Leave, Player: 3}})
	before.Counter++ // the tick itself still counts
	if !sameState(s, before) {
		t.Fatal("inputs for players without a Character changed the world")
	}
}

// ----------------------------------------------------------------- moving

// stepOf returns how far player p's Character moves in one more tick of
// holding keys while looking along yaw.
func stepOf(t *testing.T, s *State, p PlayerID, keys Keys, yaw physics.Angle) physics.Vec3 {
	t.Helper()
	before := posOf(t, s, p)
	Tick(testContent, s, []Input{{Kind: Hold, Player: p, Keys: keys, Yaw: yaw}})
	return posOf(t, s, p).Sub(before)
}

func TestWalkingSpeedsUpThenSlowsDown(t *testing.T) {
	s := joined(1)
	// Full speed in 4 ticks (the last raw unit on the 5th), then steady.
	for tick, want := range []physics.Fixed{1092, 2184, 3276, 4368, walkSpeed, walkSpeed} {
		if got := stepOf(t, s, 1, KeyRight, 0); got != (physics.Vec3{X: want}) {
			t.Fatalf("tick %d holding right: moved %v, want %d east", tick+1, got, want)
		}
	}
	// Let go: stopped within 3 ticks, and then still.
	for range 3 {
		stepOf(t, s, 1, 0, 0)
	}
	for range 10 {
		if got := stepOf(t, s, 1, 0, 0); got != (physics.Vec3{}) {
			t.Fatalf("still moving after letting go: %v", got)
		}
	}
}

func TestKeysAreRelativeToWhereYouLook(t *testing.T) {
	east, west := physics.QuarterTurn, 3*physics.QuarterTurn
	cases := []struct {
		name string
		keys Keys
		yaw  physics.Angle
		want physics.Vec3 // how far one tick at full speed moves the Character
	}{
		{"forward, looking north", KeyForward, 0, physics.Vec3{Y: walkSpeed}},
		{"back, looking north", KeyBack, 0, physics.Vec3{Y: -walkSpeed}},
		{"right, looking north", KeyRight, 0, physics.Vec3{X: walkSpeed}},
		{"left, looking north", KeyLeft, 0, physics.Vec3{X: -walkSpeed}},
		{"forward, looking east", KeyForward, east, physics.Vec3{X: walkSpeed}},
		{"right, looking east", KeyRight, east, physics.Vec3{Y: -walkSpeed}},
		{"forward, looking west", KeyForward, west, physics.Vec3{X: -walkSpeed}},
		{"left and right cancel out", KeyLeft | KeyRight, 0, physics.Vec3{}},
		{"forward and back cancel out", KeyForward | KeyBack, east, physics.Vec3{}},
	}
	for _, tc := range cases {
		s := joined(1)
		for range 10 {
			stepOf(t, s, 1, tc.keys, tc.yaw)
		}
		if got := stepOf(t, s, 1, tc.keys, tc.yaw); got != tc.want {
			t.Errorf("%s: moved %v per tick, want %v", tc.name, got, tc.want)
		}
	}
}

func TestDiagonalsAreNotFaster(t *testing.T) {
	s := joined(1)
	var step physics.Vec3
	for range 12 {
		step = stepOf(t, s, 1, KeyForward|KeyRight, 0) // north-east
	}
	if step.X <= 0 || step.Y <= 0 {
		t.Fatalf("forward and right looking north moved %v, want north-east", step)
	}
	if l := step.Length(); l > walkSpeed+2 || l < walkSpeed-4 {
		t.Fatalf("diagonal step %d long, want walking speed %d", l, walkSpeed)
	}
}

// On the ground a Character faces where its player looks, whatever its keys,
// so the camera stays behind it (known bug 4, 2026-12-11; until then it faced
// where it walked).
func TestCharactersFaceWhereTheyLook(t *testing.T) {
	s := joined(1) // facing south, and looking south: a new Character looks the way it faces
	if _, ctl := characterOf(t, s, 1); ctl.Yaw != physics.HalfTurn {
		t.Fatalf("a new Character looks %d, want south (%d), the way it faces", ctl.Yaw, physics.HalfTurn)
	}
	east := physics.QuarterTurn
	stepOf(t, s, 1, 0, east) // looking east, no keys: a quarter turn away, 4 ticks at 24° each
	if tr, _ := characterOf(t, s, 1); tr.Heading != physics.HalfTurn-physics.Degrees(24) {
		t.Fatalf("one tick after looking east the Character faces %d, want 24° from south towards east", tr.Heading)
	}
	for range 4 {
		stepOf(t, s, 1, 0, east)
	}
	if tr, _ := characterOf(t, s, 1); tr.Heading != east {
		t.Fatalf("looking east the Character faces %d, want east (%d)", tr.Heading, east)
	}
	// Walking sideways and back doesn't turn it: it walks south looking east.
	for range 10 {
		stepOf(t, s, 1, KeyRight, east)
	}
	if tr, _ := characterOf(t, s, 1); tr.Heading != east {
		t.Fatalf("walking right while looking east, the Character faces %d, want still east (%d)", tr.Heading, east)
	}
	if step := stepOf(t, s, 1, KeyRight, east); step != (physics.Vec3{Y: -walkSpeed}) {
		t.Fatalf("right, looking east, moved %v per tick, want %d south", step, walkSpeed)
	}
}

func TestCharactersKnowWhenTheyStandOnSomething(t *testing.T) {
	s := joined(1)
	mover := func() Mover {
		return s.movers.rows[s.slots[s.players[1].slot()].rows[moverKind]]
	}
	if !mover().Grounded {
		t.Fatal("a Character standing on the floor is not grounded")
	}
	tr := component(s, &s.transforms, transformKind, s.players[1])
	tr.Pos.Z = physics.FromInt(2) // lifted 2 m up
	Tick(testContent, s, nil)
	if mover().Grounded {
		t.Fatal("a Character falling through the air is grounded")
	}
	run(s, 30) // a 2 m fall takes about 19 ticks
	if !mover().Grounded || posOf(t, s, 1).Z != 0 {
		t.Fatalf("after falling: grounded %v at z = %d, want on the floor", mover().Grounded, posOf(t, s, 1).Z)
	}
}

func TestCharactersStandOnTheFloor(t *testing.T) {
	s := run(joined(1), 100)
	tr, _ := characterOf(t, s, 1)
	if tr.Pos.Z != 0 {
		t.Fatalf("after 100 ticks of gravity the Character is at z = %d, want on the floor", tr.Pos.Z)
	}
	if v := s.bodies.rows[s.slots[s.players[1].slot()].rows[bodyKind]].Vel; v != (physics.Vec3{}) {
		t.Fatalf("a Character standing still moves at %v", v)
	}
}

func TestCharactersBlockEachOther(t *testing.T) {
	// Player 1 spawns in cell 0,0 at (-3, 1.5) and player 2 in cell 0,1 at
	// (0, 1.5): they walk into each other along the top row.
	s := NewState(testContent)
	Tick(testContent, s, []Input{
		{Kind: Join, Player: 1}, {Kind: Join, Player: 2},
		{Kind: Hold, Player: 1, Keys: KeyRight}, {Kind: Hold, Player: 2, Keys: KeyLeft},
	})
	for range 60 {
		Tick(testContent, s, nil)
		if posOf(t, s, 1).X >= posOf(t, s, 2).X {
			t.Fatal("one Character walked through the other")
		}
	}
	gap := posOf(t, s, 2).X - posOf(t, s, 1).X
	if want := 2*characterShape.Radius - physicsConfig.Slop; gap < want {
		t.Fatalf("their centres are %d apart, want at least %d: they overlap", gap, want)
	}
}

func TestTheChairBlocksCharacters(t *testing.T) {
	// One row of three 3 m cells: the Character spawns in the west one, the
	// chair stands in the east one, and the Character walks east into it.
	g := gridOf([]string{"###"}, 3000)
	c := builtinContent(g.level, g.spawns)
	chair := c.Prefab(gardenChairPrefab).Collider.Shape.Bounds().Offset(c.Placed[0].Pos)
	s := joinedOn(c, 1)
	Tick(c, s, []Input{{Kind: Hold, Player: 1, Keys: KeyRight}})
	for range 150 { // 6 m at 0.0667 m per tick takes 90 ticks
		Tick(c, s, nil)
	}
	x := posOf(t, s, 1).X
	want := chair.Min.X - characterShape.Radius // touching the chair's west side
	if x > want+physicsConfig.Slop || x < want-physicsConfig.Slop {
		t.Fatalf("stopped at x = %d, want against the chair at %d (within the 1 cm slop)", x, want)
	}
}

func TestTheWorldEdgeBringsCharactersBack(t *testing.T) {
	s := joined(1)
	id := s.players[1]
	tr := component(s, &s.transforms, transformKind, id)
	tr.Pos = physics.Vec3{X: physics.FromInt(100)} // far outside the map
	Tick(testContent, s, nil)
	want := testZ.centres[int(id.slot())%len(testZ.centres)]
	if got := posOf(t, s, 1); got != want {
		t.Fatalf("a Character outside the map is at %v, want back at the spawn %v", got, want)
	}
}

func TestTheWorldEdgeRemovesWhatNobodyDrives(t *testing.T) {
	s := NewState(testContent) // only the chair
	tr := &s.transforms.rows[0]
	tr.Pos.Z = physics.FromInt(-20) // fell far below the floor
	Tick(testContent, s, nil)
	if s.Entities() != 0 {
		t.Fatalf("got %d entities, want the fallen chair removed", s.Entities())
	}
}

// ----------------------------------------------------------------- the Z level
// The expected numbers below are read off the Z, in mm, and written out by
// hand: they are not taken from wallsOfCell, so they test it.
// The Character starts at the centre of cell 0,0: (-3000, +1500).

func TestTheZHasTenWalls(t *testing.T) {
	// Cell 0,0: north, south, west. Cell 0,1: north, east. Cell 1,1: south,
	// west. Cell 1,2: north, south, east. Every other side faces floor.
	if got := len(testZ.walls); got != 10 {
		t.Fatalf("got %d walls, want 10", got)
	}
	// The level keeps them all, and the four floors, and draws the floors.
	if got, drawn := len(testLevel.solids), len(testLevel.Drawn()); got != 14 || drawn != 4 {
		t.Fatalf("the level has %d solids that collide and draws %d, want 14 and 4", got, drawn)
	}
}

func TestEachArrowStopsAtItsWall(t *testing.T) {
	b := characterBox
	cases := []struct {
		name string
		keys Keys
		want physics.Vec3
	}{
		// East: across cell 0,1 to its east side (x = 1.5 m).
		{"east", KeyRight, physics.Vec3{X: physics.FromMM(1500) - b.Max.X, Y: physics.FromMM(1500)}},
		// West: the west side of cell 0,0 (x = -4.5 m).
		{"west", KeyLeft, physics.Vec3{X: physics.FromMM(-4500) - b.Min.X, Y: physics.FromMM(1500)}},
		// North: the north edge of the map (y = 3 m).
		{"north", KeyForward, physics.Vec3{X: physics.FromMM(-3000), Y: physics.FromMM(3000) - b.Max.Y}},
		// South: the step under cell 0,0 (y = 0), where cell 1,0 is empty.
		{"south", KeyBack, physics.Vec3{X: physics.FromMM(-3000), Y: physics.FromMM(0) - b.Min.Y}},
	}
	for _, tc := range cases {
		s := holding(joined(1), 1, tc.keys, 200)
		if got := posOf(t, s, 1); got != tc.want {
			t.Errorf("%s: stopped at %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestDiagonalSlidesAcrossTheJointIntoTheCorner(t *testing.T) {
	// North-east from cell 0,0: the Character hits the north wall, then
	// slides along it, across the joint between the north walls of cells 0,0
	// and 0,1, into the north-east corner of cell 0,1.
	s := holding(joined(1), 1, KeyForward|KeyRight, 300)
	want := physics.Vec3{X: physics.FromMM(1500) - characterBox.Max.X, Y: physics.FromMM(3000) - characterBox.Max.Y}
	if got := posOf(t, s, 1); got != want {
		t.Fatalf("stopped at %v, want the corner %v", got, want)
	}
}

func TestCharacterCanTravelTheWholeZ(t *testing.T) {
	// East along the top row, south through the middle column (it fits: the
	// opening is 3 m and the Character 0.5 m), then east along the bottom row
	// into the last cell.
	s := holding(joined(1), 1, KeyRight, 200)
	holding(s, 1, KeyBack, 200)
	holding(s, 1, KeyRight, 200)
	want := physics.Vec3{
		X: physics.FromMM(4500) - characterBox.Max.X,  // east side of cell 1,2
		Y: physics.FromMM(-3000) - characterBox.Min.Y, // south edge of the map
	}
	if got := posOf(t, s, 1); got != want {
		t.Fatalf("ended at %v, want the south-east corner of cell 1,2 %v", got, want)
	}
}

// ----------------------------------------------------------------- the Level as physics' static world

func TestFastStepInTheZStopsAtTheStep(t *testing.T) {
	// From cell 0,0, 10 m south in one step (the speed cap makes it 1.33 m):
	// the step wall under the cell is 1.25 m away and 5 cm thick. A "move,
	// then check" version would jump it.
	bodies := []physics.Body{{
		Kind:    physics.Dynamic,
		Pos:     testZ.centres[0],
		Vel:     physics.Vec3{Y: physics.FromMM(-10000)},
		Shape:   characterShape,
		InvMass: physics.One,
		Solid:   true,
	}}
	var space physics.Space
	space.Step(bodies, testContent.static, physicsConfig, nil)
	if want := physics.FromMM(0) - characterBox.Min.Y; bodies[0].Pos.Y != want {
		t.Fatalf("ended at y = %d, want %d against the step", bodies[0].Pos.Y, want)
	}
}

func TestOverIsWhereTheFloorIs(t *testing.T) {
	cases := []struct {
		name string
		x, y int64 // mm
		over bool
	}{
		{"cell 0,0", -3000, 1500, true},
		{"cell 1,0, empty", -3000, -1500, false},
		{"cell 1,2", 3000, -1500, true},
		{"west of the map", -5000, 1500, false},
		{"north of the map", -3000, 3500, false},
		{"in the north wall, which has no end", -3000, 3025, false},
	}
	for _, tc := range cases {
		if got := testContent.Over(tc.x, tc.y); got != tc.over {
			t.Errorf("%s: over something %v, want %v", tc.name, got, tc.over)
		}
	}
}

// SolidsNear may hand over solids that don't touch the area (taking whole
// cells is cheap), but it must never leave out one that does: that solid
// would become a hole. Checked against every solid, for many random areas.
func TestSolidsNearNeverMissesASolid(t *testing.T) {
	lv := mustLevel([]string{
		"#.##.#",
		"##..##",
		".####.",
		"#.#..#",
	}, 5000) // 30 x 20 m: x = -15..15 m, y = -10..10 m
	w := staticOf(lv)
	all := lv.solids
	seed := uint32(7)
	random := func(n int64) int64 { // 0..n-1, the same sequence every run
		seed = seed*1664525 + 1013904223
		return int64(seed>>8) % n
	}
	for i := 0; i < 5000; i++ {
		// Up to 7 m wide and deep, anywhere over the grid and a bit beyond it.
		x := physics.FromMM(random(40000) - 20000)
		y := physics.FromMM(random(30000) - 15000)
		area := physics.Box{
			Min: physics.Vec3{X: x, Y: y},
			Max: physics.Vec3{X: x + physics.FromMM(random(7000)), Y: y + physics.FromMM(random(7000)), Z: physics.FromMM(1000)},
		}
		near := w.SolidsNear(area, nil)
		for _, s := range all {
			if area.Overlaps(s.Bounds) && !slices.Contains(near, s) {
				t.Fatalf("area %+v overlaps solid %+v, but SolidsNear left it out", area, s.Bounds)
			}
		}
	}
}

func TestCharacterCrossesAKilometre(t *testing.T) {
	// One row of 200 floor cells: a corridor 1 km long and 5 m wide. The
	// Character starts in the westmost cell and holds east to the far end,
	// passing the walls of 200 different cells on the way (the broadphase
	// must keep up).
	g := gridOf([]string{strings.Repeat("#", 200)}, 5000)
	c := builtinContent(g.level, g.spawns)
	c.Placed = nil // no garden chair in the way at the far end
	s := NewState(c)
	Tick(c, s, []Input{{Kind: Join, Player: 1}, {Kind: Hold, Player: 1, Keys: KeyRight}})
	for range 16000 { // ~1 km at 0.0667 m per tick takes about 15 000 ticks
		Tick(c, s, nil)
	}
	want := physics.FromMM(500_000) - characterBox.Max.X // the east end wall, at x = +500 m
	if got := posOf(t, s, 1).X; got != want {
		t.Fatalf("stopped at x = %d, want %d", got, want)
	}
}

// ----------------------------------------------------------------- building levels

func TestNewLevelRejectsBadMaps(t *testing.T) {
	floor := SolidSpec{Look: "ground", Collides: true, Box: &BoxSpec{-1000, 1000, -1000, 1000, -50, 0}}
	bounds := Bounds{WestMM: -1000, EastMM: 1000, SouthMM: -1000, NorthMM: 1000}
	cube := [][3]int64{{0, 0, 0}, {1000, 0, 0}, {1000, 1000, 0}, {0, 1000, 0}, {0, 0, 1000}, {1000, 0, 1000}, {1000, 1000, 1000}, {0, 1000, 1000}}
	cubeFaces := [][]int{{0, 3, 2, 1}, {4, 5, 6, 7}, {0, 1, 5, 4}, {1, 2, 6, 5}, {2, 3, 7, 6}, {3, 0, 4, 7}}
	hull := func(change func(c [][3]int64, f [][]int) ([][3]int64, [][]int)) SolidSpec {
		c := slices.Clone(cube)
		f := make([][]int, len(cubeFaces))
		for i := range cubeFaces {
			f[i] = slices.Clone(cubeFaces[i])
		}
		c, f = change(c, f)
		return SolidSpec{Look: "ground", Collides: true, Corners: c, Faces: f}
	}
	cases := []struct {
		name   string
		bounds Bounds
		solids []SolidSpec
	}{
		{"empty bounds", Bounds{WestMM: 1000, EastMM: 1000, SouthMM: -1000, NorthMM: 1000}, []SolidSpec{floor}},
		{"wider than 1 km", Bounds{WestMM: -600_000, EastMM: 600_000, SouthMM: -1000, NorthMM: 1000}, []SolidSpec{floor}},
		{"nothing collides", bounds, []SolidSpec{{Look: "ground", Box: floor.Box}}},
		{"neither collides nor is drawn", bounds, []SolidSpec{floor, {Box: floor.Box}}},
		{"a look that is no name", bounds, []SolidSpec{{Look: "Ground!", Collides: true, Box: floor.Box}}},
		{"an empty box", bounds, []SolidSpec{{Collides: true, Box: &BoxSpec{0, 0, 0, 1000, 0, 1000}}}},
		{"a box beyond 1 km", bounds, []SolidSpec{{Collides: true, Box: &BoxSpec{0, 1_000_001, 0, 1000, 0, 1000}}}},
		{"a box above the walls' tops", bounds, []SolidSpec{{Collides: true, Box: &BoxSpec{0, 1000, 0, 1000, 0, wallTopMM + 1}}}},
		{"a box and a hull at once", bounds, []SolidSpec{{Collides: true, Box: floor.Box, Corners: cube, Faces: cubeFaces}}},
		{"a hull with a missing face", bounds, []SolidSpec{hull(func(c [][3]int64, f [][]int) ([][3]int64, [][]int) { return c, f[1:] })}},
		{"a hull turned inside out", bounds, []SolidSpec{hull(func(c [][3]int64, f [][]int) ([][3]int64, [][]int) {
			for _, face := range f {
				slices.Reverse(face)
			}
			return c, f
		})}},
		{"a hull with a dent", bounds, []SolidSpec{hull(func(c [][3]int64, f [][]int) ([][3]int64, [][]int) {
			c[6] = [3]int64{500, 500, 400} // the top's north-east corner pushed down into the cube
			return c, f
		})}},
		{"a hull's corner off its map", bounds, []SolidSpec{hull(func(c [][3]int64, f [][]int) ([][3]int64, [][]int) {
			c[0][0] = -2_000_000
			return c, f
		})}},
	}
	for _, tc := range cases {
		if _, err := NewLevel(LevelConfig{Bounds: tc.bounds, Solids: tc.solids}); err == nil {
			t.Errorf("%s: got a level, want an error", tc.name)
		}
	}
	// The cube itself is fine, and a box once its faces are read.
	lv, err := NewLevel(LevelConfig{Bounds: bounds, Solids: []SolidSpec{floor, hull(func(c [][3]int64, f [][]int) ([][3]int64, [][]int) { return c, f })}})
	if err != nil {
		t.Fatalf("a cube given as a hull was refused: %v", err)
	}
	if !lv.solids[1].IsBox() {
		t.Fatal("a cube given as a hull did not become a box")
	}
}

func TestNewLevelAcceptsTheLargestMap(t *testing.T) {
	rows := slices.Repeat([]string{strings.Repeat("#", 200)}, 200) // 1 km x 1 km, all floor, cell by cell
	if got := len(gridOf(rows, 5000).walls); got != 4*200 {
		t.Fatalf("got %d walls, want %d (only around the edge)", got, 4*200)
	}
}

func TestNewLevelKeepsItsOwnCopyOfTheSolids(t *testing.T) {
	box := BoxSpec{-1000, 1000, -1000, 1000, -50, 0}
	solids := []SolidSpec{{Look: "ground", Collides: true, Box: &box}}
	lv, err := NewLevel(LevelConfig{Bounds: Bounds{WestMM: -1000, EastMM: 1000, SouthMM: -1000, NorthMM: 1000}, Solids: solids})
	if err != nil {
		t.Fatal(err)
	}
	box.TopMM = 5000
	solids[0].Look = "edge"
	if d := lv.Drawn()[0]; d.Box.TopMM != 0 || d.Look != "ground" {
		t.Fatalf("changing the caller's solids changed the level: %+v", d)
	}
}

func TestDefaultLevelIsTheZ(t *testing.T) {
	lv := DefaultLevel()
	if b := lv.Bounds(); b != (Bounds{WestMM: -7500, EastMM: 7500, SouthMM: -5000, NorthMM: 5000}) {
		t.Fatalf("its bounds are %+v, want 15 x 10 m around the origin", b)
	}
	// Two floors and eight endless walls collide; the floors and the walls'
	// kerbs are drawn.
	if got, drawn := len(lv.solids), len(lv.Drawn()); got != 10 || drawn != 10 {
		t.Fatalf("it has %d solids that collide and draws %d, want 10 and 10", got, drawn)
	}
	// A Character walks the Z from its first cell to its edges, as on the
	// built map: north to y = 5 m, west to x = -7.5 m, south to the step at y
	// = 0 where cell 1,0 is empty.
	c := DefaultContent()
	b := characterBox
	for _, tc := range []struct {
		name string
		keys Keys
		want physics.Vec3
	}{
		{"north", KeyForward, physics.Vec3{X: physics.FromMM(-5000), Y: physics.FromMM(5000) - b.Max.Y}},
		{"west", KeyLeft, physics.Vec3{X: physics.FromMM(-7500) - b.Min.X, Y: physics.FromMM(2500)}},
		{"south", KeyBack, physics.Vec3{X: physics.FromMM(-5000), Y: -b.Min.Y}},
	} {
		s := joinedOn(c, 1)
		Tick(c, s, []Input{{Kind: Hold, Player: 1, Keys: tc.keys}})
		for range 200 {
			Tick(c, s, nil)
		}
		if got := posOf(t, s, 1); got != tc.want {
			t.Errorf("%s: stopped at %v, want %v", tc.name, got, tc.want)
		}
	}
}

// ----------------------------------------------------------------- held vs pressed, input buffer

func TestTapIsStampedWithItsTick(t *testing.T) {
	s := tap(joined(1), 1, KeyForward)
	if _, ctl := characterOf(t, s, 1); ctl.LastPress[0] != s.Counter {
		t.Fatalf("KeyForward press stamped at tick %d, want %d", ctl.LastPress[0], s.Counter)
	}
}

func TestHoldingWithoutANewPressStampsNothing(t *testing.T) {
	s := holding(joined(1), 1, KeyRight, 5)
	if _, ctl := characterOf(t, s, 1); ctl.LastPress != [keyBits]int64{} {
		t.Fatalf("holding recorded presses: %v", ctl.LastPress)
	}
}

func TestBufferedPressIsUsedOnlyOnce(t *testing.T) {
	s := tap(joined(1), 1, KeyForward)
	_, ctl := characterOf(t, s, 1)
	if !takePress(&ctl, KeyForward, s.Counter) {
		t.Fatal("a fresh press was not available")
	}
	if takePress(&ctl, KeyForward, s.Counter) {
		t.Fatal("the same press was used twice")
	}
}

func TestBufferedPressWaitsBufferTicksThenExpires(t *testing.T) {
	s := tap(joined(1), 1, KeyForward)
	run(s, BufferTicks-1) // the last tick still inside the window
	_, ctl := characterOf(t, s, 1)
	if !takePress(&ctl, KeyForward, s.Counter) {
		t.Fatalf("press gone after %d ticks, want it kept for %d", BufferTicks-1, BufferTicks)
	}

	run(s, 1) // one more: the window is over
	_, ctl = characterOf(t, s, 1)
	if takePress(&ctl, KeyForward, s.Counter) {
		t.Fatalf("press still usable after %d ticks", BufferTicks)
	}
}

func TestTakePressOnlyTakesTheAskedKey(t *testing.T) {
	s := tap(joined(1), 1, KeyForward|KeyRight)
	_, ctl := characterOf(t, s, 1)
	if !takePress(&ctl, KeyRight, s.Counter) || !takePress(&ctl, KeyForward, s.Counter) {
		t.Fatal("two keys pressed together should both be available")
	}
}

// ----------------------------------------------------------------- random walk

// onTheFloor reports whether box b lies entirely on g's floor: inside the
// grid, and over no empty cell.
func onTheFloor(g testGrid, b physics.Box) bool {
	west, _, _, north := g.cellBoundsMM(0, 0)
	_, east, south, _ := g.cellBoundsMM(g.depth-1, g.width-1)
	if b.Min.X < physics.FromMM(west) || b.Max.X > physics.FromMM(east) || b.Min.Y < physics.FromMM(south) || b.Max.Y > physics.FromMM(north) {
		return false
	}
	for row := range g.depth {
		for col := range g.width {
			minX, maxX, minY, maxY := g.cellBoundsMM(row, col)
			if !g.isFloor(row, col) && b.Overlaps(physics.BoxMM(minX, maxX, minY, maxY, -1000, 10_000)) {
				return false
			}
		}
	}
	return true
}

// A long random walk: the held arrows change every 7 ticks for 20 000 ticks,
// and after every tick the Character must be outside every wall and on the
// floor of the Z. "Random" from a fixed seed, so the test does the same thing
// every run. This is the test that catches mistakes at the Z's inside corners.
func TestRandomWalkStaysInsideTheZ(t *testing.T) {
	walls := testZ.walls
	s := joined(1)
	seed := uint32(12345)
	for i := 0; i < 20000; i++ {
		var in []Input
		if i%7 == 0 {
			seed = seed*1664525 + 1013904223                              // a classic pseudo-random step; uint32 wraps around
			in = []Input{{Kind: Hold, Player: 1, Keys: Keys(seed >> 28)}} // top 4 bits: any mix of arrows
		}
		Tick(testContent, s, in)

		body := characterBox.Offset(posOf(t, s, 1))
		for _, w := range walls {
			if body.Overlaps(w) {
				t.Fatalf("tick %d: Character at %v is inside a wall", i, body.Min)
			}
		}
		if !onTheFloor(testZ, body) {
			t.Fatalf("tick %d: Character at %v left the floor", i, body.Min)
		}
	}
}

// Known bug 2 (2026-12-11): the map's walls have no end, so no jump, from
// anywhere and any way, leaves the map. Until then they were 0.5 m high, and
// the 1 m jump cleared them. The random walk above, looking any way and
// jumping as it goes.
func TestJumpingNeverLeavesTheZ(t *testing.T) {
	walls := testZ.walls
	s := joined(1)
	seed := uint32(54321)
	for i := 0; i < 20000; i++ {
		var in []Input
		if i%7 == 0 {
			seed = seed*1664525 + 1013904223
			keys := Keys(seed >> 27) // top 5 bits: any mix of arrows, and Space
			yaw := physics.Angle(seed * 2654435761)
			in = []Input{{Kind: Hold, Player: 1, Keys: keys, Pressed: keys & KeyJump, Yaw: yaw}}
		}
		Tick(testContent, s, in)

		body := characterBox.Offset(posOf(t, s, 1))
		for _, w := range walls {
			if body.Overlaps(w) {
				t.Fatalf("tick %d: Character at %v is inside a wall", i, body.Min)
			}
		}
		if !onTheFloor(testZ, body) {
			t.Fatalf("tick %d: Character at %v left the floor", i, body.Min)
		}
	}
}
