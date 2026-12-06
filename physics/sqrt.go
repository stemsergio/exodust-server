package physics

import "math/bits"

// Isqrt returns ⌊√n⌋ exactly, with integers only (Newton's method).
//
// It starts above the root (n < 2^len, so √n < 2^⌈len/2⌉) and walks down:
// from above, each step lands closer and never below ⌊√n⌋, so the first step
// that stops going down has found it. About 6 steps for any 64-bit n.
func Isqrt(n uint64) uint64 {
	if n < 2 {
		return n
	}
	x := uint64(1) << ((bits.Len64(n) + 1) / 2)
	for {
		y := (x + n/x) / 2
		if y >= x {
			return x
		}
		x = y
	}
}
