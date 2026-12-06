package physics

import (
	"cmp"
	"slices"
)

// The broadphase (step 2): a grid of CellSize squares over the floor plane,
// X and Y. Each body goes into the cells its reach covers this tick, and only
// bodies that share a cell can touch. Bodies can't overlap much, so even a
// brawl puts a handful in each cell, and the work grows with the number of
// bodies, never with its square (PHYSICS.md 2.8). Characters rarely stack, so
// a 2D grid is enough.
//
// The grid is a sorted list, not a Go map: Go visits a map in random order,
// and Step must give the same result every time.

// cellEntry is body in the cell whose key is cell.
type cellEntry struct {
	cell uint64
	body int32
}

// pair is two body indices, a < b.
type pair struct{ a, b int }

// findPairs lists, once each and in a fixed order, the pairs of bodies that
// may collide this step.
func (sp *Space) findPairs(bodies []Body, cfg Config, filter PairFilter) {
	sp.entries = sp.entries[:0]
	for i := range bodies {
		b := &bodies[i]
		if !b.Solid && !b.Zone {
			continue
		}
		area := sweptArea(b.Shape.Bounds().Offset(b.Pos), b.Vel) // where it is, grown by its step
		x0, x1 := cellOf(area.Min.X, cfg.CellSize), cellOf(area.Max.X, cfg.CellSize)
		y0, y1 := cellOf(area.Min.Y, cfg.CellSize), cellOf(area.Max.Y, cfg.CellSize)
		for x := x0; x <= x1; x++ {
			for y := y0; y <= y1; y++ {
				sp.entries = append(sp.entries, cellEntry{cell: cellKey(x, y), body: int32(i)})
			}
		}
	}
	slices.SortFunc(sp.entries, func(p, q cellEntry) int {
		if c := cmp.Compare(p.cell, q.cell); c != 0 {
			return c
		}
		return cmp.Compare(p.body, q.body)
	})

	sp.pairs = sp.pairs[:0]
	for start := 0; start < len(sp.entries); {
		end := start + 1
		for end < len(sp.entries) && sp.entries[end].cell == sp.entries[start].cell {
			end++
		}
		// Every two bodies in this cell; sorted, so a < b.
		for i := start; i < end; i++ {
			for j := i + 1; j < end; j++ {
				a, b := int(sp.entries[i].body), int(sp.entries[j].body)
				if mayCollide(&bodies[a], &bodies[b]) && (filter == nil || filter(a, b)) {
					sp.pairs = append(sp.pairs, pair{a, b})
				}
			}
		}
		start = end
	}

	// Two bodies that share several cells were listed once per cell.
	slices.SortFunc(sp.pairs, func(p, q pair) int {
		if c := cmp.Compare(p.a, q.a); c != 0 {
			return c
		}
		return cmp.Compare(p.b, q.b)
	})
	sp.pairs = slices.Compact(sp.pairs)
}

// mayCollide applies the pair rules that need no shapes: at least one of the
// two must move when pushed, two zones ignore each other, and their layers
// must agree both ways, which makes the rule symmetric (the project's rule 7).
func mayCollide(a, b *Body) bool {
	if a.Kind != Dynamic && b.Kind != Dynamic {
		return false
	}
	if a.Zone && b.Zone {
		return false
	}
	return a.Layer&b.Mask != 0 && b.Layer&a.Mask != 0
}

// cellOf returns the grid column (or row) coordinate v falls in, rounding
// down, below zero too.
func cellOf(v, size Fixed) int64 {
	q := int64(v / size)
	if v%size != 0 && v < 0 {
		q--
	}
	return q
}

// cellKey packs a cell's column and row into one number to sort by.
func cellKey(x, y int64) uint64 {
	return uint64(uint32(x))<<32 | uint64(uint32(y))
}
