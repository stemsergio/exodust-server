package physics

import "math/bits"

// Unit is a number in [-1, 1] in fixed point Q30: an int64 whose lowest 30
// bits are the fraction. Sines, cosines and the parts of a direction are
// Units.
//
// 30 fraction bits instead of Fixed's 16, because directions get multiplied
// by long distances: a direction off by 1/65 536 misses by 7.6 mm at 500 m,
// one off by 1/2³⁰ by 0.0005 mm.
type Unit int64

// UnitOne is 1.0 in Unit.
const UnitOne Unit = 1 << 30

// Mul multiplies two Units, rounding toward zero. Both must stay within
// [-2, 2], so that the product fits in 64 bits.
func (u Unit) Mul(v Unit) Unit {
	return u * v / UnitOne
}

// MulUnit scales f by u (a Fixed times a Unit), rounding toward zero. The
// product goes through 128 bits, and with |u| ≤ 1 the result is never longer
// than f, so it never overflows.
func MulUnit(f Fixed, u Unit) Fixed {
	hi, lo := bits.Mul64(abs64(int64(f)), abs64(int64(u)))
	r := Fixed(hi<<34 | lo>>30)
	if (f < 0) != (u < 0) {
		return -r
	}
	return r
}
