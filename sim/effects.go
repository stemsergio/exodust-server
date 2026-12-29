package sim

import (
	"fmt"
	"slices"
	"strings"

	"exodust/server/physics"
)

// The effects core (plan step 22, part 6, which is plan step 13; in the shape of Unreal's Gameplay
// Ability System, decided on 2026-12-10; ../GAMEPLAY.md): what happens to whoever an effect is
// applied to, from the game maker's list of effects (exodustWeb's Effects table). Perks, passive
// skills, buffs and gear bonuses are all effects (Sergio's choice "H").
//
//   - An instant effect changes bars' current values once: damage, healing.
//   - A timed or infinite effect with a period changes bars' current values every period: damage
//     over time. Without a period, it changes stats' values while it lasts: a buff, a debuff.
//   - A status is a word clients and rules know it by; "stunned" stops a body.
//   - Applied again while it lasts: refresh (its time starts again), stack (up to MaxStacks, its
//     modifiers counting once per stack) or none.
// Damage an effect deals to HP is written in the damage ledger of whoever takes it (life.go), by
// whoever applied it: loot (loot.go) reads it now, aggro and the ghost rule later.

// MaxActiveEffects is how many effects one entity can have at once (Claude's default).
const MaxActiveEffects = 16

// Durations, operations and stackings.
type (
	EffectDuration uint8
	ModifierOp     uint8
	Stacking       uint8
)

const (
	EffectInstant EffectDuration = iota + 1
	EffectTimed
	EffectInfinite

	OpAdd ModifierOp = iota + 1
	OpMultiply
	OpOverride

	StackRefresh Stacking = iota + 1
	StackAdd
	StackNone
)

// EffectSpec is an effect as designed (exodustWeb's EffectDocument), in whole thousandths.
type EffectSpec struct {
	Name                      string
	Duration                  string // "instant", "timed" or "infinite"
	SecondsMilli, PeriodMilli int64
	Modifiers                 []ModifierSpec
	Status                    string // "": none
	Stacking                  string
	MaxStacks                 int64
}

// ModifierSpec is one modifier as designed.
type ModifierSpec struct {
	Stat       string
	Op         string
	ValueMilli int64
}

// EffectDef is an effect as the game plays it.
type EffectDef struct {
	Name      string
	Duration  EffectDuration
	Ticks     int64 // how long a timed one lasts
	Period    int64 // ticks between its repeats; 0: none
	Modifiers []Modifier
	Status    uint8 // its status, an index into Content.Statuses, plus 1; 0: none
	Stacking  Stacking
	MaxStacks uint8
}

// Modifier changes one stat.
type Modifier struct {
	Stat  uint8
	Op    ModifierOp
	Value physics.Fixed
}

// Effects is what effects an entity has now.
type Effects struct {
	Active [MaxActiveEffects]ActiveEffect
	Count  uint8
}

// ActiveEffect is one effect an entity has.
type ActiveEffect struct {
	Effect     uint16   // its place in Content.Effects, plus 1
	Source     EntityID // who applied it; 0: the world (a script's area)
	Ends       int64    // the tick it ends; 0: never (infinite)
	NextPeriod int64    // the tick it next repeats; 0: it doesn't
	Stacks     uint8
}

// statusStunned is the status the code knows: a stunned body neither walks, jumps nor interacts.
const statusStunned = "stunned"

// addEffects checks the game's effects and keeps them, sorted by name.
func (c *Content) addEffects(specs []EffectSpec) error {
	specs = slices.Clone(specs)
	slices.SortFunc(specs, func(a, b EffectSpec) int { return strings.Compare(a.Name, b.Name) })
	if len(specs) > 1<<16-1 {
		return fmt.Errorf("%d effects; at most %d", len(specs), 1<<16-1)
	}
	for i, es := range specs {
		what := fmt.Sprintf("effect %q", es.Name)
		if !isName(es.Name) || (i > 0 && specs[i-1].Name == es.Name) {
			return fmt.Errorf("effect %d: %q is not a name, or is taken", i+1, es.Name)
		}
		def := EffectDef{Name: es.Name, MaxStacks: uint8(min(max(es.MaxStacks, 1), 99))}
		switch es.Duration {
		case "instant":
			def.Duration = EffectInstant
		case "timed":
			def.Duration = EffectTimed
			def.Ticks = max(ticksOf(es.SecondsMilli), 1)
		case "infinite":
			def.Duration = EffectInfinite
		default:
			return fmt.Errorf("%s: there is no duration %q", what, es.Duration)
		}
		if def.Duration != EffectInstant && es.PeriodMilli > 0 {
			def.Period = max(ticksOf(es.PeriodMilli), 1)
		}
		switch es.Stacking {
		case "", "refresh":
			def.Stacking = StackRefresh
		case "stack":
			def.Stacking = StackAdd
		case "none":
			def.Stacking = StackNone
		default:
			return fmt.Errorf("%s: there is no stacking %q", what, es.Stacking)
		}
		for _, ms := range es.Modifiers {
			stat, ok := c.StatNamed(ms.Stat)
			if !ok {
				return fmt.Errorf("%s: there is no stat %q", what, ms.Stat)
			}
			m := Modifier{Stat: uint8(stat), Value: physics.FromMM(ms.ValueMilli)}
			switch ms.Op {
			case "add":
				m.Op = OpAdd
			case "multiply":
				m.Op = OpMultiply
			case "override":
				m.Op = OpOverride
			default:
				return fmt.Errorf("%s: there is no operation %q", what, ms.Op)
			}
			def.Modifiers = append(def.Modifiers, m)
		}
		if es.Status != "" {
			k := slices.Index(c.Statuses, es.Status)
			if k < 0 {
				c.Statuses = append(c.Statuses, es.Status)
				k = len(c.Statuses) - 1
			}
			def.Status = uint8(k + 1)
		}
		c.Effects = append(c.Effects, def)
	}
	c.stunned = uint8(slices.Index(c.Statuses, statusStunned) + 1)
	return nil
}

// EffectNamed returns the place of effect name in Content.Effects, and false if there is none.
func (c *Content) EffectNamed(name string) (int, bool) {
	return slices.BinarySearchFunc(c.Effects, name, func(e EffectDef, n string) int { return strings.Compare(e.Name, n) })
}

// applyEffect applies effect e (its place in Content.Effects) to entity id, from source (0: the
// world). An entity without Stats can't take effects.
func (s *State) applyEffect(c *Content, id EntityID, e int, source EntityID) {
	st := component(s, &s.statses, statsKind, id)
	if st == nil || s.isDead(id) {
		return
	}
	def := &c.Effects[e]
	if def.Duration == EffectInstant {
		s.changeBars(c, id, st, def, 1, source)
		return
	}
	fx := component(s, &s.effectses, effectsKind, id)
	if fx == nil {
		return
	}
	for k := range fx.Count {
		a := &fx.Active[k]
		if int(a.Effect) != e+1 {
			continue
		}
		switch def.Stacking {
		case StackNone:
			return
		case StackAdd:
			a.Stacks = min(a.Stacks+1, def.MaxStacks)
		}
		a.Ends = s.endOf(def)
		a.Source = source
		c.recomputeStats(st, fx)
		return
	}
	if int(fx.Count) == MaxActiveEffects {
		return // full: the new one doesn't take
	}
	a := ActiveEffect{Effect: uint16(e + 1), Source: source, Ends: s.endOf(def), Stacks: 1}
	if def.Period != 0 {
		a.NextPeriod = s.Counter + def.Period
	}
	fx.Active[fx.Count] = a
	fx.Count++
	c.recomputeStats(st, fx)
}

// endOf is the tick an effect applied now ends: never (0) for an infinite one.
func (s *State) endOf(def *EffectDef) int64 {
	if def.Duration == EffectTimed {
		return s.Counter + def.Ticks
	}
	return 0
}

// changeBars applies an effect's modifiers to entity id's bars' current values, stacks times:
// an add moves the bar, a multiply scales it, an override sets it; each stays within 0 and its
// maximum. HP lost is written in its damage ledger, by source.
func (s *State) changeBars(c *Content, id EntityID, st *Stats, def *EffectDef, stacks uint8, source EntityID) {
	for _, m := range def.Modifiers {
		if c.Stats[m.Stat].Kind != StatBar {
			continue // an instant change to an attribute: growth's job, not an effect's
		}
		before := st.Bar[m.Stat]
		v := before
		for range stacks {
			switch m.Op {
			case OpAdd:
				v += m.Value
			case OpMultiply:
				v = physics.Mul(v, m.Value)
			case OpOverride:
				v = m.Value
			}
		}
		st.Bar[m.Stat] = min(max(v, 0), st.Value[m.Stat])
		if int8(m.Stat) == c.engine.hp && st.Bar[m.Stat] < before {
			s.recordDamage(id, source, before-st.Bar[m.Stat])
		}
	}
}

// tickEffects is phase 5's first rule: every entity's lasting effects repeat when their period
// comes and end when their time is up.
func tickEffects(c *Content, s *State) {
	for r := range s.effectses.rows {
		fx := &s.effectses.rows[r]
		if fx.Count == 0 {
			continue
		}
		i := s.effectses.owners[r]
		id := makeID(i, s.slots[i].gen)
		st := component(s, &s.statses, statsKind, id)
		changed := false
		for k := 0; k < int(fx.Count); {
			a := &fx.Active[k]
			def := &c.Effects[a.Effect-1]
			if a.NextPeriod != 0 && s.Counter >= a.NextPeriod && st != nil {
				s.changeBars(c, id, st, def, a.Stacks, a.Source)
				a.NextPeriod = s.Counter + def.Period
			}
			if a.Ends != 0 && s.Counter >= a.Ends {
				fx.Active[k] = fx.Active[fx.Count-1] // the order of effects doesn't matter
				fx.Count--
				changed = true
				continue
			}
			k++
		}
		if changed && st != nil {
			c.recomputeStats(st, fx)
		}
	}
}

// hasStatus reports whether entity id has status (an index into Content.Statuses, plus 1).
func (s *State) hasStatus(c *Content, id EntityID, status uint8) bool {
	if status == 0 {
		return false
	}
	fx := component(s, &s.effectses, effectsKind, id)
	if fx == nil {
		return false
	}
	for k := range fx.Count {
		if c.Effects[fx.Active[k].Effect-1].Status == status {
			return true
		}
	}
	return false
}

// clearEffects ends every effect entity id has (death, a respawn).
func (s *State) clearEffects(c *Content, id EntityID) {
	if fx := component(s, &s.effectses, effectsKind, id); fx != nil {
		*fx = Effects{}
		if st := component(s, &s.statses, statsKind, id); st != nil {
			c.recomputeStats(st, fx)
		}
	}
}
