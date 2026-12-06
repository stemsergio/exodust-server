package physics

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

func TestIsqrtEdges(t *testing.T) {
	cases := []struct{ n, want uint64 }{
		{0, 0}, {1, 1}, {2, 1}, {3, 1}, {4, 2}, {8, 2}, {9, 3},
		{1<<32 - 1, 65535},
		{1 << 32, 65536},
		{(1<<32 - 1) * (1<<32 - 1), 1<<32 - 1}, // the largest perfect square
		{1<<64 - 1, 1<<32 - 1},
	}
	for _, c := range cases {
		if got := Isqrt(c.n); got != c.want {
			t.Errorf("Isqrt(%d) = %d, want %d", c.n, got, c.want)
		}
	}
}

// TestIsqrtExactOn2MRandomValues is M0's second "done when": r = Isqrt(n) is
// the one integer with r² ≤ n < (r+1)², checked in 128 bits so that the
// squares cannot overflow.
func TestIsqrtExactOn2MRandomValues(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for i := range 2_000_000 {
		n := r.Uint64() >> (i % 64) // every size, from 64 bits down to 1
		root := Isqrt(n)
		if hi, lo := bits.Mul64(root, root); hi != 0 || lo > n {
			t.Fatalf("Isqrt(%d) = %d: its square is above n", n, root)
		}
		if hi, lo := bits.Mul64(root+1, root+1); hi == 0 && lo <= n {
			t.Fatalf("Isqrt(%d) = %d: %d fits too", n, root, root+1)
		}
	}
}
