package physics

import "testing"

// gravity30Hz is 9.81 m/s² at 30 ticks per second, as sim's physicsConfig has
// it: 9.81 × 65 536 / 900 = 714 raw per tick².
const gravity30Hz Fixed = 714

// M2's "done when": the jump's height matches what was asked within 1 mm,
// on the engine's own steps, for heights from 5 cm to 20 m.
func TestJumpSpeedReachesTheHeightOnTheEnginesSteps(t *testing.T) {
	for mm := int64(50); mm <= 20_000; mm += 50 {
		h := FromMM(mm)
		v := JumpSpeed(h, gravity30Hz)
		top := JumpTop(v, gravity30Hz)
		if top < h || top-h > FromMM(1) {
			t.Fatalf("%d mm: speed %d climbs %d raw, want %d to %d", mm, v, top, h, h+FromMM(1))
		}
		if JumpTop(v-1, gravity30Hz) >= h {
			t.Fatalf("%d mm: speed %d is not the smallest that gets there", mm, v)
		}
	}
}

func TestJumpTopIsWhatStepClimbs(t *testing.T) {
	// A body alone over a floor far below, leaving at the speed for 1.2 m:
	// the highest it gets in Step is JumpTop, and within 1 mm of 1.2 m.
	h := FromMM(1200)
	v := JumpSpeed(h, gravity30Hz)
	bodies := []Body{{Kind: Dynamic, Vel: Vec3{Z: v}, InvMass: One, GravityScale: One}}
	cfg := Config{Gravity: gravity30Hz, Iterations: 1, CellSize: FromInt(2)}
	var sp Space
	var highest Fixed
	for range 60 {
		sp.Step(bodies, emptyWorld{}, cfg, nil)
		highest = max(highest, bodies[0].Pos.Z)
	}
	if want := JumpTop(v, gravity30Hz); highest != want {
		t.Fatalf("Step climbed %d raw, JumpTop says %d", highest, want)
	}
	if highest < h || highest-h > FromMM(1) {
		t.Fatalf("Step climbed %d raw, want within 1 mm above %d", highest, h)
	}
}

func TestNoJumpWithoutHeightOrGravity(t *testing.T) {
	if v := JumpSpeed(0, gravity30Hz); v != 0 {
		t.Fatalf("a jump of no height: speed %d", v)
	}
	if v := JumpSpeed(One, 0); v != 0 {
		t.Fatalf("a jump without gravity: speed %d", v)
	}
}

// emptyWorld is a static world with nothing in it: no walls, no ground.
type emptyWorld struct{}

func (emptyWorld) SolidsNear(_ Box, into []Box) []Box { return into }
func (emptyWorld) GroundAt(_, _ Fixed) (Fixed, bool)  { return 0, false }
