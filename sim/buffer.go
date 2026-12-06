package sim

import "math/bits"

// The input buffer.
//
// A press does not have to land on the exact tick an action is allowed. If you
// press "attack" while your previous attack is still finishing, the press waits
// here for up to BufferTicks; the moment the action becomes possible, the
// system that runs it calls takePress and the attack comes out. Without the
// buffer, an early press is simply ignored, and the faster player loses.
//
// Each press is used at most once: holding the key down does not repeat the
// action, you have to press again.
//
// Nothing calls takePress yet: the first attack will be the first user.

// BufferTicks is how long a press waits to be used: 6 ticks = 200 ms at 30 Hz.
// Longer feels forgiving but "sticky" (actions you'd given up on still come
// out); shorter feels strict. Tune it when the first attack exists.
const BufferTicks = 6

// takePress reports whether key k (a single key, like KeyUp) was pressed in the
// last BufferTicks ticks, this one included, and not used yet. If so, it marks
// the press as used, so it can't trigger a second action.
func takePress(c *Control, k Keys, now int64) bool {
	bit := bits.TrailingZeros8(uint8(k)) // KeyUp (0b0001) -> 0, KeyRight (0b1000) -> 3
	pressedAt := c.LastPress[bit]
	if pressedAt == 0 || now-pressedAt >= BufferTicks {
		return false // never pressed, already used, or waited too long
	}
	c.LastPress[bit] = 0
	return true
}
