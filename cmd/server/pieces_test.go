package main

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"exodust/server/protocol"
)

// The map's pieces on their way from exodustWeb to the browsers
// (../../sim/pieces.go). Written by Claude on 2026-12-06.

// stoneBlockJSON is a prefab that can be a piece, as exodustWeb sends it: a
// 1 x 1 x 3 m block whose collision came from its model (one box).
const stoneBlockJSON = `{"name":"stone-block","revision":2,"document":{"schemaVersion":1,
	"body":{"mode":"static","gravity":false},
	"collider":{"shape":"boxes","boxes":[{"west":-0.5,"east":0.5,"south":-0.5,"north":0.5,"bottom":0,"top":3}],
	            "layer":"world","collidesWith":[],"friction":0,"restitution":0,"active":true,"zone":false},
	"visual":{"model":"stone-block","visible":true}}}`

func TestFetchAMapWithPieces(t *testing.T) {
	// One 5 m cell, x = -2.5..2.5 m: a block facing east in its west half,
	// and a hidden one (it still collides) in its east half.
	body := `{"id":1,"name":"X","revision":1,"map":{` + oneCellJSON + `,
		"pieces":[{"prefab":"stone-block","x":-1.5,"y":0,"z":0,"heading":90},
		          {"prefab":"stone-block","x":1.5,"y":0,"z":0,"heading":180,"overrides":{"visible":false}}]},
		"prefabs":[` + characterJSON + `,` + stoneBlockJSON + `]}`
	srv := fakeExodustWeb(t, http.StatusOK, "", body)
	m, _, err := newMapSource(srv.URL, testKey, 1).fetch("")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.content.Pieces) != 2 || len(m.content.Placed) != 0 {
		t.Fatalf("got %d pieces and %d entities, want 2 pieces and no entity", len(m.content.Pieces), len(m.content.Placed))
	}

	// The welcome lists the piece browsers draw, as [prefab, x, y, z, quarter
	// turns from north], and reads as a protocol.Welcome.
	msg, err := encodeWelcome(1, m)
	if err != nil {
		t.Fatal(err)
	}
	var w protocol.Welcome
	if err := json.Unmarshal(msg, &w); err != nil {
		t.Fatal(err)
	}
	if w.V != protocol.Version || w.Type != "welcome" || w.You != 1 || w.Map.Name != "X" ||
		w.Map.Bounds != [4]int32{-2500, 2500, -2500, 2500} || len(w.Map.Solids) != 1 || w.Map.Solids[0].Look != "ground" {
		t.Fatalf("got welcome %+v", w)
	}
	if want := [][5]int32{{2, -1500, 0, 0, 1}}; !reflect.DeepEqual(w.Map.Pieces, want) {
		t.Fatalf("got pieces %v, want %v", w.Map.Pieces, want)
	}
	if want := (protocol.Prefab{ID: 2, Name: "stone-block", Model: "stone-block"}); len(w.Prefabs) != 2 || w.Prefabs[1] != want {
		t.Fatalf("got prefabs %+v, want stone-block as id 2", w.Prefabs)
	}
	// The Character jumps: its aim in the air, 60° (2³² × 60 / 360, rounded
	// down), goes to the browsers for their cameras (plan step 12).
	if got := w.Prefabs[0].AirAim; got != 715_827_882 {
		t.Fatalf("the Character's aim in the air reads as %d, want 60° (715 827 882)", got)
	}
}

func TestTheBuiltInZHasNoPieces(t *testing.T) {
	msg, err := encodeWelcome(1, builtInMap())
	if err != nil {
		t.Fatal(err)
	}
	var w protocol.Welcome
	if err := json.Unmarshal(msg, &w); err != nil {
		t.Fatal(err)
	}
	if w.Map.Name != "Z" || w.Map.Pieces == nil || len(w.Map.Pieces) != 0 {
		t.Fatalf("got map %+v, want the Z with an empty list of pieces", w.Map)
	}
}
