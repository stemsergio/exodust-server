package main

// The game maker's documents as exodustWeb sends them, and how they become
// what sim checks and plays (plan step 6, 2026-12-05).
//
// exodustWeb's side of this contract: Models/MapDocument.cs and
// Models/PrefabDocument.cs (the documents) and Controllers/InternalMapsController.cs
// (the answer that carries them, see mapsource.go). Change both sides together.
//
// The numbers in the documents are designers' numbers: metres, kilograms,
// seconds and degrees, with at most three decimals. They are read here
// exactly, as whole thousandths (millimetres, grams...), never through a
// float: json.Number keeps each number's text, and parseMilli reads it. A
// float could round differently on another machine, and sim must not.
//
// This file only reads. Every rule about what the numbers may be lives in sim
// (spec.go), which checks it all again: the server never trusts what it
// receives.

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"exodust/server/sim"
)

const (
	// The document versions this server reads. A newer one means exodustWeb
	// changed a format: update this file first. Maps: version 3 since
	// 2026-12-11 (the layered grid, ../../MAPS.md); version 2, the same
	// without levels, wall runs and areas, still reads (exodustWeb upgrades
	// what it sends, but a server may meet a site from before).
	minMapSchemaVersion = 2
	mapSchemaVersion    = 3
	prefabSchemaVersion = 1
)

// mapDocument mirrors MapDocument.cs. Fields this server doesn't use are
// skipped by the JSON decoder.
type mapDocument struct {
	SchemaVersion int         `json:"schemaVersion"`
	CellSizeMM    int64       `json:"cellSizeMm"`
	Width         int         `json:"width"`
	Depth         int         `json:"depth"`
	Floor         []string    `json:"floor"`
	MaxPlayers    *int        `json:"maxPlayers"` // a pointer tells a missing field (use the default) from a real 0
	Spawns        []spawnDoc  `json:"spawns"`
	Entities      []entityDoc `json:"entities"`
	Pieces        []pieceDoc  `json:"pieces"` // since 2026-12-06 (sim/pieces.go); an optional field, so still version 2

	// Since version 3 (2026-12-11), all optional: each cell's level (rows of
	// sim.LevelDigits, like the floor's), the wall runs, and the areas.
	Levels []string  `json:"levels"`
	Walls  []wallDoc `json:"walls"`
	Areas  []areaDoc `json:"areas"`
}

// wallDoc is a wall run: from (x1, y1) to (x2, y2), corners of the grid in
// metres, rising height metres above the higher floor beside it, or endless.
type wallDoc struct {
	X1      json.Number `json:"x1"`
	Y1      json.Number `json:"y1"`
	X2      json.Number `json:"x2"`
	Y2      json.Number `json:"y2"`
	Height  json.Number `json:"height"`
	Endless bool        `json:"endless"`
}

// areaDoc is an area (sim/areas.go): its centre in metres, and a rectangle's
// width and depth or a circle's radius.
type areaDoc struct {
	Name   string      `json:"name"`
	Kind   string      `json:"kind"`  // "spawn", "goal" or "trigger"
	Shape  string      `json:"shape"` // "rect" or "circle"
	X      json.Number `json:"x"`
	Y      json.Number `json:"y"`
	Width  json.Number `json:"width"`
	Depth  json.Number `json:"depth"`
	Radius json.Number `json:"radius"`
}

// levelConfig reads the map's grid, levels and wall runs into what
// sim.NewLevel builds and checks.
func (d mapDocument) levelConfig() (sim.LevelConfig, error) {
	cfg := sim.LevelConfig{Rows: d.Floor, CellMM: d.CellSizeMM, Levels: d.Levels}
	var r reader
	for i, w := range d.Walls {
		what := fmt.Sprintf("wall run %d", i+1)
		ws := sim.WallSpec{
			X1MM:    r.milli(w.X1, what, "x1", required),
			Y1MM:    r.milli(w.Y1, what, "y1", required),
			X2MM:    r.milli(w.X2, what, "x2", required),
			Y2MM:    r.milli(w.Y2, what, "y2", required),
			Endless: w.Endless,
		}
		if !w.Endless {
			ws.HeightMM = r.milli(w.Height, what, "height", required)
		}
		cfg.Walls = append(cfg.Walls, ws)
	}
	return cfg, r.err
}

// pieceDoc is a piece the map places: its prefab's name, where (metres; z up
// from the floor), its heading (0, 90, 180 or 270 degrees) and the switches it
// changes (visible, active; a piece has no gravity).
type pieceDoc struct {
	Prefab    string        `json:"prefab"`
	X         json.Number   `json:"x"`
	Y         json.Number   `json:"y"`
	Z         json.Number   `json:"z"`
	Heading   json.Number   `json:"heading"`
	Overrides *overridesDoc `json:"overrides"`
}

// spawnDoc is a spawn point: metres east and north, a compass heading in degrees.
type spawnDoc struct {
	X       json.Number `json:"x"`
	Y       json.Number `json:"y"`
	Heading json.Number `json:"heading"`
}

// entityDoc is an entity the map places: its prefab's name, where (metres; z
// up from the floor), its heading (degrees), the switches it changes, and the
// brain that drives it, if any (plan step 7; brains.go).
type entityDoc struct {
	Prefab    string        `json:"prefab"`
	X         json.Number   `json:"x"`
	Y         json.Number   `json:"y"`
	Z         json.Number   `json:"z"`
	Heading   json.Number   `json:"heading"`
	Overrides *overridesDoc `json:"overrides"`
	Brain     *brainDoc     `json:"brain"`
}

// brainDoc mirrors MapBrain in MapDocument.cs.
type brainDoc struct {
	Kind   string      `json:"kind"`   // "wander" or "patrol"
	Wait   json.Number `json:"wait"`   // seconds at each point
	Radius json.Number `json:"radius"` // wander: metres from home
	Route  []pointDoc  `json:"route"`  // patrol
	Loop   *bool       `json:"loop"`   // patrol; missing: true
}

// pointDoc is a point on the floor, in metres.
type pointDoc struct {
	X json.Number `json:"x"`
	Y json.Number `json:"y"`
}

type overridesDoc struct {
	Visible *bool `json:"visible"`
	Active  *bool `json:"active"`
	Gravity *bool `json:"gravity"`
}

// prefabEntry is one prefab in exodustWeb's answer.
type prefabEntry struct {
	Name     string         `json:"name"`
	Revision int            `json:"revision"`
	Document prefabDocument `json:"document"`
}

// prefabDocument mirrors PrefabDocument.cs. A missing component is nil.
type prefabDocument struct {
	SchemaVersion int          `json:"schemaVersion"`
	Body          *bodyDoc     `json:"body"`
	Collider      *colliderDoc `json:"collider"`
	Control       *struct{}    `json:"control"` // no settings: being there is what counts
	Visual        *visualDoc   `json:"visual"`
	Mover         *moverDoc    `json:"mover"`
}

type bodyDoc struct {
	Mode    string      `json:"mode"`
	Mass    json.Number `json:"mass"` // kg; dynamic bodies only
	Gravity bool        `json:"gravity"`
}

type colliderDoc struct {
	Shape        string      `json:"shape"`
	Radius       json.Number `json:"radius"` // a capsule, metres
	Height       json.Number `json:"height"`
	West         json.Number `json:"west"` // a box, metres from the origin
	East         json.Number `json:"east"`
	South        json.Number `json:"south"`
	North        json.Number `json:"north"`
	Bottom       json.Number `json:"bottom"`
	Top          json.Number `json:"top"`
	Boxes        []boxDoc    `json:"boxes"` // shape "boxes": a piece's, from its model
	Layer        string      `json:"layer"`
	CollidesWith []string    `json:"collidesWith"`
	Friction     json.Number `json:"friction"`
	Restitution  json.Number `json:"restitution"`
	Active       bool        `json:"active"`
	Zone         bool        `json:"zone"`
}

// boxDoc is one box of a "boxes" collider, in metres from the origin, facing south.
type boxDoc struct {
	West   json.Number `json:"west"`
	East   json.Number `json:"east"`
	South  json.Number `json:"south"`
	North  json.Number `json:"north"`
	Bottom json.Number `json:"bottom"`
	Top    json.Number `json:"top"`
}

type visualDoc struct {
	Model   string `json:"model"`
	Visible bool   `json:"visible"`
}

type moverDoc struct {
	Speed        json.Number `json:"speed"`        // m/s
	Acceleration json.Number `json:"acceleration"` // m/s²
	Deceleration json.Number `json:"deceleration"` // m/s²
	AirControl   json.Number `json:"airControl"`   // 0 to 1
	TurnRate     json.Number `json:"turnRate"`     // degrees per second
	JumpHeight   json.Number `json:"jumpHeight"`   // m; 0 or missing: it can't jump
	JumpSpread   json.Number `json:"jumpSpread"`   // 0 to 0.5: the share of the height the die adds or takes
	JumpTilt     json.Number `json:"jumpTilt"`     // degrees: how far the die tilts a jump
	AirAim       json.Number `json:"airAim"`       // degrees: how far the aim turns from the body in a jump, each way
	JumpBuffer   json.Number `json:"jumpBuffer"`   // s: how long a press of Space waits to be used (since 2026-12-11)

	// The landing (since 2026-12-11, known bug 21; sim/components.go).
	Landing     string      `json:"landing"`     // "classic" or "dynamic"
	LandingTime json.Number `json:"landingTime"` // s: classic, on the ground before the next jump
	LandingGrip json.Number `json:"landingGrip"` // s: dynamic, of legs and ground a jump right after landing gets
	BraceDecel  json.Number `json:"braceDecel"`  // m/s²: dynamic, how hard bracing brakes; 0: it can't brace
}

// contentSpec turns exodustWeb's answer into the design sim checks and plays,
// on lv, the map's grid (already built).
func (a worldMapResponse) contentSpec(lv *sim.Level) (sim.ContentSpec, error) {
	spec := sim.ContentSpec{Level: lv}
	for _, p := range a.Prefabs {
		ps, err := p.spec()
		if err != nil {
			return sim.ContentSpec{}, fmt.Errorf("prefab %q: %w", p.Name, err)
		}
		spec.Prefabs = append(spec.Prefabs, ps)
	}

	var r reader
	for i, sp := range a.Document.Spawns {
		what := fmt.Sprintf("spawn point %d", i+1)
		spec.Spawns = append(spec.Spawns, sim.SpawnSpec{
			XMM:             r.milli(sp.X, what, "x", required),
			YMM:             r.milli(sp.Y, what, "y", required),
			HeadingMilliDeg: r.milli(sp.Heading, what, "heading", optional),
		})
	}
	for i, e := range a.Document.Entities {
		what := fmt.Sprintf("entity %d", i+1)
		ps := sim.PlacementSpec{
			Prefab:          e.Prefab,
			XMM:             r.milli(e.X, what, "x", required),
			YMM:             r.milli(e.Y, what, "y", required),
			ZMM:             r.milli(e.Z, what, "z", optional),
			HeadingMilliDeg: r.milli(e.Heading, what, "heading", optional),
		}
		if o := e.Overrides; o != nil {
			ps.Visible, ps.Active, ps.Gravity = o.Visible, o.Active, o.Gravity
		}
		spec.Placed = append(spec.Placed, ps)
	}
	for i, p := range a.Document.Pieces {
		what := fmt.Sprintf("piece %d", i+1)
		ps := sim.PieceSpec{
			Prefab:          p.Prefab,
			XMM:             r.milli(p.X, what, "x", required),
			YMM:             r.milli(p.Y, what, "y", required),
			ZMM:             r.milli(p.Z, what, "z", optional),
			HeadingMilliDeg: r.milli(p.Heading, what, "heading", optional),
		}
		if o := p.Overrides; o != nil {
			ps.Visible, ps.Active = o.Visible, o.Active
		}
		spec.Pieces = append(spec.Pieces, ps)
	}
	for i, ar := range a.Document.Areas {
		what := fmt.Sprintf("area %d", i+1)
		as := sim.AreaSpec{
			Name:  ar.Name,
			Kind:  ar.Kind,
			Shape: ar.Shape,
			XMM:   r.milli(ar.X, what, "x", required),
			YMM:   r.milli(ar.Y, what, "y", required),
		}
		if ar.Shape == "circle" { // another shape: sim refuses it, by name
			as.RadiusMM = r.milli(ar.Radius, what, "radius", required)
		} else {
			as.WidthMM = r.milli(ar.Width, what, "width", required)
			as.DepthMM = r.milli(ar.Depth, what, "depth", required)
		}
		spec.Areas = append(spec.Areas, as)
	}
	return spec, r.err
}

// spec turns one prefab's document into its design.
func (p prefabEntry) spec() (sim.PrefabSpec, error) {
	d := p.Document
	if d.SchemaVersion != prefabSchemaVersion {
		return sim.PrefabSpec{}, fmt.Errorf("document version %d; this server reads version %d", d.SchemaVersion, prefabSchemaVersion)
	}
	var r reader
	ps := sim.PrefabSpec{Name: p.Name, Control: d.Control != nil}
	if b := d.Body; b != nil {
		ps.Body = &sim.BodySpec{Mode: b.Mode, Gravity: b.Gravity}
		if b.Mode == "dynamic" {
			ps.Body.MassG = r.milli(b.Mass, "body", "mass", required) // thousandths of a kg: grams
		}
	}
	if c := d.Collider; c != nil {
		cs := &sim.ColliderSpec{
			Shape:            c.Shape,
			Layer:            c.Layer,
			CollidesWith:     c.CollidesWith,
			FrictionMilli:    r.milli(c.Friction, "collider", "friction", optional),
			RestitutionMilli: r.milli(c.Restitution, "collider", "restitution", optional),
			Active:           c.Active,
			Zone:             c.Zone,
		}
		switch c.Shape { // another shape: sim refuses it, by name
		case "capsule":
			cs.RadiusMM = r.milli(c.Radius, "collider", "radius", required)
			cs.HeightMM = r.milli(c.Height, "collider", "height", required)
		case "box":
			cs.WestMM = r.milli(c.West, "collider", "west", required)
			cs.EastMM = r.milli(c.East, "collider", "east", required)
			cs.SouthMM = r.milli(c.South, "collider", "south", required)
			cs.NorthMM = r.milli(c.North, "collider", "north", required)
			cs.BottomMM = r.milli(c.Bottom, "collider", "bottom", required)
			cs.TopMM = r.milli(c.Top, "collider", "top", required)
		case "boxes":
			for i, b := range c.Boxes {
				what := fmt.Sprintf("collider box %d", i+1)
				cs.Boxes = append(cs.Boxes, sim.BoxSpec{
					WestMM:   r.milli(b.West, what, "west", required),
					EastMM:   r.milli(b.East, what, "east", required),
					SouthMM:  r.milli(b.South, what, "south", required),
					NorthMM:  r.milli(b.North, what, "north", required),
					BottomMM: r.milli(b.Bottom, what, "bottom", required),
					TopMM:    r.milli(b.Top, what, "top", required),
				})
			}
		}
		ps.Collider = cs
	}
	if v := d.Visual; v != nil {
		ps.Visual = &sim.VisualSpec{Model: v.Model, Visible: v.Visible}
	}
	if m := d.Mover; m != nil {
		ps.Mover = &sim.MoverSpec{
			SpeedMM:         r.milli(m.Speed, "mover", "speed", required),
			AccelMM:         r.milli(m.Acceleration, "mover", "acceleration", required),
			DecelMM:         r.milli(m.Deceleration, "mover", "deceleration", required),
			AirControlMilli: r.milli(m.AirControl, "mover", "airControl", optional),
			TurnMilliDeg:    r.milli(m.TurnRate, "mover", "turnRate", optional),

			JumpHeightMM:     r.milli(m.JumpHeight, "mover", "jumpHeight", optional),
			JumpSpreadMilli:  r.milli(m.JumpSpread, "mover", "jumpSpread", optional),
			JumpTiltMilliDeg: r.milli(m.JumpTilt, "mover", "jumpTilt", optional),
			AirAimMilliDeg:   r.milli(m.AirAim, "mover", "airAim", optional),
			JumpBufferMilli:  r.milli(m.JumpBuffer, "mover", "jumpBuffer", optional),

			Landing:          m.Landing,
			LandingTimeMilli: r.milli(m.LandingTime, "mover", "landingTime", optional),
			LandingGripMilli: r.milli(m.LandingGrip, "mover", "landingGrip", optional),
			BraceDecelMM:     r.milli(m.BraceDecel, "mover", "braceDecel", optional),
		}
	}
	return ps, r.err
}

// Whether a number may be missing (then it is 0) or not.
const (
	required = false
	optional = true
)

// reader reads design numbers and keeps the first problem, so that a whole
// document reads as a list of fields rather than a ladder of ifs. Its zero
// value is ready; once it has failed, it reads everything as 0.
type reader struct{ err error }

// milli reads field of part (for the error message) as whole thousandths.
func (r *reader) milli(n json.Number, part, field string, mayBeMissing bool) int64 {
	if r.err != nil {
		return 0
	}
	if n == "" {
		if !mayBeMissing {
			r.err = fmt.Errorf("%s: %s is missing", part, field)
		}
		return 0
	}
	v, ok := parseMilli(string(n))
	if !ok {
		r.err = fmt.Errorf("%s: %s is %s; want a number with at most 3 decimals", part, field, n)
	}
	return v
}

// parseMilli reads a decimal number with at most three decimals as whole
// thousandths, exactly: "1.5" -> 1500, "-0.288" -> -288, "60" -> 60000. It
// refuses anything else: exponents, a fourth decimal, more than 12 digits
// before the point (a trillion metres is far past every limit, and keeps the
// result well inside an int64).
func parseMilli(s string) (int64, bool) {
	negative := strings.HasPrefix(s, "-")
	whole, fraction, dot := strings.Cut(strings.TrimPrefix(s, "-"), ".")
	if whole == "" || len(whole) > 12 || !digits(whole) || (dot && (fraction == "" || len(fraction) > 3 || !digits(fraction))) {
		return 0, false
	}
	v, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, false
	}
	for i := range 3 {
		v *= 10
		if i < len(fraction) {
			v += int64(fraction[i] - '0')
		}
	}
	if negative {
		v = -v
	}
	return v, true
}

// digits reports whether s is only the digits 0 to 9.
func digits(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
