package physics

import "math/bits"

// Vec3 is a point or a displacement in Fixed: metres along X (east), Y
// (north) and Z (up). A velocity is a Vec3 too, in metres per tick.
type Vec3 struct {
	X, Y, Z Fixed
}

// Add returns v + w.
func (v Vec3) Add(w Vec3) Vec3 { return Vec3{v.X + w.X, v.Y + w.Y, v.Z + w.Z} }

// Sub returns v − w: the displacement from w to v.
func (v Vec3) Sub(w Vec3) Vec3 { return Vec3{v.X - w.X, v.Y - w.Y, v.Z - w.Z} }

// Neg returns −v.
func (v Vec3) Neg() Vec3 { return Vec3{-v.X, -v.Y, -v.Z} }

// Scale returns v × f, each part rounded toward zero.
func (v Vec3) Scale(f Fixed) Vec3 { return Vec3{Mul(v.X, f), Mul(v.Y, f), Mul(v.Z, f)} }

// Dot returns v · w. Each of its three products rounds toward zero.
func (v Vec3) Dot(w Vec3) Fixed { return Mul(v.X, w.X) + Mul(v.Y, w.Y) + Mul(v.Z, w.Z) }

// Length returns |v|, rounded down to a whole raw unit.
//
// Exact while every part is shorter than 32 768 m (2³¹ raw): the three
// squares then add up below 2⁶⁴. A longer vector first drops as many low bits
// as that takes, so it loses a little precision (one part in 2³¹) but never
// overflows.
func (v Vec3) Length() Fixed {
	x, y, z := abs64(int64(v.X)), abs64(int64(v.Y)), abs64(int64(v.Z))
	shift := 0
	if n := bits.Len64(max(x, y, z)); n > 31 {
		shift = n - 31
	}
	x, y, z = x>>shift, y>>shift, z>>shift
	return Fixed(Isqrt(x*x+y*y+z*z) << shift)
}

// Normalize returns the direction of v as a unit vector, and false for the
// zero vector, which has none. Each part is within 3 Units of the exact
// answer, at every size from 1 raw to the longest Fixed.
func (v Vec3) Normalize() (Dir3, bool) {
	x, y, z := abs64(int64(v.X)), abs64(int64(v.Y)), abs64(int64(v.Z))
	m := max(x, y, z)
	if m == 0 {
		return Dir3{}, false
	}
	// Resizing a vector keeps its direction. Bring its longest part to exactly
	// 31 bits, up or down: the squares still add up below 2⁶⁴, and the length
	// gets at least 30 significant bits, as many as a Unit holds. (Dividing by
	// the length of a tiny vector as it is, say 3 raw, would be off by 1/3.)
	if n := bits.Len64(m); n < 31 {
		x, y, z = x<<(31-n), y<<(31-n), z<<(31-n)
	} else {
		x, y, z = x>>(n-31), y>>(n-31), z>>(n-31)
	}
	l := Isqrt(x*x + y*y + z*z)
	return Dir3{unitPart(x, l, v.X < 0), unitPart(y, l, v.Y < 0), unitPart(z, l, v.Z < 0)}, true
}

// unitPart returns c / l as a Unit, rounding toward zero, negative if neg.
// c is one part of a vector of length l, so c ≤ l; and c < 2³¹, so c × 2³⁰
// fits in 64 bits.
func unitPart(c, l uint64, neg bool) Unit {
	u := Unit(c << 30 / l)
	if neg {
		return -u
	}
	return u
}

// Dir3 is a direction: a unit vector whose parts are Units.
type Dir3 struct {
	X, Y, Z Unit
}

// Scale returns the vector of the given length along d, each part rounded
// toward zero.
func (d Dir3) Scale(length Fixed) Vec3 {
	return Vec3{MulUnit(length, d.X), MulUnit(length, d.Y), MulUnit(length, d.Z)}
}

// Dot returns how far v reaches along d: v's projection on d.
func (d Dir3) Dot(v Vec3) Fixed {
	return MulUnit(v.X, d.X) + MulUnit(v.Y, d.Y) + MulUnit(v.Z, d.Z)
}

// Neg returns the opposite direction.
func (d Dir3) Neg() Dir3 { return Dir3{-d.X, -d.Y, -d.Z} }

// abs returns |v|.
func abs(v Fixed) Fixed {
	if v < 0 {
		return -v
	}
	return v
}

// clamp returns v, moved into [lo, hi].
func clamp(v, lo, hi Fixed) Fixed { return max(lo, min(v, hi)) }

// unitSign returns UnitOne for v ≥ 0 and −UnitOne below.
func unitSign(v Fixed) Unit {
	if v < 0 {
		return -UnitOne
	}
	return UnitOne
}
