package physics

import "testing"

// legs is the game's Character at 30 ticks per second: 2 m/s (4 369 raw per
// tick), full speed in 4 ticks, stopped in 3, 30 % control in the air.
var legs = Walker{Speed: 4369, Accel: 4369 / 4, Decel: 4369 / 3, AirControl: FromMM(300)}

var north = Dir3{Y: UnitOne}

func TestWalkSpeedsUpThenStops(t *testing.T) {
	var v Vec3
	for tick, want := range []Fixed{1092, 2184, 3276, 4368, 4369, 4369} {
		if v = Walk(v, north, legs, true); v != (Vec3{Y: want}) {
			t.Fatalf("tick %d walking north: %v, want %d north", tick+1, v, want)
		}
	}
	for tick, want := range []Fixed{2913, 1457, 1, 0} {
		if v = Walk(v, Dir3{}, legs, true); v != (Vec3{Y: want}) {
			t.Fatalf("tick %d after letting go: %v, want %d north", tick+1, v, want)
		}
	}
}

// M4's "done when": a 20 m/s knockback survives holding "forward". Asking to
// walk never cancels it; only the ground wears it down, Decel per tick.
func TestAKnockbackSurvivesHoldingForward(t *testing.T) {
	knock := FromInt(20) / 30 // 20 m/s, per tick
	v := Vec3{X: knock}       // thrown east, while holding north
	for tick := 1; tick <= 10; tick++ {
		v = Walk(v, north, legs, true)
		if want := knock - Fixed(tick)*legs.Decel; v.X != want {
			t.Fatalf("tick %d: still thrown east at %d, want %d", tick, v.X, want)
		}
	}
	if v.Y != legs.Speed {
		t.Fatalf("walking north at %d after 10 ticks, want full speed %d", v.Y, legs.Speed)
	}
}

func TestLegsNeverPushPastTheirTopSpeed(t *testing.T) {
	// Pushed north at 3 times walking speed, while walking north: the legs add
	// nothing, and the ground brings it down to walking speed, never below.
	v := Vec3{Y: 3 * legs.Speed}
	for range 20 {
		v = Walk(v, north, legs, true)
	}
	if v != (Vec3{Y: legs.Speed}) {
		t.Fatalf("got %v, want walking speed north", v)
	}
}

func TestInTheAirLegsPushLessAndNothingSlows(t *testing.T) {
	v := Walk(Vec3{X: FromMM(500)}, north, legs, false)
	if want := Mul(legs.Accel, legs.AirControl); v.Y != want || v.X != FromMM(500) {
		t.Fatalf("got %v, want %d north and the eastward speed kept", v, want)
	}
	if v = Walk(Vec3{X: FromMM(500)}, Dir3{}, legs, false); v.X != FromMM(500) {
		t.Fatalf("asking for nothing in the air: %v, want the speed kept", v)
	}
}

func TestWalkLeavesFallingAlone(t *testing.T) {
	if v := Walk(Vec3{Z: -714}, north, legs, true); v.Z != -714 {
		t.Fatalf("got %v, want the fall untouched", v)
	}
}
