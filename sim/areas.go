package sim

import (
	"fmt"

	"exodust/server/physics"
)

// Areas: named rectangles and circles a map marks on its floor (map documents
// version 3, 2026-12-11: the layered grid of ../MAPS.md, chosen by Sergio that
// day; known bug 7 in exodustWeb's KNOWN_BUGS.md). Seen from above, they reach
// from the bottom of the world to its top. Their kind says what they are for:
//
//   - spawn: where players appear (spawners and spawn areas: known bug 15),
//   - goal: reaching it wins or moves the story on (known bug 16),
//   - trigger: whatever a world rule or a brain makes of it.
//
// Nothing uses them yet: which events an area raises, and how world rules and
// brains hear them, is known bug 9, a contract of its own whose options come
// first (Sergio's Roles rule). Until then the server checks them, keeps them in
// the Content, and plays nothing different.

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
}

// addAreas checks the map's areas and keeps them.
func (c *Content) addAreas(areas []AreaSpec) error {
	if len(areas) > MaxAreas {
		return fmt.Errorf("%d areas; at most %d", len(areas), MaxAreas)
	}
	lv := c.Level
	west, north := lv.westMM(), lv.northMM()
	east, south := west+int64(lv.width)*lv.cellMM, north-int64(lv.depth)*lv.cellMM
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
		if as.XMM < west || as.XMM > east || as.YMM < south || as.YMM > north {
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
		c.Areas = append(c.Areas, a)
	}
	return nil
}
