package sim

import "exodust/server/physics"

// Health, death and the damage ledger (plan step 22, part 6; ../GAMEPLAY.md, "J"; known bug 19).
//
//   - HP at 0 is death. A dead body has no control and lies where physics leaves it; snapshots say it
//     is dead (a state, never an animation).
//   - A player's Character comes back after respawnTicks at a spawn point, its bars full and its
//     effects gone, its items kept. Its carried gold goes in thirds (Sergio, 2026-12-28): one to
//     its run's bank, one lost, one where it fell, as loot (loot.go) that neither it nor its
//     faction may take: a good reason for PvP. Its WarTokens are never lost.
//   - An NPC's body stays, with its loot (rolled from its prefab's loot table), for the loot's time,
//     then goes.
//   - Every entity that can be hurt keeps who hurt it, how much, and who hurt it first: its damage
//     ledger. Loot reads it now; aggro (the threat table) and the ghost rule will later.
//   - Impact damage (physics M7, ../physics/PHYSICS.md 2.11): a change of speed beyond a safe one,
//     8 m/s (a fall of 3.3 m), hurts by its square: falls and slams.

// MaxLedger is how many different hurters a ledger keeps (Claude's default).
const MaxLedger = 16

// respawnTicks: a player's Character comes back 5 s after it dies (Claude's recommendation, chosen
// by Sergio on 2026-12-28).
const respawnTicks = 5 * TickRate

// impactSafe is the change of speed that doesn't hurt: 8 m/s, in metres per tick; impactScale is
// the HP one (m/s)² beyond it takes (Claude's default, to tune).
var (
	impactSafe  = PerTick(physics.FromInt(8))
	impactScale = physics.One
)

// Life is whether an entity is alive, and who hurt it.
type Life struct {
	Dead     bool
	DiedAt   int64
	FirstHit EntityID // the first player-driven entity to hurt it (loot's "first hit"); 0: none yet
	Ledger   [MaxLedger]Hurt
	Count    uint8
}

// Hurt is one entry of a damage ledger: who, whose player, and how much HP it took.
type Hurt struct {
	Who    EntityID
	Player PlayerID
	Damage physics.Fixed
}

// isDead reports whether entity id is dead.
func (s *State) isDead(id EntityID) bool {
	l := component(s, &s.lives, lifeKind, id)
	return l != nil && l.Dead
}

// recordDamage writes in entity id's ledger that source took amount of its HP. The world's damage
// (source 0, a script's area, a fall) is no one's.
func (s *State) recordDamage(id, source EntityID, amount physics.Fixed) {
	l := component(s, &s.lives, lifeKind, id)
	if l == nil || source == 0 || amount <= 0 {
		return
	}
	var player PlayerID
	if ctl := component(s, &s.controls, controlKind, source); ctl != nil {
		player = ctl.Player
	}
	if l.FirstHit == 0 && player != 0 {
		l.FirstHit = source
	}
	for k := range l.Count {
		if l.Ledger[k].Who == source {
			l.Ledger[k].Damage += amount
			return
		}
	}
	if int(l.Count) < MaxLedger {
		l.Ledger[l.Count] = Hurt{Who: source, Player: player, Damage: amount}
		l.Count++
	}
}

// hurt takes amount of entity id's HP, from source.
func (s *State) hurt(c *Content, id, source EntityID, amount physics.Fixed) {
	st := component(s, &s.statses, statsKind, id)
	if st == nil || c.engine.hp < 0 || amount <= 0 || s.isDead(id) {
		return
	}
	hp := c.engine.hp
	before := st.Bar[hp]
	st.Bar[hp] = max(before-amount, 0)
	s.recordDamage(id, source, before-st.Bar[hp])
}

// impacts is phase 4's damage from the physics step: every body that changed speed by more than
// impactSafe in a contact (with the world, or with another body) takes HP by the square of the
// excess. The other body is its source when it is driven; the world is no one.
func impacts(c *Content, s *State) {
	if c.engine.hp < 0 {
		return
	}
	bodies, owners := s.scratch.bodies, s.scratch.owners
	for _, ct := range s.scratch.contacts {
		if ct.Impulse <= 0 {
			continue
		}
		hit := func(k, other int) {
			b := &bodies[k]
			if b.Kind != physics.Dynamic || b.InvMass == 0 {
				return
			}
			dv := physics.Mul(ct.Impulse, b.InvMass) // metres per tick
			if dv <= impactSafe {
				return
			}
			excess := (dv - impactSafe) * TickRate // m/s
			i := owners[k]
			id := makeID(i, s.slots[i].gen)
			var source EntityID
			if other >= 0 {
				j := owners[other]
				if s.slots[j].rows[controlKind] >= 0 {
					source = makeID(j, s.slots[j].gen)
				}
			}
			s.hurt(c, id, source, physics.Mul(physics.Mul(excess, excess), impactScale))
		}
		hit(ct.A, ct.B)
		if ct.B != physics.NoBody {
			hit(ct.B, ct.A)
		}
	}
}

// deaths is phase 5's rule after the effects: whatever has no HP left dies. A player's Character's
// carried gold goes in thirds: one lies there as loot, one is lost, one goes to its run's bank;
// an NPC's body keeps its loot.
func deaths(c *Content, s *State) {
	if c.engine.hp < 0 {
		return
	}
	var died []EntityID // collected first: dying spawns loot bags, which moves rows around
	for r := range s.lives.rows {
		l := &s.lives.rows[r]
		i := s.lives.owners[r]
		st := s.slots[i].rows[statsKind]
		if l.Dead || st < 0 || s.statses.rows[st].Bar[c.engine.hp] > 0 {
			continue
		}
		died = append(died, makeID(i, s.slots[i].gen))
	}
	for _, id := range died {
		s.die(c, id)
	}
}

// die is entity id's death.
func (s *State) die(c *Content, id EntityID) {
	l := component(s, &s.lives, lifeKind, id)
	tr := component(s, &s.transforms, transformKind, id)
	if l == nil || tr == nil {
		return
	}
	l.Dead, l.DiedAt = true, s.Counter
	s.clearEffects(c, id)
	ev := Event{Kind: EventDied, Entity: id, Other: l.FirstHit, Area: NoArea, Pos: tr.Pos, Heading: tr.Heading}
	ctl := component(s, &s.controls, controlKind, id)
	if ctl != nil {
		ev.Player = ctl.Player
	}
	s.Events = append(s.Events, ev)
	shares := l.shares()

	if ctl != nil && ctl.Player != 0 {
		// A player's Character (Sergio, 2026-12-28): a third of its carried gold lies on the
		// ground as loot, which neither it nor its faction may take; a third is lost; a third goes
		// to its run's bank (with whatever doesn't divide by three). Its WarTokens are never lost.
		if bag := component(s, &s.bags, bagKind, id); bag != nil && bag.Gold > 0 {
			carried := bag.Gold
			dropped, lost := carried/3, carried/3
			banked := carried - dropped - lost
			bag.Gold, bag.Bank = 0, bag.Bank+banked
			s.Events = append(s.Events, Event{Kind: EventGold, Player: ctl.Player, Entity: id, Area: NoArea, Gold: -carried, Bank: banked})
			if dropped > 0 {
				s.dropBag(c, tr.Pos, dropped, shares, ctl.Player, ctl.Faction)
			}
		}
		return
	}
	// An NPC: its body keeps its loot, rolled now, and can be looted with E.
	pf := c.Prefab(s.slots[id.slot()].prefab)
	if pf.Loot != nil {
		pool := s.rollLoot(c, pf.Loot, id)
		pool.Shares, pool.SharesCount = shares.list, shares.count
		pool.OpenedAt = s.Counter
		s.setLoot(id, pool)
		s.makeInteractable(id)
	}
}

// respawns is phase 6's: a dead player's Character comes back after respawnTicks at a spawn point,
// its bars full; a dead NPC's body goes once its loot's time is over.
func respawns(c *Content, s *State) {
	var gone []EntityID
	for r := range s.lives.rows {
		l := &s.lives.rows[r]
		if !l.Dead {
			continue
		}
		i := s.lives.owners[r]
		sl := &s.slots[i]
		id := makeID(i, sl.gen)
		player := sl.rows[controlKind] >= 0 && s.controls.rows[sl.rows[controlKind]].Player != 0
		switch {
		case player && s.Counter-l.DiedAt >= respawnTicks:
			to := c.Spawns[int(i)%len(c.Spawns)]
			tr := &s.transforms.rows[sl.rows[transformKind]]
			tr.Pos, tr.Heading = to.Pos, to.Heading
			if b := sl.rows[bodyKind]; b >= 0 {
				s.bodies.rows[b].Vel = physics.Vec3{}
			}
			if m := sl.rows[moverKind]; m >= 0 {
				s.movers.rows[m].Grounded, s.movers.rows[m].Airborne = true, false
			}
			*l = Life{}
			if st := sl.rows[statsKind]; st >= 0 {
				stats := &s.statses.rows[st]
				for k, def := range c.Stats {
					if def.Kind == StatBar {
						stats.Bar[k] = stats.Value[k]
					}
				}
			}
		case !player && s.Counter-l.DiedAt >= lootTicks:
			gone = append(gone, id)
		}
	}
	for _, id := range gone {
		s.despawn(id)
	}
}

// lootShares is who may loot what a death leaves, in thousandths (loot.go).
type lootShares struct {
	list  [MaxLedger]Share
	count uint8
}

// shares works out each player's share of what this ledger's entity leaves (Sergio's design, "I"):
// the first to hit it gets 500, and the other 500 go by the share of the damage each player dealt,
// the first included. Whole thousandths, rounding down; NPCs' damage counts for no one's share.
func (l *Life) shares() lootShares {
	var out lootShares
	var total physics.Fixed
	for k := range l.Count {
		if l.Ledger[k].Player != 0 {
			total += l.Ledger[k].Damage
		}
	}
	for k := range l.Count {
		h := &l.Ledger[k]
		if h.Player == 0 {
			continue
		}
		share := int64(0)
		if total > 0 {
			share = int64(h.Damage) * 500 / int64(total)
		}
		if h.Who == l.FirstHit {
			share += 500
		}
		out.list[out.count] = Share{Player: h.Player, Thousandths: int32(share)}
		out.count++
	}
	return out
}
