package physics

import "math/bits"

// Angle is a turn: a uint32 where a full turn is 2³², so it wraps by itself
// (0 − 1 is the unit just before 0). Headings are measured like a compass:
// 0 points to +Y (north), a quarter turn to +X (east), clockwise seen from
// above (../COORDINATES.md).
//
// One unit is 1.46 × 10⁻⁹ rad: aim at 500 m moves in steps of 0.0007 mm.
type Angle uint32

const (
	QuarterTurn Angle = 1 << 30 // 90°
	HalfTurn    Angle = 1 << 31 // 180°
)

// Degrees converts whole degrees, of any sign or size, to an Angle, rounding
// toward zero: 90 -> QuarterTurn; -90 and 270 -> three quarter turns.
func Degrees(deg int64) Angle {
	d := deg % 360
	if d < 0 {
		d += 360
	}
	return Angle(d << 32 / 360)
}

// Sin returns the sine of a, read from sinTable and interpolated: within
// 22 Units (2.1 × 10⁻⁸) of the exact value, 0.01 mm at 500 m.
func Sin(a Angle) Unit {
	quarter := a >> 30           // which quarter turn: 0 to 3
	p := uint32(a) & (1<<30 - 1) // how far into it: 0 ≤ p < 2³⁰
	if quarter%2 == 1 {
		p = 1<<30 - p // the 2nd and 4th quarters mirror the 1st: 0 < p ≤ 2³⁰
	}
	s := sinFirstQuarter(p)
	if quarter >= 2 {
		return -s // the 3rd and 4th quarters are the first two, negative
	}
	return s
}

// Cos returns the cosine of a: the sine a quarter turn later.
func Cos(a Angle) Unit {
	return Sin(a + QuarterTurn)
}

// HeadingDir returns the direction on the floor that heading h points to:
// (sin h, cos h, 0). North (0) is (0, 1, 0); east (a quarter turn) is (1, 0, 0).
func HeadingDir(h Angle) Dir3 {
	return Dir3{X: Sin(h), Y: Cos(h)}
}

// AimDir returns the direction of heading tilted up by pitch (a quarter turn
// is straight up; below the horizon is a negative pitch, wrapped):
// (sin h · cos p, cos h · cos p, sin p).
func AimDir(heading, pitch Angle) Dir3 {
	c := Cos(pitch)
	return Dir3{X: Sin(heading).Mul(c), Y: Cos(heading).Mul(c), Z: Sin(pitch)}
}

// The table: sinSteps steps cover a quarter turn, so each step is
// 2³⁰ / 4 096 = 2¹⁸ angle units (stepBits).
const (
	sinSteps = 4096
	stepBits = 18
)

// sinFirstQuarter returns the sine at p units into the first quarter turn
// (0 ≤ p ≤ 2³⁰), on the straight line between the two table entries around
// p. The sine grows in this quarter, so the step up is never negative and
// dropping the low bits rounds toward zero.
func sinFirstQuarter(p uint32) Unit {
	i := p >> stepBits
	if i == sinSteps {
		return Unit(sinTable[sinSteps])
	}
	low, high := int64(sinTable[i]), int64(sinTable[i+1])
	frac := int64(p & (1<<stepBits - 1))
	return Unit(low + (high-low)*frac>>stepBits)
}

// sinTable[i] is the sine of i/4 096 of a quarter turn, for i from 0 to
// 4 096 (0° to 90°, both included), in Unit, rounded to the nearest. 4 097
// int32: 16 KB, small enough for the processor's fastest cache.
//
// Straight lines between entries miss the curve by at most
// (π/8 192)² / 8 = 1.8 × 10⁻⁸: 19.7 Units, 0.009 mm at 500 m.
//
// It is computed at start-up with integers only, so every machine gets the
// same bits. (math.Sin works in float64, which may round its last bit
// differently on different processors.)
var sinTable = buildSinTable()

func buildSinTable() (t [sinSteps + 1]int32) {
	for i := range t {
		// The angle in radians, Q62: π/2 · i / 4 096. The product needs 128 bits.
		hi, lo := bits.Mul64(halfPiQ62, uint64(i))
		x := hi<<52 | lo>>12
		// Q62 -> Q30, rounded to the nearest.
		t[i] = int32((sinQ62(x) + 1<<31) >> 32)
	}
	return t
}

// halfPiQ62 is π/2 with 62 fraction bits, rounded to the nearest:
// 1.5707963267948966192… × 2⁶² = 7 244 019 458 077 122 842.38…
const halfPiQ62 = 7244019458077122842

// sinQ62 returns sin x for 0 ≤ x ≤ π/2, x and the result with 62 fraction
// bits, adding up the Taylor series x − x³/3! + x⁵/5! − … until its terms
// vanish (about 13 of them). The partial sums stay between 0 and π/2, so
// unsigned integers hold them.
func sinQ62(x uint64) uint64 {
	x2 := mulQ62(x, x)
	sum, term := x, x
	for k := uint64(1); term != 0; k++ {
		term = mulQ62(term, x2) / (2 * k * (2*k + 1)) // x^(2k+1) / (2k+1)!
		if k%2 == 1 {
			sum -= term
		} else {
			sum += term
		}
	}
	return sum
}

// mulQ62 multiplies two Q62 numbers whose product is below 4.
func mulQ62(a, b uint64) uint64 {
	hi, lo := bits.Mul64(a, b)
	return hi<<2 | lo>>62
}
