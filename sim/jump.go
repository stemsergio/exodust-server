package sim

import "exodust/server/physics"

// The committed jump (physics M2, plan step 12; Sergio, 2026-12-10;
// PHYSICS.md 2.12):
//
//   - Space jumps, only from the ground. The body keeps the speed it had and
//     gains speed upwards, enough to climb its prefab's Jump.Height.
//   - From then until it lands, its player has no control: its legs don't
//     push and it doesn't turn. Only physics moves it: gravity, walls, hits,
//     whatever it lands on. A jump is a bet: jump over an attack on the
//     ground, and you can't dodge what comes at you in the air.
//   - Jumps are slightly unpredictable: a die bends each one's height and
//     tilts it a little, as far as the prefab says (a jump skill will narrow
//     that later, through the effects core). The die is deterministic: it is
//     worked out from the tick and the entity, so a replay jumps the same.
//   - In the air the aim turns at most Jump.AirAim from where the body faces,
//     either way (an owl 180°, a pig much less), and on landing the body
//     turns to face halfway between the aim and itself.
//   - Bodies never tip over: physics has no rotation for them (PHYSICS.md
//     2.14), only the heading, a turn about the vertical.
//
// A body that walks off a ledge without jumping is not committed: its legs
// keep the prefab's air control, as before.

// jump makes the entity whose mover and body these are leave the ground, at
// tick now. id names it, for the die.
func jump(mover *Mover, body *Body, id EntityID, now int64) {
	j := &mover.Jump
	d := die(now, id)

	// The height, up to Spread more or less: a share from -Spread to +Spread,
	// from the die's lowest 16 bits.
	share := physics.Mul(j.Spread, physics.Fixed(int64(d&0xffff)*2-0xffff)*physics.One/0xffff)
	height := j.Height + physics.Mul(j.Height, share)
	speed := physics.JumpSpeed(height, physicsConfig.Gravity)

	// The tilt: up to Tilt from straight up (the next 16 bits), towards any
	// heading (the top 32).
	tilt := physics.Angle(uint64(j.Tilt) * (d >> 16 & 0xffff) / 0xffff)
	towards := physics.HeadingDir(physics.Angle(d >> 32))
	aside := physics.MulUnit(speed, physics.Sin(tilt))

	if body.Vel.Z < 0 {
		body.Vel.Z = 0 // landing and jumping in one go: the fall is over
	}
	body.Vel.Z += physics.MulUnit(speed, physics.Cos(tilt))
	body.Vel.X += physics.MulUnit(aside, towards.X)
	body.Vel.Y += physics.MulUnit(aside, towards.Y)
	mover.Jumping = true
}

// die returns 64 random-looking bits for entity id at tick now: the same
// every time for the same two (SplitMix64's mixer, a standard one).
func die(now int64, id EntityID) uint64 {
	z := uint64(now)<<32 ^ uint64(id) + 0x9e3779b97f4a7c15
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return z ^ z>>31
}

// aimWithin returns aim turned back, if it must be, to at most limit away
// from heading, either way. A limit of a half turn or more is no limit.
func aimWithin(aim, heading, limit physics.Angle) physics.Angle {
	if limit >= physics.HalfTurn {
		return aim
	}
	off := int64(int32(aim - heading)) // the signed turn from the body to the aim
	switch l := int64(limit); {
	case off > l:
		return heading + limit
	case off < -l:
		return heading - limit
	}
	return aim
}

// halfway returns the heading halfway between heading and aim, the shorter
// way round: where a body faces when it lands.
func halfway(heading, aim physics.Angle) physics.Angle {
	return heading + physics.Angle(int32(aim-heading)/2)
}
