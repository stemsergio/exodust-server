package sim

import (
	"fmt"
	"slices"

	"exodust/server/physics"
)

// Pieces: the static props a map is built from, baked into it. Written by
// Claude on 2026-12-06 for leak 2 of its review that day ("maps have no art
// layer"); baking them, rather than keeping them as entities, is Sergio's
// choice of that day, on Claude's options (../ARCHITECTURE.md, section 5).
//
// A piece is a prefab the map places in its "pieces" list. It has no physics:
// it never moves, nothing pushes it, gravity never pulls it. It only has
// collisions, which this server decides, and a model the browsers draw.
//
// Unlike an entity, a piece costs nothing while the game runs: no slot, no
// component rows, no work per tick, no bytes in snapshots. NewContent bakes
// its boxes into the static world, next to the level's solids, and clients
// get the list of pieces once, in the welcome, to draw them. Source does the same
// with its static props. Anything that must ever change (a door, a chest) is
// an entity.
//
// A prefab can be a piece when nothing in it can change: no Control, no
// Mover, a static Body (or none), and a Collider, if any, of boxes on the
// world layer that blocks rather than detects (not a zone). In the static
// world a piece blocks every solid body, like a wall: that is what the world
// layer means. Physics boxes never turn, so a piece faces a quarter turn:
// north, east, south or west.

const (
	// MaxPieces is the most pieces one map places (Claude's default of
	// 2026-12-06). Each is about 30 bytes of the welcome: 1.5 MB at most.
	MaxPieces = 50_000

	// maxPieceBoxes is the most boxes one piece collides with. A house with a
	// doorway needs a handful; exodustWeb's PrefabRules.MaxBoxes is the same.
	maxPieceBoxes = 64

	// maxIndexEntries caps the static world's index: how many times, over
	// all its solids, a solid covers one of the index's cells. 4 million
	// int32 are 16 MB.
	maxIndexEntries = 4_000_000

	// indexCellMM is the side of the static world's index cells: 4 m.
	// Nothing to do with the cells the map editor draws on: any size would
	// work, and 4 m keeps both the cells and the lists in them short.
	indexCellMM = 4_000

	quarterMilliDeg = fullTurnMilliDeg / 4 // a piece's heading is a multiple of this: 90°
)

// Piece is a piece as clients see it: its prefab, where it stands, which way
// it faces, and whether they draw it. Its collision is already in the static
// world; nothing here is ever looked at by a tick.
type Piece struct {
	Prefab  PrefabID
	Pos     physics.Vec3
	Heading physics.Angle // north, east, south or west, exactly
	Visible bool          // its prefab has a Visual, and it (or the map) says it shows
}

// addPieces checks the pieces, keeps them for the clients, and builds the
// static world from the level's solids and the boxes of the solid pieces. ids
// finds a prefab by its name. A map without pieces still gets its static
// world: the level alone.
func (c *Content) addPieces(pieces []PieceSpec, ids map[string]PrefabID) error {
	if len(pieces) > MaxPieces {
		return fmt.Errorf("%d pieces; at most %d", len(pieces), MaxPieces)
	}
	solids := slices.Clone(c.Level.solids)
	c.Pieces = make([]Piece, 0, len(pieces))
	for i, ps := range pieces {
		id, ok := ids[ps.Prefab]
		if !ok {
			return fmt.Errorf("piece %d: there is no prefab %q", i+1, ps.Prefab)
		}
		what := fmt.Sprintf("piece %d (%s)", i+1, ps.Prefab)
		p := c.Prefab(id)
		if !p.Piece {
			return fmt.Errorf("%s: that prefab can't be a piece; a piece has no Control or Mover, a static body (or none), and a collider (or none) of boxes on the world layer", what)
		}
		pos, err := c.placedAt(what, ps.XMM, ps.YMM, ps.ZMM)
		if err != nil {
			return err
		}
		if ps.HeadingMilliDeg%quarterMilliDeg != 0 {
			return fmt.Errorf("%s faces %d thousandths of a degree; a piece faces north, east, south or west (0, 90, 180 or 270 degrees)", what, ps.HeadingMilliDeg)
		}
		heading, err := headingOf(ps.HeadingMilliDeg)
		if err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}

		// The map's switches, as for entities: one for something the prefab
		// doesn't have (a Visual, a collider) changes nothing.
		visible := p.Visual != nil && p.Visual.Visible
		overrideOf(ps.Visible).apply(&visible)
		solid := p.PieceSolid
		overrideOf(ps.Active).apply(&solid)
		if solid {
			for _, b := range p.PieceBoxes {
				// Prefabs are made facing south (spec.go): turn, then place.
				solids = append(solids, physics.BoxSolid(facing(physics.BoxOf(b), heading).Box.Offset(pos)))
			}
		}
		c.Pieces = append(c.Pieces, Piece{Prefab: id, Pos: pos, Heading: heading, Visible: visible && p.Visual != nil})
	}

	static, err := newStaticWorld(c.Level.bounds, solids)
	if err != nil {
		return err
	}
	c.static = static
	return nil
}

// staticWorld is everything that never moves, as physics sees it: the
// level's solids that collide, and the boxes of the solid pieces. NewContent
// builds it once; ticks only read it, so every instance that plays one
// Content shares it, from as many goroutines as there are instances.
//
// Its index is a grid of cells over the map's bounds, each listing the
// solids that cover it, so that finding the solids near a body means looking
// at the few cells under it, whether the map is 15 m or 1 km across. This kind
// of shortcut is called a "broadphase": a cheap first pass that throws away
// what can't possibly collide, before the exact test.
type staticWorld struct {
	solids []physics.Solid
	first  []cellAt  // for each solid, the first cell it covers: its north-west one
	cells  [][]int32 // for each cell, the solids that cover it, by index into solids

	west, north  physics.Fixed // the index's north-west corner: the map's
	width, depth int           // cells west to east, and north to south
}

// cellAt names one cell of the index.
type cellAt struct{ col, row int32 }

// The static world is the one physics.Step moves bodies against.
var _ physics.StaticWorld = (*staticWorld)(nil)

// newStaticWorld indexes solids over the map's bounds b: each goes into every
// cell its Bounds cover (anything beyond an edge of the bounds counts as the
// cell on that edge). Too many cells over all the solids gives an error.
func newStaticWorld(b Bounds, solids []physics.Solid) (*staticWorld, error) {
	w := &staticWorld{
		solids: solids,
		first:  make([]cellAt, len(solids)),
		west:   physics.FromMM(b.WestMM),
		north:  physics.FromMM(b.NorthMM),
		width:  int((b.EastMM - b.WestMM + indexCellMM - 1) / indexCellMM),
		depth:  int((b.NorthMM - b.SouthMM + indexCellMM - 1) / indexCellMM),
	}
	total := 0
	for i := range solids {
		col0, col1, row0, row1 := w.cellRange(solids[i].Bounds)
		w.first[i] = cellAt{col: int32(col0), row: int32(row0)}
		total += (col1 - col0 + 1) * (row1 - row0 + 1)
		if total > maxIndexEntries {
			return nil, fmt.Errorf("the solids cover too much of the map: more than %d cells of %d m, counted solid by solid", maxIndexEntries, indexCellMM/1000)
		}
	}
	w.cells = make([][]int32, w.width*w.depth)
	for i := range solids {
		col0, col1, row0, row1 := w.cellRange(solids[i].Bounds)
		for row := row0; row <= row1; row++ {
			for col := col0; col <= col1; col++ {
				k := row*w.width + col
				w.cells[k] = append(w.cells[k], int32(i))
			}
		}
	}
	return w, nil
}

// SolidsNear appends to into the solids that could touch area, and returns
// the result: the physics.StaticWorld contract. A solid that covers several
// of the cells under area is handed over once, from the first of those cells
// (the north-west one): the same solid twice would only cost time.
func (w *staticWorld) SolidsNear(area physics.Box, into []physics.Solid) []physics.Solid {
	col0, col1, row0, row1 := w.cellRange(area)
	for row := row0; row <= row1; row++ {
		for col := col0; col <= col1; col++ {
			for _, i := range w.cells[row*w.width+col] {
				f := w.first[i]
				if col == max(int(f.col), col0) && row == max(int(f.row), row0) {
					into = append(into, w.solids[i])
				}
			}
		}
	}
	return into
}

// cellRange returns the cells under area: columns col0 to col1 and rows row0
// to row1, both ends included. Anything beyond an edge of the index counts as
// the cell on that edge. A box that ends exactly on a line between two cells
// is in both, so a body touching a solid always finds it.
func (w *staticWorld) cellRange(area physics.Box) (col0, col1, row0, row1 int) {
	// Columns count from the west edge eastwards (+X); rows from the north
	// edge southwards (-Y), so the north side of the area gives the first row.
	col0 = cellIndex(area.Min.X-w.west, w.width)
	col1 = cellIndex(area.Max.X-w.west, w.width)
	row0 = cellIndex(w.north-area.Max.Y, w.depth)
	row1 = cellIndex(w.north-area.Min.Y, w.depth)
	return col0, col1, row0, row1
}

// cellIndex returns which cell a distance d, measured from the index's edge,
// falls in, clamped to 0..count-1: anything before the index counts as the
// first cell, anything past it as the last.
func cellIndex(d physics.Fixed, count int) int {
	if d <= 0 {
		return 0
	}
	// From raw units to cells: d/One is metres, x1000 is mm, /indexCellMM is
	// cells. Multiplying before dividing keeps it exact; d is positive here,
	// so rounding toward zero is rounding down.
	return min(int(int64(d)*1000/(int64(physics.One)*indexCellMM)), count-1)
}

// Over reports whether something a body could stand on is under the point
// (x, y), in mm: the box around one of the static world's solids, other than
// a wall with no end (it reaches above the world's ceiling). Brains use it to
// choose where to walk (cmd/server/brains.go), from their own goroutines:
// it only reads. Beside a solid that is not a box it may say yes a little
// too soon.
func (c *Content) Over(xMM, yMM int64) bool {
	if !withinMap(xMM) || !withinMap(yMM) {
		return false
	}
	x, y := physics.FromMM(xMM), physics.FromMM(yMM)
	ceiling := physics.FromMM(edgeCeilMM)
	at := physics.Box{Min: physics.Vec3{X: x, Y: y}, Max: physics.Vec3{X: x, Y: y}}
	for _, s := range c.static.SolidsNear(at, nil) {
		b := s.Bounds
		if b.Min.X <= x && x <= b.Max.X && b.Min.Y <= y && y <= b.Max.Y && b.Max.Z < ceiling {
			return true
		}
	}
	return false
}

// canBePiece reports whether a prefab of this design may be placed as a
// piece: nothing in it can ever change (see the top of this file).
func (ps PrefabSpec) canBePiece() bool {
	if ps.Control || ps.Mover != nil {
		return false
	}
	if ps.Interactable != nil || len(ps.Scripts) > 0 {
		return false // E reaches it, or something happens to it: it can change (since 2026-12-28)
	}
	if ps.Body != nil && ps.Body.Mode != "static" {
		return false
	}
	if c := ps.Collider; c != nil {
		return c.Layer == "world" && !c.Zone && (c.Shape == "box" || c.Shape == "boxes")
	}
	return true
}
