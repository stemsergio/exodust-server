package physics

import "math/bits"

// Fixed is a number in fixed point Q48.16: an int64 whose lowest 16 bits are
// the fraction. One metre is One (65 536); the smallest step is 1/65 536 m,
// about 0.015 mm.
type Fixed int64

// One is 1.0 (one metre) in Fixed.
const One Fixed = 1 << 16

// FromInt converts a whole number (of metres) to Fixed: 3 -> 196 608.
func FromInt(n int64) Fixed {
	return Fixed(n) * One
}

// FromMM converts whole millimetres to Fixed, rounding toward zero:
// 2500 mm -> 163 840; 2550 mm is 167 116.8 raw and becomes 167 116, and
// -2550 mm becomes -167 116, its exact mirror image.
func FromMM(mm int64) Fixed {
	return Fixed(mm * int64(One) / 1000)
}

// Mul multiplies two Fixed values, rounding toward zero.
//
// The product goes through 128 bits, so it never overflows in the middle:
// only a result beyond the Fixed range (about 1.4 × 10¹⁴) would. The raw
// product has 32 fraction bits (16 + 16). Dropping 16 of them from the
// magnitude and then putting the sign back rounds toward zero; a plain >> 16
// on a negative number would round toward minus infinity instead.
func Mul(a, b Fixed) Fixed {
	hi, lo := bits.Mul64(abs64(int64(a)), abs64(int64(b)))
	r := Fixed(hi<<48 | lo>>16)
	if (a < 0) != (b < 0) {
		return -r
	}
	return r
}

// Div divides a by b, rounding toward zero. Like Go's own integer division,
// it panics if b is 0. a must stay below 2⁴⁷ raw (2 × 10⁹ m).
func Div(a, b Fixed) Fixed {
	return Fixed(int64(a) << 16 / int64(b))
}

// abs64 returns |v| as a uint64. It works for math.MinInt64 too: 2⁶³.
func abs64(v int64) uint64 {
	if v < 0 {
		return uint64(-v)
	}
	return uint64(v)
}
