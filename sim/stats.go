package sim

import (
	"fmt"
	"slices"
	"strings"

	"exodust/server/physics"
)

// Stats (plan step 22, part 5; Sergio's choice "H" of 2026-12-28, ../GAMEPLAY.md): the numbers every
// entity that fights has, from the game maker's list of stats (exodustWeb's Stats table, sent with
// the map). A value has three layers: its species' base (the prefab's Stats, or the stat's own
// base), its growth (points a character earns by playing: plan step 22's later work, from the run's
// sheet), and the effects on it (effects.go). A bar (HP, stamina) is a current value under that
// value, its maximum.
//
// The code gives a meaning to a few by name: the bars hp (at 0, death: life.go), stamina, fuel and
// venom; weight, the body's mass (its inverse is what physics pushes by); level. The others mean
// what effects make of them.

// MaxStats is how many stats a game has, at most: each entity keeps one number per stat in each
// of its Stats arrays.
const MaxStats = 32

// StatKind says what a stat is.
type StatKind uint8

const (
	StatAttribute StatKind = iota + 1 // a number
	StatBar                           // a current value under the number, its maximum
)

// StatSpec is a stat as designed (exodustWeb's StatDocument), in whole thousandths.
type StatSpec struct {
	Name                            string
	Kind                            string // "attribute" or "bar"
	BaseMilli, MinMilli, MaxMilli   int64
	GrowthCap, GrowthPointsPerValue int64
}

// StatDef is a stat as the game plays it.
type StatDef struct {
	Name           string
	Kind           StatKind
	Base, Min, Max physics.Fixed
	GrowthCap      int64
	PointsPerValue int64
}

// The stats the code knows, by name; -1 when the game has none of that name.
type engineStats struct {
	hp, stamina, fuel, venom, weight, level int8
}

// Stats is an entity's stats: what its species and growth give (Base), what effects make of them
// (Value: an attribute's value, a bar's maximum), and each bar's current value (Bar), by the
// stat's place in Content.Stats.
type Stats struct {
	Base  [MaxStats]physics.Fixed
	Value [MaxStats]physics.Fixed
	Bar   [MaxStats]physics.Fixed
}

// addStats checks the game's stats and keeps them, sorted by name.
func (c *Content) addStats(specs []StatSpec) error {
	if len(specs) > MaxStats {
		return fmt.Errorf("%d stats; at most %d", len(specs), MaxStats)
	}
	specs = slices.Clone(specs)
	slices.SortFunc(specs, func(a, b StatSpec) int { return strings.Compare(a.Name, b.Name) })
	c.engine = engineStats{-1, -1, -1, -1, -1, -1}
	for i, ss := range specs {
		if !isName(ss.Name) || (i > 0 && specs[i-1].Name == ss.Name) {
			return fmt.Errorf("stat %d: %q is not a name, or is taken", i+1, ss.Name)
		}
		def := StatDef{Name: ss.Name, Base: physics.FromMM(ss.BaseMilli), Min: physics.FromMM(ss.MinMilli), Max: physics.FromMM(ss.MaxMilli),
			GrowthCap: ss.GrowthCap, PointsPerValue: max(ss.GrowthPointsPerValue, 1)}
		switch ss.Kind {
		case "attribute":
			def.Kind = StatAttribute
		case "bar":
			def.Kind = StatBar
		default:
			return fmt.Errorf("stat %q: there is no kind %q", ss.Name, ss.Kind)
		}
		if def.Min > def.Max || def.Base < def.Min || def.Base > def.Max {
			return fmt.Errorf("stat %q: its base must be within its range", ss.Name)
		}
		c.Stats = append(c.Stats, def)
		idx := int8(i)
		switch ss.Name {
		case "hp":
			c.engine.hp = idx
		case "stamina":
			c.engine.stamina = idx
		case "fuel":
			c.engine.fuel = idx
		case "venom":
			c.engine.venom = idx
		case "weight":
			c.engine.weight = idx
		case "level":
			c.engine.level = idx
		}
	}
	return nil
}

// StatNamed returns the place of stat name in Content.Stats, and false if the game has none.
func (c *Content) StatNamed(name string) (int, bool) {
	return slices.BinarySearchFunc(c.Stats, name, func(s StatDef, n string) int { return strings.Compare(s.Name, n) })
}

// prefabStats builds the Stats a prefab's entities start with: every stat at its own base, those
// the prefab sets (in thousandths, by name) at the prefab's, weight at the body's mass, and every
// bar full. A prefab gets Stats if it sets any, or has a Control (whatever is driven may fight;
// Claude's default, 2026-12-28).
func (c *Content) prefabStats(name string, set map[string]int64, control bool, body *Body) (*Stats, error) {
	if len(set) == 0 && !control {
		return nil, nil
	}
	st := &Stats{}
	for i, def := range c.Stats {
		st.Base[i] = def.Base
	}
	for _, statName := range slices.Sorted(mapKeys(set)) {
		i, ok := c.StatNamed(statName)
		if !ok {
			return nil, fmt.Errorf("prefab %q: there is no stat %q", name, statName)
		}
		v := physics.FromMM(set[statName])
		if v < c.Stats[i].Min || v > c.Stats[i].Max {
			return nil, fmt.Errorf("prefab %q: stat %q is outside its range", name, statName)
		}
		st.Base[i] = v
	}
	if w := c.engine.weight; w >= 0 && body != nil && body.InvMass > 0 {
		st.Base[w] = physics.Div(physics.One, body.InvMass) // the body's mass is its weight
	}
	c.recomputeStats(st, nil)
	for i, def := range c.Stats {
		if def.Kind == StatBar {
			st.Bar[i] = st.Value[i]
		}
	}
	return st, nil
}

// mapKeys returns m's keys (to sort: Go visits a map in random order).
func mapKeys[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// recomputeStats works out every stat's value from its base and the effects on it that change
// stats while they last (effects.go): adds first, then multiplications, then overrides (Unreal's
// order), each clamped to the stat's range; bars stay under their new maximum.
func (c *Content) recomputeStats(st *Stats, fx *Effects) {
	var add, mul [MaxStats]physics.Fixed
	var over [MaxStats]physics.Fixed
	var hasOver [MaxStats]bool
	for i := range c.Stats {
		mul[i] = physics.One
	}
	if fx != nil {
		for k := range fx.Count {
			a := &fx.Active[k]
			def := &c.Effects[a.Effect-1]
			if def.Period != 0 || def.Duration == EffectInstant {
				continue // these change bars as they happen, not values
			}
			for _, m := range def.Modifiers {
				v := m.Value
				switch m.Op {
				case OpAdd:
					add[m.Stat] += v * physics.Fixed(a.Stacks)
				case OpMultiply:
					for range a.Stacks {
						mul[m.Stat] = physics.Mul(mul[m.Stat], v)
					}
				case OpOverride:
					over[m.Stat], hasOver[m.Stat] = v, true
				}
			}
		}
	}
	for i, def := range c.Stats {
		v := physics.Mul(st.Base[i]+add[i], mul[i])
		if hasOver[i] {
			v = over[i]
		}
		st.Value[i] = min(max(v, def.Min), def.Max)
		if def.Kind == StatBar && st.Bar[i] > st.Value[i] {
			st.Bar[i] = st.Value[i]
		}
	}
}
