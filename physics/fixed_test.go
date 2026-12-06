package physics

import (
	"math/rand/v2"
	"testing"
)

func TestFromMMRoundsTowardZero(t *testing.T) {
	cases := []struct {
		mm   int64
		want Fixed
	}{
		{0, 0},
		{2500, 163840},
		{2550, 167116},   // 167 116.8 raw
		{-2550, -167116}, // its mirror image, not -167 117
	}
	for _, c := range cases {
		if got := FromMM(c.mm); got != c.want {
			t.Errorf("FromMM(%d) = %d, want %d", c.mm, got, c.want)
		}
	}
}

func TestMulIsSymmetric(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2)) // a fixed seed: the same numbers every run
	for range 100_000 {
		a := Fixed(r.Int64N(2_000_000_000) - 1_000_000_000) // up to ±15 km
		b := Fixed(r.Int64N(2_000_000_000) - 1_000_000_000)
		p := Mul(a, b)
		if Mul(-a, b) != -p || Mul(a, -b) != -p || Mul(-a, -b) != p || Mul(b, a) != p {
			t.Fatalf("Mul(%d, %d) = %d, but the signs or the order change it", a, b, p)
		}
	}
}

// TestDampingDecaysBothSignsToZero is M0's first "done when", and "The
// classic fixed-point bug" of PHYSICS.md: with a plain >> 16, a negative speed
// gets stuck at -49 raw forever, and every body at rest drifts.
func TestDampingDecaysBothSignsToZero(t *testing.T) {
	keep := FromMM(980) // 98 % of the speed survives each tick
	up, down := FromMM(500), FromMM(-500)
	for tick := 1; tick <= 2000; tick++ {
		up, down = Mul(up, keep), Mul(down, keep)
		if down != -up {
			t.Fatalf("tick %d: %d and %d are not mirror images", tick, up, down)
		}
	}
	if up != 0 || down != 0 {
		t.Fatalf("after 2 000 ticks: %d and %d, want both 0", up, down)
	}
}

// 50 km × 50 km: the raw product, (3.3 × 10⁹)², does not fit in an int64,
// but Mul goes through 128 bits.
func TestMulDoesNotOverflowInTheMiddle(t *testing.T) {
	if got, want := Mul(FromInt(50_000), FromInt(50_000)), FromInt(2_500_000_000); got != want {
		t.Fatalf("got %d, want %d", got, want)
	}
}

func TestDivRoundsTowardZero(t *testing.T) {
	cases := []struct {
		a, b, want Fixed
	}{
		{FromInt(1), FromInt(3), 21845},   // 21 845.33
		{FromInt(-1), FromInt(3), -21845}, // its mirror image
		{FromInt(6), FromInt(-4), FromMM(-1500)},
	}
	for _, c := range cases {
		if got := Div(c.a, c.b); got != c.want {
			t.Errorf("Div(%d, %d) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestUnitProducts(t *testing.T) {
	half := UnitOne / 2
	if got := half.Mul(half); got != UnitOne/4 {
		t.Errorf("0.5 × 0.5 = %d, want %d", got, UnitOne/4)
	}
	if got := (-half).Mul(half); got != -UnitOne/4 {
		t.Errorf("-0.5 × 0.5 = %d, want %d", got, -UnitOne/4)
	}
	cases := []struct {
		f    Fixed
		u    Unit
		want Fixed
	}{
		{FromInt(500), half, FromInt(250)},
		{FromInt(-500), half, FromInt(-250)},
		{1, half, 0},  // 0.5 raw: toward zero
		{-1, half, 0}, // and its mirror image, not -1
		{FromInt(1_000_000_000), UnitOne, FromInt(1_000_000_000)}, // no overflow in the middle
	}
	for _, c := range cases {
		if got := MulUnit(c.f, c.u); got != c.want {
			t.Errorf("MulUnit(%d, %d) = %d, want %d", c.f, c.u, got, c.want)
		}
	}
}
