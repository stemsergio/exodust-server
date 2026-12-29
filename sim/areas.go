package sim

import (
	"fmt"

	"exodust/server/physics"
)

// Areas: named rectangles and circles a map marks on its floor (map documents
// version 3, 2026-12-11: the layered grid of ../MAPS.md, chosen by Sergio that
// day; known bug 7 in exodustWeb's KNOWN_BUGS.md); since 2026-12-15 they come
// in the built map, as the editor placed them. Seen from above, they reach
// from the bottom of the world to its top. Their kind says what they are for:
//
//   - spawn: where players appear (spawners and spawn areas: known bug 15),
//   - goal: reaching it wins or moves the story on (known bug 16),
//   - trigger: whatever a world rule or a brain makes of it.
//
// Since 2026-12-28 (plan step 22, ../GAMEPLAY.md) they raise events: who
// entered and who left each one, every tick (events.go; known bug 9's first
// option in ../MAPS.md), and the scripts on them react (scripts.go). An area of
// kind spawn may be where a travel arrives: its middle, at the height of the
// floor there (Z, which exodustWeb's builder works out), facing its Facing.

// The limits of areas (exodustWeb's MapRules has the same ones, in metres).
const (
	MaxAreas        = 1000
	minAreaSideMM   = 250       // a rectangle's side, or a circle's radius, at least a quarter metre
	maxAreaSideMM   = MaxSideMM // a rectangle as big as the biggest map
	maxAreaRadiusMM = MaxSideMM / 2
	areaKindSpawn   = "spawn"
	areaKindGoal    = "goal"
	areaKindTrigger = "trigger"
	areaShapeRect   = "rect"
	areaShapeCircle = "circle"
)

// AreaSpec is an area as designed: exodustWeb's MapArea.
type AreaSpec struct {
	Name  string // 1 to 64 lower-case letters and digits in groups joined by hyphens, like a prefab's; one per map
	Kind  string // "spawn", "goal" or "trigger"
	Shape string // "rect" or "circle"

	XMM, YMM         int64 // its centre
	WidthMM, DepthMM int64 // a rect: west to east, and south to north
	RadiusMM         int64 // a circle

	// Since 2026-12-28: the height of the floor under its centre (a travel
	// arrives there), the way an arrival faces (nil: as the body faced), and
	// its scripts (scripts.go).
	ZMM            int64
	FacingMilliDeg *int64
	Scripts        []ScriptSpec
}

// AreaKind says what an area is for.
type AreaKind uint8

const (
	AreaSpawn AreaKind = iota + 1
	AreaGoal
	AreaTrigger
)

// Area is an area as the server keeps it. Like prefabs, it never changes
// while the map is played, so it may hold a string.
type Area struct {
	Name   string
	Kind   AreaKind
	Circle bool          // a circle of Radius; otherwise a rectangle of HalfX by HalfY each way
	Centre physics.Vec3  // on the plane z = 0: an area spans every height
	HalfX  physics.Fixed // a rectangle's half width, west to east
	HalfY  physics.Fixed // a rectangle's half depth, south to north
	Radius physics.Fixed // a circle's radius

	// Since 2026-12-28: where a travel to it arrives (its centre at the
	// floor's height Z, facing Facing if HasFacing) and its scripts, indices
	// into Content.Scripts.
	Z         physics.Fixed
	Facing    physics.Angle
	HasFacing bool
	Scripts   []int32
}

// Contains reports whether p is inside the area, seen from above: edges
// included, every height.
func (a *Area) Contains(p physics.Vec3) bool {
	dx, dy := p.X-a.Centre.X, p.Y-a.Centre.Y
	if a.Circle {
		// Squared raw lengths overflow an int64 at a kilometre (6.6e10 raw,
		// squared 4.3e21), so: a cheap box first, then the circle on whole
		// millimetres (at most 1e6, squared 1e12).
		if dx < -a.Radius || dx > a.Radius || dy < -a.Radius || dy > a.Radius {
			return false
		}
		mx, my, mr := toMM(dx), toMM(dy), toMM(a.Radius)
		return mx*mx+my*my <= mr*mr
	}
	return dx >= -a.HalfX && dx <= a.HalfX && dy >= -a.HalfY && dy <= a.HalfY
}

// Arrival is where a travel to this area puts a body facing heading: its
// centre on the floor there, facing its Facing when it has one.
func (a *Area) Arrival(heading physics.Angle) Spawn {
	if a.HasFacing {
		heading = a.Facing
	}
	return Spawn{Pos: physics.Vec3{X: a.Centre.X, Y: a.Centre.Y, Z: a.Z}, Heading: heading}
}

// AreaNamed returns the index of the area called name in Content.Areas, and
// false if the map has none: the server finds where a travel arrives with it.
func (c *Content) AreaNamed(name string) (int32, bool) {
	for i := range c.Areas {
		if c.Areas[i].Name == name {
			return int32(i), true
		}
	}
	return NoArea, false
}

// areaCellMM is the side of areaIndex's cells: 32 m. A map of 1 km has 32 x
// 32 of them; an area covering it all is listed in each, 1 024 entries.
const areaCellMM = 32_000

// areaIndex finds the areas that may hold a point: the map cut into square
// cells, each listing the areas whose box reaches into it, in the areas'
// order. It is built once with the Content and only read.
type areaIndex struct {
	west, south physics.Fixed // the map's corner
	cols, rows  int
	cells       [][]int32 // cells[row*cols+col]: indices into Content.Areas
}

// newAreaIndex builds the index of areas over a map of bounds b.
func newAreaIndex(b Bounds, areas []Area) areaIndex {
	idx := areaIndex{
		west:  physics.FromMM(b.WestMM),
		south: physics.FromMM(b.SouthMM),
		cols:  int((b.EastMM-b.WestMM)/areaCellMM) + 1,
		rows:  int((b.NorthMM-b.SouthMM)/areaCellMM) + 1,
	}
	if len(areas) == 0 {
		return idx
	}
	idx.cells = make([][]int32, idx.cols*idx.rows)
	for i := range areas {
		a := &areas[i]
		hx, hy := a.HalfX, a.HalfY
		if a.Circle {
			hx, hy = a.Radius, a.Radius
		}
		c0, r0 := idx.cell(a.Centre.X-hx, a.Centre.Y-hy)
		c1, r1 := idx.cell(a.Centre.X+hx, a.Centre.Y+hy)
		for r := r0; r <= r1; r++ {
			for c := c0; c <= c1; c++ {
				idx.cells[r*idx.cols+c] = append(idx.cells[r*idx.cols+c], int32(i))
			}
		}
	}
	return idx
}

// cell returns the column and row of the cell holding (x, y), clamped to the
// map: an area may reach past the map's edge.
func (idx *areaIndex) cell(x, y physics.Fixed) (col, row int) {
	cellSide := physics.FromMM(areaCellMM)
	col = int((x - idx.west) / cellSide)
	row = int((y - idx.south) / cellSide)
	if x < idx.west {
		col = 0
	}
	if y < idx.south {
		row = 0
	}
	return min(max(col, 0), idx.cols-1), min(max(row, 0), idx.rows-1)
}

// near returns the areas that may hold p: test each with Area.Contains.
func (idx *areaIndex) near(p physics.Vec3) []int32 {
	if idx.cells == nil {
		return nil
	}
	col, row := idx.cell(p.X, p.Y)
	return idx.cells[row*idx.cols+col]
}

// addAreas checks the map's areas and keeps them.
func (c *Content) addAreas(areas []AreaSpec) error {
	if len(areas) > MaxAreas {
		return fmt.Errorf("%d areas; at most %d", len(areas), MaxAreas)
	}
	b := c.Level.bounds
	names := make(map[string]bool, len(areas)) // only looked up, never walked
	for i, as := range areas {
		what := fmt.Sprintf("area %d (%s)", i+1, as.Name)
		if !isName(as.Name) {
			return fmt.Errorf("area %d: a name is 1 to %d lower-case letters and digits, in groups joined by single hyphens", i+1, maxNameLength)
		}
		if names[as.Name] {
			return fmt.Errorf("%s: two areas are called %q", what, as.Name)
		}
		names[as.Name] = true
		a := Area{Name: as.Name}
		switch as.Kind {
		case areaKindSpawn:
			a.Kind = AreaSpawn
		case areaKindGoal:
			a.Kind = AreaGoal
		case areaKindTrigger:
			a.Kind = AreaTrigger
		default:
			return fmt.Errorf("%s: there is no kind of area %q", what, as.Kind)
		}
		if as.XMM < b.WestMM || as.XMM > b.EastMM || as.YMM < b.SouthMM || as.YMM > b.NorthMM {
			return fmt.Errorf("%s: its centre is outside the map", what)
		}
		a.Centre = physics.Vec3{X: physics.FromMM(as.XMM), Y: physics.FromMM(as.YMM)}
		switch as.Shape {
		case areaShapeRect:
			if as.WidthMM < minAreaSideMM || as.WidthMM > maxAreaSideMM || as.DepthMM < minAreaSideMM || as.DepthMM > maxAreaSideMM {
				return fmt.Errorf("%s: a rectangle's sides are %d to %d mm, not %d by %d", what, minAreaSideMM, maxAreaSideMM, as.WidthMM, as.DepthMM)
			}
			a.HalfX, a.HalfY = physics.FromMM(as.WidthMM)/2, physics.FromMM(as.DepthMM)/2
		case areaShapeCircle:
			if as.RadiusMM < minAreaSideMM || as.RadiusMM > maxAreaRadiusMM {
				return fmt.Errorf("%s: a circle's radius is %d to %d mm, not %d", what, minAreaSideMM, maxAreaRadiusMM, as.RadiusMM)
			}
			a.Circle, a.Radius = true, physics.FromMM(as.RadiusMM)
		default:
			return fmt.Errorf("%s: there is no shape %q", what, as.Shape)
		}
		if as.ZMM < -edgeFloorMM || as.ZMM >= maxPlacedZMM {
			return fmt.Errorf("%s: its floor is %d mm high; it must be %d to %d", what, as.ZMM, -edgeFloorMM, maxPlacedZMM-1)
		}
		a.Z = physics.FromMM(as.ZMM)
		if as.FacingMilliDeg != nil {
			facing, err := headingOf(*as.FacingMilliDeg)
			if err != nil {
				return fmt.Errorf("%s: its facing: %w", what, err)
			}
			a.Facing, a.HasFacing = facing, true
		}
		c.Areas = append(c.Areas, a)
	}
	c.areaCells = newAreaIndex(b, c.Areas)
	return nil
}

// toMM turns a length into whole millimetres, rounding toward zero.
func toMM(f physics.Fixed) int64 { return int64(f) * 1000 / int64(physics.One) }
