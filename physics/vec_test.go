package physics

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestLength(t *testing.T) {
	cases := []struct {
		v    Vec3
		want Fixed
	}{
		{Vec3{}, 0},
		{Vec3{FromInt(3), FromInt(4), 0}, FromInt(5)},
		{Vec3{FromInt(-3), 0, FromInt(-4)}, FromInt(5)},
		{Vec3{FromInt(2), FromInt(3), FromInt(6)}, FromInt(7)},
		// Past the exact range (32 768 m per part), still right.
		{Vec3{FromInt(60_000), FromInt(80_000), 0}, FromInt(100_000)},
	}
	for _, c := range cases {
		if got := c.v.Length(); got != c.want {
			t.Errorf("%v.Length() = %d, want %d", c.v, got, c.want)
		}
	}
}

func TestNormalize(t *testing.T) {
	d, ok := Vec3{FromInt(3), FromInt(4), 0}.Normalize()
	if want := (Dir3{644245094, 858993459, 0}); !ok || d != want { // 0.6 and 0.8, toward zero
		t.Errorf("got %v, %v; want %v", d, ok, want)
	}
	d, ok = Vec3{FromInt(-3), FromInt(-4), 0}.Normalize()
	if want := (Dir3{-644245094, -858993459, 0}); !ok || d != want {
		t.Errorf("got %v, %v; want the mirror image %v", d, ok, want)
	}
	if _, ok := (Vec3{}).Normalize(); ok {
		t.Error("the zero vector got a direction")
	}
}

// TestNormalizeIsPreciseAtEverySize: from parts of 1 raw (0.015 mm) to parts
// of 2⁴⁶ raw (10⁶ km), each part of the direction is within 3 Units of the
// float64 answer.
func TestNormalizeIsPreciseAtEverySize(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for range 100_000 {
		s := int64(1) << (1 + r.IntN(46)) // parts between -s and s
		v := Vec3{Fixed(r.Int64N(2*s) - s), Fixed(r.Int64N(2*s) - s), Fixed(r.Int64N(2*s) - s)}
		d, ok := v.Normalize()
		if v == (Vec3{}) {
			if ok {
				t.Fatal("the zero vector got a direction")
			}
			continue
		}
		x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
		l := math.Sqrt(x*x + y*y + z*z)
		parts := [3][2]float64{{float64(d.X), x / l}, {float64(d.Y), y / l}, {float64(d.Z), z / l}}
		for i, p := range parts {
			if off := math.Abs(p[0] - p[1]*float64(UnitOne)); off > 3 {
				t.Fatalf("%v: part %d of %v is off by %.1f Units", v, i, d, off)
			}
		}
	}
}

func TestDotProducts(t *testing.T) {
	v := Vec3{FromInt(1), FromInt(2), FromInt(3)}
	if got := v.Dot(Vec3{FromInt(4), FromInt(5), FromInt(6)}); got != FromInt(32) {
		t.Errorf("(1, 2, 3) · (4, 5, 6) = %d, want %d", got, FromInt(32))
	}
	east := Dir3{X: UnitOne}
	if got := east.Dot(Vec3{FromInt(3), FromInt(4), FromInt(5)}); got != FromInt(3) {
		t.Errorf("(3, 4, 5) reaches %d along east, want %d", got, FromInt(3))
	}
	if got := east.Scale(FromInt(500)); got != (Vec3{X: FromInt(500)}) {
		t.Errorf("500 m east = %v", got)
	}
}
