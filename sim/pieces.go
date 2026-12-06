package sim

import (
	"fmt"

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
// its boxes into the static world, next to the level's walls, and clients get
// the list of pieces once, in the welcome, to draw them. Source does the same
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

	// maxPieceCells caps the static world's index: how many times, over all
	// the pieces' boxes, a box covers a cell. 4 million int32 are 16 MB.
	maxPieceCells = 4_000_000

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
// static world from the level and the boxes of the solid ones. ids finds a
// prefab by its name. A map without pieces still gets its static world: the
// level alone.
func (c *Content) addPieces(pieces []PieceSpec, ids map[string]PrefabID) error {
	if len(pieces) > MaxPieces {
		return fmt.Errorf("%d pieces; at most %d", len(pieces), MaxPieces)
	}
	var boxes []physics.Box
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
				boxes = append(boxes, facing(physics.BoxOf(b), heading).Box.Offset(pos))
			}
		}
		c.Pieces = append(c.Pieces, Piece{Prefab: id, Pos: pos, Heading: heading, Visible: visible && p.Visual != nil})
	}

	static, err := newStaticWorld(c.Level, boxes)
	if err != nil {
		return err
	}
	c.static = static
	return nil
}

// staticWorld is everything that never moves, as physics sees it: the level's
// walls and floor, and the boxes of the solid pieces. NewContent builds it
// once; ticks only read it, so every instance that plays one Content shares
// it, from as many goroutines as there are instances.
type staticWorld struct {
	level *Level
	boxes []physics.Box // the pieces' boxes, turned and placed in the world
	first []cellAt      // for each box, the first cell it covers: its north-west corner
	cells [][]int32     // for each cell of the level, the boxes that cover it, by index into boxes
}

// cellAt names one cell of the level.
type cellAt struct{ col, row int32 }

// The static world is the one physics.Step moves bodies against.
var _ physics.StaticWorld = (*staticWorld)(nil)

// newStaticWorld indexes boxes by the level's cells: each box goes into
// every cell it covers (anything beyond an edge of the grid counts as the
// cell on that edge), so finding the boxes near a body means looking at a few
// cells, as for the walls. Too many cells over all the boxes gives an error.
func newStaticWorld(lv *Level, boxes []physics.Box) (*staticWorld, error) {
	w := &staticWorld{level: lv, boxes: boxes}
	if len(boxes) == 0 {
		return w, nil
	}
	w.first = make([]cellAt, len(boxes))
	total := 0
	for i, b := range boxes {
		col0, col1, row0, row1 := lv.cellRange(b, 0)
		w.first[i] = cellAt{col: int32(col0), row: int32(row0)}
		total += (col1 - col0 + 1) * (row1 - row0 + 1)
		if total > maxPieceCells {
			return nil, fmt.Errorf("the pieces' boxes cover too much of the map: more than %d cells counted box by box", maxPieceCells)
		}
	}
	w.cells = make([][]int32, lv.width*lv.depth)
	for i, b := range boxes {
		col0, col1, row0, row1 := lv.cellRange(b, 0)
		for row := row0; row <= row1; row++ {
			for col := col0; col <= col1; col++ {
				k := row*lv.width + col
				w.cells[k] = append(w.cells[k], int32(i))
			}
		}
	}
	return w, nil
}

// SolidsNear appends to into the walls and the pieces' boxes that could touch
// area, and returns the result: the physics.StaticWorld contract. A box that
// covers several of the cells under area is handed over once, from the first
// of those cells (the north-west one): the same box twice would only cost
// time.
func (w *staticWorld) SolidsNear(area physics.Box, into []physics.Box) []physics.Box {
	into = w.level.SolidsNear(area, into)
	if len(w.boxes) == 0 {
		return into
	}
	col0, col1, row0, row1 := w.level.cellRange(area, 0)
	for row := row0; row <= row1; row++ {
		for col := col0; col <= col1; col++ {
			for _, i := range w.cells[row*w.level.width+col] {
				f := w.first[i]
				if col == max(int(f.col), col0) && row == max(int(f.row), row0) {
					into = append(into, w.boxes[i])
				}
			}
		}
	}
	return into
}

// GroundAt is the level's floor: pieces hold bodies up through SolidsNear,
// like any box, not as ground.
func (w *staticWorld) GroundAt(x, y physics.Fixed) (physics.Fixed, bool) {
	return w.level.GroundAt(x, y)
}

// canBePiece reports whether a prefab of this design may be placed as a
// piece: nothing in it can ever change (see the top of this file).
func (ps PrefabSpec) canBePiece() bool {
	if ps.Control || ps.Mover != nil {
		return false
	}
	if ps.Body != nil && ps.Body.Mode != "static" {
		return false
	}
	if c := ps.Collider; c != nil {
		return c.Layer == "world" && !c.Zone && (c.Shape == "box" || c.Shape == "boxes")
	}
	return true
}
