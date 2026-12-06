package physics

// The character controller (M4; PHYSICS.md 2.3 and 2.12): how a body walks.
// The body stays a dynamic body, pushed and knocked back like any other; the
// controller only changes its velocity across the floor (X and Y), once per
// tick, the way legs would.

// Walker is how a body walks.
type Walker struct {
	Speed      Fixed // the top speed its legs give it, metres per tick: the input cap
	Accel      Fixed // speed its legs add per tick, on the ground
	Decel      Fixed // speed the ground takes away per tick from what it isn't asking for
	AirControl Fixed // share of Accel its legs keep in the air (One: all of it)
}

// Walk returns velocity v after one tick of a body asking to walk in
// direction wish (a unit vector on the floor; the zero Dir3: asking for
// nothing), standing on the ground or not. Only X and Y change: Z belongs to
// gravity and the ground.
//
// The legs only ever add speed, along wish and up to Speed, so speed that
// came from elsewhere, a push or a knockback, is never taken away by asking
// to walk (the "knockback trap" of PHYSICS.md 2.3). The ground takes speed
// away, Decel per tick: all of it when the body asks for nothing, and when it
// asks, the part it isn't asking for (sideways, or beyond Speed). In the air
// nothing is taken away, and the legs push with only AirControl of Accel.
func Walk(v Vec3, wish Dir3, w Walker, grounded bool) Vec3 {
	h := Vec3{X: v.X, Y: v.Y}
	if wish == (Dir3{}) {
		if grounded {
			h = shrink(h, w.Decel)
		}
		return Vec3{X: h.X, Y: h.Y, Z: v.Z}
	}

	accel := w.Accel
	if !grounded {
		accel = Mul(accel, w.AirControl)
	}
	if along := wish.Dot(h); along < w.Speed {
		h = h.Add(wish.Scale(min(accel, w.Speed-along)))
	}
	if grounded {
		along := wish.Dot(h)
		across := shrink(h.Sub(wish.Scale(along)), w.Decel)
		if along > w.Speed {
			along = max(along-w.Decel, w.Speed)
		}
		h = wish.Scale(along).Add(across)
	}
	return Vec3{X: h.X, Y: h.Y, Z: v.Z}
}

// shrink returns v shortened by amount, or the zero vector if it is shorter.
func shrink(v Vec3, amount Fixed) Vec3 {
	l := v.Length()
	if l <= amount {
		return Vec3{}
	}
	d, _ := v.Normalize()
	return d.Scale(l - amount)
}
