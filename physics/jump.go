package physics

// The jump (M2, plan step 12; PHYSICS.md 2.12). Sergio's committed jump of
// 2026-12-10: the body leaves the ground with a speed upwards, and from then
// on only physics moves it. This file only answers how fast it must leave to
// reach a height; the game decides when it may jump, and what happens in the
// air.

// JumpSpeed returns the speed upwards, in metres per tick, that takes a body
// up exactly height (at least, by less than one raw unit of speed) under
// gravity, both per tick as Config has them. 0 for a height of 0 or less, or
// no gravity.
//
// Not the textbook √(2gh): Step moves a body tick by tick, first taking
// gravity off its speed and then moving it by that speed (applyForces, then
// move). From speed v that climbs v−g, v−2g, … until the speed runs out, so
// after n ticks it is n·v − g·n(n+1)/2 higher, and the top is at n = ⌊v/g⌋.
// √(2gh) would fall short by about v/2: 10 cm on a 1.2 m jump that takes
// 0.4 s at 30 ticks per second. So the speed is searched for: the smallest
// that reaches height on the engine's own steps. The top only grows with the
// speed, so halving the range each time finds it in about 20 tries.
func JumpSpeed(height, gravity Fixed) Fixed {
	if height <= 0 || gravity <= 0 {
		return 0
	}
	// √(2gh) + g is always enough: the top it reaches is v²/2g − v/2 or more
	// with v = √(2gh) + g, which is at least h.
	lo, hi := Fixed(0), Fixed(Isqrt(uint64(2*gravity)*uint64(height)))+gravity
	for lo < hi {
		mid := lo + (hi-lo)/2
		if JumpTop(mid, gravity) >= height {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	return lo
}

// JumpTop returns how high a body leaving at speed v upwards climbs, on the
// engine's own steps (see JumpSpeed), under gravity g per tick².
func JumpTop(v, g Fixed) Fixed {
	if v <= 0 || g <= 0 {
		return 0
	}
	n := int64(v / g) // the ticks it keeps climbing
	return Fixed(n*int64(v) - int64(g)*n*(n+1)/2)
}
