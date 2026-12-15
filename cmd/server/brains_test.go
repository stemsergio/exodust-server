package main

import (
	"math"
	"net/http"
	"strings"
	"testing"

	"exodust/server/physics"
	"exodust/server/sim"
)

// guardJSON is an NPC prefab: the seeded character, on the "npc" layer.
var guardJSON = strings.Replace(strings.Replace(characterJSON,
	`"name":"character"`, `"name":"guard"`, 1),
	`"layer":"character"`, `"layer":"npc"`, 1)

// guardedMapJSON is the Z with 5 m cells (x = -7.5..7.5 m, y = -5..5 m),
// built, and one guard in the middle of cell 0,1, at (0, 2.5) m, with brain
// (a JSON object, or "null"). A chair stands in cell 1,2 with the same brain.
func guardedMapJSON(brain string) string {
	return `{"id":9,"name":"Guarded","revision":2,
		"map":{"schemaVersion":1,"bounds":` + zBoundsJSON + `,"solids":` + zSolidsJSON + `,
		       "spawns":[{"x":-5,"y":2.5,"z":0,"heading":180}],
		       "entities":[{"prefab":"guard","x":0,"y":2.5,"z":0,"heading":180,"brain":` + brain + `},
		                   {"prefab":"garden-chair","x":5,"y":-2.5,"z":0,"heading":180,"brain":` + brain + `}]},
		"prefabs":[` + characterJSON + `,` + gardenChairJSON + `,` + guardJSON + `]}`
}

// fetchGuarded returns the guarded map with brain, read as the server reads it.
func fetchGuarded(t *testing.T, brain string) (playedMap, error) {
	t.Helper()
	srv := fakeExodustWeb(t, http.StatusOK, "", guardedMapJSON(brain))
	m, _, err := newMapSource(srv.URL, testKey, 1).fetch("")
	return m, err
}

// patrolNorthSouth goes from the middle of cell 0,1 to the middle of cell 1,1
// and back, waiting 1 s at each end.
const patrolNorthSouth = `{"kind":"patrol","wait":1,"loop":false,"route":[{"x":0,"y":2.5},{"x":0,"y":-2.5}]}`

func TestOnlyEntitiesThatWalkGetABrain(t *testing.T) {
	m, err := fetchGuarded(t, patrolNorthSouth)
	if err != nil {
		t.Fatal(err)
	}
	// The guard walks; the chair has no Control or Mover, so its brain is left out.
	if len(m.brains) != 1 || m.brains[0].placement != 0 {
		t.Fatalf("got brains %+v, want only the guard's (entity 0)", m.brains)
	}
	b := m.brains[0]
	want := brainSpec{kind: patrolBrain, wait: sim.TickRate, route: []point{{0, 2.5}, {0, -2.5}}, loop: false}
	if b.home != (point{0, 2.5}) || b.spec.kind != want.kind || b.spec.wait != want.wait || b.spec.loop ||
		len(b.spec.route) != 2 || b.spec.route[0] != want.route[0] || b.spec.route[1] != want.route[1] {
		t.Fatalf("got %+v, want home (0, 2.5) and %+v", b, want)
	}
}

func TestBadBrainsAreRefused(t *testing.T) {
	cases := map[string]string{
		"an unknown kind":         `{"kind":"dance","wait":1}`,
		"a radius too small":      `{"kind":"wander","wait":1,"radius":0.4}`,
		"a wander without radius": `{"kind":"wander","wait":1}`,
		"a wait too long":         `{"kind":"wander","wait":61,"radius":5}`,
		"a route of one point":    `{"kind":"patrol","wait":1,"route":[{"x":0,"y":2.5}]}`,
		"a route over the void":   `{"kind":"patrol","wait":1,"route":[{"x":0,"y":2.5},{"x":5,"y":2.5}]}`, // cell 0,2 is empty
		"a route point far away":  `{"kind":"patrol","wait":1,"route":[{"x":0,"y":2.5},{"x":999999999,"y":0}]}`,
		"a route point unnamed":   `{"kind":"patrol","wait":1,"route":[{"x":0,"y":2.5},{"y":0}]}`,
	}
	for name, brain := range cases {
		if _, err := fetchGuarded(t, brain); err == nil {
			t.Errorf("%s: got a map, want an error", name)
		}
	}
}

func TestHeadingTo(t *testing.T) {
	cases := []struct {
		to   point
		want physics.Angle
	}{
		{point{0, 1}, 0},
		{point{1, 0}, physics.QuarterTurn},
		{point{0, -1}, physics.HalfTurn},
		{point{-1, 0}, 3 * physics.QuarterTurn},
	}
	for _, tc := range cases {
		if got := headingTo(point{}, tc.to); got != tc.want {
			t.Errorf("towards %v: got %d, want %d", tc.to, got, tc.want)
		}
	}
}

// newTestBrain returns a brain of spec at home, on the test map's level.
func newTestBrain(t *testing.T, spec brainSpec, home point) *brain {
	t.Helper()
	m, err := fetchGuarded(t, "null")
	if err != nil {
		t.Fatal(err)
	}
	m.brains = []placedBrain{{placement: 0, home: home, spec: spec}}
	return newBrainHost(m, nil).brains[0]
}

func TestAPatrolWalksItsRouteBackAndForth(t *testing.T) {
	route := []point{{0, 0}, {1, 0}, {2, 0}}
	b := newTestBrain(t, brainSpec{kind: patrolBrain, route: route, loop: false}, point{})
	// Teleport it to each target as soon as it sets off: the order it picks them in.
	var order []point
	at := point{}
	for tick := int64(1); len(order) < 6; tick++ {
		keys, _ := b.think(tick, at)
		if keys != 0 {
			order = append(order, b.target)
			at = b.target
		}
	}
	// It starts on point 0, so its first walk is to point 1.
	want := []point{{1, 0}, {2, 0}, {1, 0}, {0, 0}, {1, 0}, {2, 0}}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("walked to %v, want %v", order, want)
		}
	}
}

func TestABrainWaitsAtEachPoint(t *testing.T) {
	b := newTestBrain(t, brainSpec{kind: patrolBrain, wait: 30, route: []point{{0, 0}, {3, 0}}, loop: true}, point{})
	if keys, _ := b.think(1, point{}); keys != 0 {
		t.Fatal("it set off at once: it starts on its first point, and must wait there")
	}
	if keys, _ := b.think(30, point{}); keys != 0 {
		t.Fatal("it set off before its 30 ticks of waiting")
	}
	keys, yaw := b.think(31, point{})
	if keys != sim.KeyForward || yaw != physics.QuarterTurn {
		t.Fatalf("after waiting: keys %04b towards %d, want forward towards east", keys, yaw)
	}
}

func TestAStuckBrainGivesUp(t *testing.T) {
	b := newTestBrain(t, brainSpec{kind: patrolBrain, route: []point{{0, 0}, {3, 0}}, loop: true}, point{})
	b.think(1, point{})                            // on point 0: there already
	if keys, _ := b.think(2, point{}); keys == 0 { // off to point 1
		t.Fatal("it didn't set off")
	}
	// It never moves (a wall): it gives up within stuckTicks, then sets off again.
	gaveUp := false
	for tick := int64(3); tick < 3+stuckTicks+2; tick++ {
		if keys, _ := b.think(tick, point{}); keys == 0 {
			gaveUp = true
		}
	}
	if !gaveUp {
		t.Fatalf("still walking into the wall after %d ticks", stuckTicks)
	}
}

func TestAWandererStaysNearHomeOverTheFloor(t *testing.T) {
	// Home in the middle of cell 0,1 of the Z, radius 10 m: much of the circle
	// is over empty cells or off the map, and none of its targets may be.
	home := point{0, 2.5}
	b := newTestBrain(t, brainSpec{kind: wanderBrain, radius: 10}, home)
	for range 200 {
		p := b.pick()
		if math.Hypot(p.x-home.x, p.y-home.y) > 10+1e-9 {
			t.Fatalf("picked %v, more than 10 m from home", p)
		}
		if !b.world.Over(int64(math.Round(p.x*1000)), int64(math.Round(p.y*1000))) {
			t.Fatalf("picked %v, not over the floor", p)
		}
	}
}

func TestABrokenBrainStops(t *testing.T) {
	b := newTestBrain(t, brainSpec{kind: patrolBrain, route: nil}, point{}) // no route: picking panics
	b.intent.Store(uint64(sim.KeyForward) << 32)
	b.decide(1, brainSight{alive: true})
	if !b.broken || b.intent.Load() != 0 {
		t.Fatalf("broken %v, intent %x: want switched off and still", b.broken, b.intent.Load())
	}
}

func TestTheHostDrivesTheGuard(t *testing.T) {
	// The whole path, without goroutines: brains' inputs into sim, the world
	// ticks, the host sees it and thinks, as the instance's loop does.
	m, err := fetchGuarded(t, patrolNorthSouth)
	if err != nil {
		t.Fatal(err)
	}
	h := newBrainHost(m, nil)
	state := sim.NewState(m.content)
	minY, backNorth := math.Inf(1), false
	for range 300 { // 10 s: wait 1 s, walk 5 m south (2.5 s), wait 1 s, walk back
		sim.Tick(m.content, state, h.appendInputs(nil))
		h.see(state)
		h.think(<-h.frames)
		v, ok := state.View(sim.PlacedEntity(0))
		if !ok {
			t.Fatal("the guard is gone")
		}
		y := metres(v.Pos.Y)
		minY = math.Min(minY, y)
		if minY < -2 && y > 0 {
			backNorth = true
		}
	}
	if minY > -2 {
		t.Fatalf("the guard got no further south than y = %.2f m; its second point is at -2.5", minY)
	}
	if !backNorth {
		t.Fatal("the guard never walked back north")
	}
}
