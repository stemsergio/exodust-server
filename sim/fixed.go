package sim

// Fixed is a number in fixed point Q48.16: an int64 whose lowest 16 bits are
// the fraction. One metre is One (65 536); the smallest step is 1/65 536 m,
// about 0.015 mm.
//
// Why not float64? Floats can round differently depending on the order of the
// operations, the compiler and the CPU, so two machines running the same ticks
// could slowly drift apart. Integers give the same answer everywhere. They
// also compare exactly: "touching a wall" is an exact equality here, with no
// tolerance like the browser prototype needed.
//
// Stopgap: this is only what the chair needs. The real math library is
// milestone M0 of the physics engine (Isaac/PHYSICS.md); once it exists, sim
// uses that instead.
type Fixed int64

// One is 1.0 (one metre) in Fixed.
const One Fixed = 1 << 16

// FromMM converts whole millimetres to Fixed: 2500 mm -> 163 840.
//
// Every helper here rounds toward zero, the project's rule, and Go's integer
// division already does: 2550 mm is 167 116.8 raw and becomes 167 116, and
// -2550 mm becomes -167 116, its exact mirror image.
func FromMM(mm int64) Fixed {
	return Fixed(mm * int64(One) / 1000)
}

// Mul multiplies two Fixed values, rounding toward zero.
//
// The raw product has 32 fraction bits (16 + 16); dividing by One leaves 16.
// Division, never >> 16: shifting rounds negative numbers toward minus
// infinity (see "The classic fixed-point bug" in Isaac/PHYSICS.md).
func Mul(a, b Fixed) Fixed {
	return Fixed(int64(a) * int64(b) / int64(One))
}

// PerTick turns an amount per second (a speed in m/s) into the amount per
// tick the simulation works with, rounding toward zero.
// 2 m/s at 30 ticks per second: 131 072 / 30 = 4 369.07 -> 4 369 (0.0667 m).
func PerTick(perSecond Fixed) Fixed {
	return perSecond / TickRate
}
