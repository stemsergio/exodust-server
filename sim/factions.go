package sim

import "exodust/server/physics"

// Factions (prepared on 2026-12-28; Sergio: factions come later, as in WoW, chosen once the main
// story ends, all players starting in the same town; ../GAMEPLAY.md). What is built now:
//
//   - Control.Faction, from the player's run (0: none, as every run today).
//   - A player's dropped gold is closed to him and his faction (loot.go).
//   - The smaller faction online gets a bonus on the gold and WarTokens it takes as loot, in
//     proportion to how far its share of the players online falls below an even share, up to 2x
//     at an 80-20 split (Sergio). FactionBonus works it out; the server's realm counts who is
//     online by faction and sends each instance a Balance input when the bonuses change. Until
//     a run has a faction, every bonus is none.

// MaxFactions is how many factions there may be; faction 0 is none.
const MaxFactions = 8

// bonusMostMilli is the most bonus, 2x, in thousandths: reached when a faction falls 60 % short of
// an even share (Sergio's 80-20: 20 % where an even share is 50 %).
const bonusMostMilli = 2000

// FactionBonus returns faction f's bonus on loot (One: none), given how many players of each
// faction are online (online[0], no faction, counts for no one): 1 + its shortfall below an even
// share of the factions online, over 0.6, at most 2x. With two factions at 80 and 20 players, the
// 20 get 2x; at 65 and 35, the 35 get 1.5x; a faction at or above an even share gets none. Worked
// out in whole thousandths, so 1.5x is exact.
func FactionBonus(online [MaxFactions]int, f uint8) physics.Fixed {
	if f == 0 || int(f) >= MaxFactions {
		return physics.One
	}
	var total, factions int64
	for k := 1; k < MaxFactions; k++ {
		if online[k] > 0 {
			total += int64(online[k])
			factions++
		}
	}
	// short / total is how far f falls below an even share, as a part of that share.
	short := total - factions*int64(online[f])
	if factions < 2 || short <= 0 {
		return physics.One
	}
	return physics.FromMM(min(1000+short*5000/(3*total), bonusMostMilli)) // 1 + (short/total)/0.6
}

// bonusOf is faction f's loot bonus in this world (One without one).
func (s *State) bonusOf(f uint8) physics.Fixed {
	if int(f) >= MaxFactions || s.bonus[f] <= 0 {
		return physics.One
	}
	return s.bonus[f]
}

// scaleInt multiplies a whole number by f, rounding toward zero: gold and WarTokens by a bonus.
func scaleInt(n int64, f physics.Fixed) int64 { return n * int64(f) / int64(physics.One) }
