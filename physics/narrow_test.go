package physics

import (
	"math/rand/v2"
	"testing"
)

// standing is a capsule 0.5 m across and 0.75 m tall. Lengths in these tests
// are multiples of 125 mm, the ones Fixed holds exactly (125 mm = 8 192 raw),
// so the expected gaps can be compared with ==.
var standing = Capsule(FromMM(250), FromMM(750))

func TestCapsuleOnABox(t *testing.T) {
	floor := BoxMM(-1000, 1000, -1000, 1000, -500, 0)
	n, gap := capsuleBox(Vec3{Z: FromMM(30)}, standing, floor) // 3 cm above it
	if n != (Dir3{Z: UnitOne}) || gap != FromMM(30) {
		t.Fatalf("got %v and gap %d, want straight up and %d", n, gap, FromMM(30))
	}
}

func TestCapsuleBesideABox(t *testing.T) {
	wall := BoxMM(-1000, 1000, -1000, 1000, 0, 2000)
	n, gap := capsuleBox(Vec3{X: FromMM(-1300)}, standing, wall) // its axis 30 cm west of the box
	if n != (Dir3{X: -UnitOne}) || gap != FromMM(50) {
		t.Fatalf("got %v and gap %d, want west and %d", n, gap, FromMM(50))
	}
}

func TestCapsuleInsideABoxTakesTheShortestWayOut(t *testing.T) {
	// A tall box around a standing capsule: out through the floor (0.75 m)
	// is shorter than out through any side (1.25 m) or the top (2 m).
	box := BoxMM(-1000, 1000, -1000, 1000, 0, 2000)
	n, gap := capsuleBox(Vec3{}, standing, box)
	if n != (Dir3{Z: -UnitOne}) || gap != -FromMM(750) {
		t.Fatalf("got %v and gap %d, want down and %d", n, gap, -FromMM(750))
	}
}

func TestStackedCapsulesFaceUpAndDown(t *testing.T) {
	n, gap := capsuleCapsule(Vec3{Z: FromMM(875)}, standing, Vec3{}, standing) // a's bottom 12.5 cm above b's top
	if n != (Dir3{Z: UnitOne}) || gap != FromMM(125) {
		t.Fatalf("got %v and gap %d, want up and %d", n, gap, FromMM(125))
	}
}

// Rule 7: the gap is the same both ways round, and the direction flips.
func TestTouchIsSymmetric(t *testing.T) {
	r := rand.New(rand.NewPCG(15, 16))
	shapes := []Shape{standing, Capsule(FromMM(400), FromMM(1800)), BoxOf(chair), BoxOf(BoxMM(-100, 100, -100, 100, 0, 3000))}
	randomBody := func() Body {
		return Body{
			Shape: shapes[r.IntN(len(shapes))],
			Pos:   Vec3{X: FromMM(r.Int64N(3000) - 1500), Y: FromMM(r.Int64N(3000) - 1500), Z: FromMM(r.Int64N(1000) - 500)},
		}
	}
	for range 10_000 {
		a, b := randomBody(), randomBody()
		if a.Pos == b.Pos {
			continue // the same spot: any way out is right, so none is checked
		}
		nab, gab := touch(&a, &b)
		nba, gba := touch(&b, &a)
		if gab != gba || nab != nba.Neg() {
			t.Fatalf("a %+v, b %+v: a-b gives %v, %d; b-a gives %v, %d", a, b, nab, gab, nba, gba)
		}
	}
}
