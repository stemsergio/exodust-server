package physics

import (
	"math"
	"math/rand/v2"
	"testing"
)

// radians turns an Angle into float64 radians, only to compare with math.
func radians(a Angle) float64 {
	return float64(a) * (2 * math.Pi / (1 << 32))
}

func TestHalfPiConstant(t *testing.T) {
	if got := float64(halfPiQ62) / (1 << 62); math.Abs(got-math.Pi/2) > 1e-15 {
		t.Fatalf("halfPiQ62 is %.17f, want π/2", got)
	}
}

func TestTableEnds(t *testing.T) {
	if sinTable[0] != 0 || sinTable[sinSteps] != 1<<30 {
		t.Fatalf("the table runs from %d to %d, want 0 to 2³⁰", sinTable[0], sinTable[sinSteps])
	}
}

func TestDegrees(t *testing.T) {
	cases := []struct {
		deg  int64
		want Angle
	}{
		{0, 0},
		{45, QuarterTurn / 2},
		{90, QuarterTurn},
		{180, HalfTurn},
		{270, 3 * QuarterTurn},
		{360, 0},
		{450, QuarterTurn},
		{-90, 3 * QuarterTurn},
		{1, 11930464}, // 11 930 464.71, toward zero
	}
	for _, c := range cases {
		if got := Degrees(c.deg); got != c.want {
			t.Errorf("Degrees(%d) = %d, want %d", c.deg, got, c.want)
		}
	}
}

func TestQuartersAreExact(t *testing.T) {
	cases := []struct {
		a        Angle
		sin, cos Unit
	}{
		{0, 0, UnitOne},
		{QuarterTurn, UnitOne, 0},
		{HalfTurn, 0, -UnitOne},
		{3 * QuarterTurn, -UnitOne, 0},
	}
	for _, c := range cases {
		if s, co := Sin(c.a), Cos(c.a); s != c.sin || co != c.cos {
			t.Errorf("angle %d: sin %d, cos %d; want %d, %d", c.a, s, co, c.sin, c.cos)
		}
	}
}

// TestSinMatchesFloat64 compares with math.Sin and math.Cos around the whole
// turn: every 4 096th angle (2²⁰ of them) and as many random ones.
func TestSinMatchesFloat64(t *testing.T) {
	const maxOff = 22 // Units: 19.7 from the straight lines, plus rounding
	worst := 0.0
	check := func(a Angle, name string, got Unit, want float64) {
		off := math.Abs(float64(got) - want*float64(UnitOne))
		worst = max(worst, off)
		if off > maxOff {
			t.Fatalf("%s(%d) = %d, want %.1f: off by %.1f Units", name, a, got, want*float64(UnitOne), off)
		}
	}
	r := rand.New(rand.NewPCG(7, 8))
	for i := range 1 << 20 {
		for _, a := range []Angle{Angle(i << 12), Angle(r.Uint32())} {
			check(a, "sin", Sin(a), math.Sin(radians(a)))
			check(a, "cos", Cos(a), math.Cos(radians(a)))
		}
	}
	t.Logf("worst: %.2f Units (%.2g)", worst, worst/float64(UnitOne))
}

func TestSinIsOdd(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 10))
	for range 100_000 {
		a := Angle(r.Uint32())
		if Sin(-a) != -Sin(a) {
			t.Fatalf("sin(-%d) = %d, but sin(%d) = %d", a, Sin(-a), a, Sin(a))
		}
	}
}

func TestDirections(t *testing.T) {
	cases := []struct {
		name string
		got  Dir3
		want Dir3
	}{
		{"north", HeadingDir(0), Dir3{Y: UnitOne}},
		{"east", HeadingDir(QuarterTurn), Dir3{X: UnitOne}},
		{"south", HeadingDir(HalfTurn), Dir3{Y: -UnitOne}},
		{"west", HeadingDir(3 * QuarterTurn), Dir3{X: -UnitOne}},
		{"straight up", AimDir(Degrees(123), QuarterTurn), Dir3{Z: UnitOne}},
		{"east, level", AimDir(QuarterTurn, 0), Dir3{X: UnitOne}},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, c.got, c.want)
		}
	}
}

// TestSniperAt500m is M0's precision goal (plan step 2): a point 500 m away
// along any heading, or any heading and pitch, lands within 0.1 mm of the
// float64 answer. A head is about 200 mm across.
func TestSniperAt500m(t *testing.T) {
	const tolerance = 0.1 / 1000 * float64(One) // 0.1 mm in raw units: 6.55
	distance := FromInt(500)
	worst := 0.0
	check := func(heading, pitch Angle, got Vec3) {
		h, p := radians(heading), radians(pitch)
		want := [3]float64{500 * math.Sin(h) * math.Cos(p), 500 * math.Cos(h) * math.Cos(p), 500 * math.Sin(p)}
		for i, g := range [3]Fixed{got.X, got.Y, got.Z} {
			off := math.Abs(float64(g) - want[i]*float64(One))
			worst = max(worst, off)
			if off > tolerance {
				t.Fatalf("heading %d, pitch %d: part %d is %d raw, want %.1f: off by %.4f mm",
					heading, pitch, i, g, want[i]*float64(One), off/float64(One)*1000)
			}
		}
	}
	for i := range 1 << 16 {
		heading := Angle(i << 16)
		check(heading, 0, HeadingDir(heading).Scale(distance))
	}
	r := rand.New(rand.NewPCG(11, 12))
	for range 200_000 {
		heading := Angle(r.Uint32())
		pitch := Degrees(r.Int64N(161)-80) + Angle(r.Uint32()>>8) // about -80° to 81°
		check(heading, pitch, AimDir(heading, pitch).Scale(distance))
	}
	t.Logf("worst: %.4f mm", worst/float64(One)*1000)
}
