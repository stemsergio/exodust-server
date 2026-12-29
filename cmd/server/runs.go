package main

// The runs players play (plan step 21's game-server half, written on
// 2026-12-28 as part 1 of plan step 22, ../../GAMEPLAY.md; the same day Sergio
// said accounts don't own characters: they have runs, each a playthrough with
// its own party, gold and progress). A player's token names the run it plays
// ("run") and the play session the token opened for it ("session"); this
// server reads the run's sheet from exodustWeb, with the key both share, as it
// reads maps:
//
//	GET {EXODUST_WEB_URL}/internal/runs/{id}
//	X-Game-Server-Key: {GAME_SERVER_API_KEY}
//
// exodustWeb (InternalRunsController, RunService.SheetAsync) answers:
//
//	200 {"id":12,"account":"<the token's sub>","session":"<its current play session>",
//	     "state":{...savedState...},"startingMap":5,"gold":120,"bankGold":40,
//	     "party":[{"id":31,"prefab":"character","hiddenLevel":63,"powerFactor":1.052,
//	               "powers":["attack","exude-fuel","sparks"],"order":0}]}
//	    "state" is where it was saved (null: never), "startingMap" where a run
//	    never saved starts (null: the realm's open world); "party" in order,
//	    the first the character its player controls.
//	404 when there is no such run.

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"exodust/server/physics"
	"exodust/server/sim"
)

// runSheet is a run as exodustWeb's sheet gives it. Powers and the hidden
// level wait for the effects core (plan step 22, part 6); the gold, for part 7.
type runSheet struct {
	ID          int64           `json:"id"`
	Account     string          `json:"account"`
	Session     *string         `json:"session"`
	State       json.RawMessage `json:"state"`
	StartingMap *int64          `json:"startingMap"`
	Gold        int64           `json:"gold"`
	BankGold    int64           `json:"bankGold"`
	WarTokens   int64           `json:"warTokens"` // since 2026-12-28: a currency of the run's own
	Faction     uint8           `json:"faction"`   // since 2026-12-28, prepared: 0 none (factions come later)
	Party       []partyMember   `json:"party"`
	Bag         []itemFact      `json:"bag"` // its bag's stacks
}

// partyMember is one character of a run's party.
type partyMember struct {
	ID          int64    `json:"id"`
	Prefab      string   `json:"prefab"`
	HiddenLevel int      `json:"hiddenLevel"`
	Powers      []string `json:"powers"`
	Order       int      `json:"order"`
}

// leader is the character its player controls: the first of its party ("":
// a run with no party plays the players' prefab).
func (sh runSheet) leader() string {
	if len(sh.Party) == 0 {
		return ""
	}
	return sh.Party[0].Prefab
}

// savedState is a run's state as it is saved (a "state" result, see saver.go)
// and as the sheet gives it back: where its party's leader is. Version 1; the
// bars and effects of parts 5 and 6 come as new fields. Items, gold and growth
// are never here: they are facts of their own, so no state can lose one.
type savedState struct {
	V       int    `json:"v"`
	Map     int64  `json:"map"`               // exodustWeb's id of its map; 0: none (the built-in Z)
	Placed  bool   `json:"placed"`            // X, Y, Z and Heading say where it stands; false: it arrives at Arrival, or the spawn points
	X       int64  `json:"x,omitempty"`       // mm, east
	Y       int64  `json:"y,omitempty"`       // mm, north
	Z       int64  `json:"z,omitempty"`       // mm, up
	Heading uint32 `json:"heading,omitempty"` // a compass heading, a full turn = 2^32
	Arrival string `json:"arrival,omitempty"` // a travel's arrival: an area of kind spawn in Map
}

// savedStateVersion is the version of savedState this server writes and reads.
const savedStateVersion = 1

// errRunGone: exodustWeb has no such run (deleted since the token was made).
var errRunGone = errors.New("exodustWeb has no such run")

// sheet asks exodustWeb for run id's sheet.
func (src mapSource) sheet(id int64) (runSheet, error) {
	if !src.configured() {
		return runSheet{}, errors.New("EXODUST_WEB_URL or GAME_SERVER_API_KEY is not set")
	}
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/internal/runs/%d", src.baseURL, id), nil)
	if err != nil {
		return runSheet{}, err
	}
	req.Header.Set("X-Game-Server-Key", src.key)
	resp, err := src.client.Do(req)
	if err != nil {
		return runSheet{}, fmt.Errorf("asking exodustWeb: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return runSheet{}, errRunGone
	default:
		return runSheet{}, fmt.Errorf("exodustWeb answered %s", resp.Status)
	}
	var sheet runSheet
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&sheet); err != nil {
		return runSheet{}, fmt.Errorf("reading the sheet: %w", err)
	}
	if sheet.ID != id {
		return runSheet{}, fmt.Errorf("asked for run %d, got %d", id, sheet.ID)
	}
	return sheet, nil
}

// saved returns the sheet's saved state, and false if it has none this
// server can read.
func (sh runSheet) saved() (savedState, bool) {
	if len(sh.State) == 0 || string(sh.State) == "null" {
		return savedState{}, false
	}
	var st savedState
	if err := json.Unmarshal(sh.State, &st); err != nil || st.V != savedStateVersion {
		return savedState{}, false
	}
	return st, true
}

// stateAt is the saved state of a Character standing at pos, facing
// heading, on map mapID.
func stateAt(mapID int64, pos physics.Vec3, heading physics.Angle) savedState {
	return savedState{
		V: savedStateVersion, Map: mapID, Placed: true,
		X: int64(millimetres(pos.X)), Y: int64(millimetres(pos.Y)), Z: int64(millimetres(pos.Z)),
		Heading: uint32(heading),
	}
}

// bagOf turns the sheet's bag and gold into what its Character carries in content c. Items c
// doesn't know (deleted since) are left out. A stack whose slot is taken, or past the bag's size,
// goes to the first free slot, in the order of slot and id, so the same bag always reads the same
// way and no stack hides behind another (final check, 2026-12-28); with no free slot it stays
// in exodustWeb, unread.
func (sh runSheet) bagOf(c *sim.Content) *sim.BagContents {
	bag := &sim.BagContents{Gold: sh.Gold, Bank: sh.BankGold, WarTokens: sh.WarTokens}
	stacks := slices.Clone(sh.Bag)
	slices.SortFunc(stacks, func(a, b itemFact) int {
		return cmp.Or(cmp.Compare(a.Slot, b.Slot), strings.Compare(a.ID, b.ID))
	})
	var moved []sim.Slot
	for _, it := range stacks {
		item, ok := c.ItemNamed(it.Item)
		id, okID := parseItemID(it.ID)
		if !ok || !okID || it.Count <= 0 {
			continue
		}
		stack := sim.Slot{Item: uint16(item + 1), Count: uint16(min(it.Count, 65535)), ID: id}
		if it.Slot >= 0 && it.Slot < sim.BagSlots && bag.Slots[it.Slot].Item == 0 {
			bag.Slots[it.Slot] = stack
		} else {
			moved = append(moved, stack)
		}
	}
	for _, stack := range moved {
		if k := slices.IndexFunc(bag.Slots[:], func(s sim.Slot) bool { return s.Item == 0 }); k >= 0 {
			bag.Slots[k] = stack
		}
	}
	return bag
}

// itemIDText writes an ItemID as 32 hex digits; parseItemID reads it back.
func itemIDText(id sim.ItemID) string { return fmt.Sprintf("%016x%016x", id.Hi, id.Lo) }

func parseItemID(text string) (sim.ItemID, bool) {
	if len(text) != 32 {
		return sim.ItemID{}, false
	}
	var id sim.ItemID
	if _, err := fmt.Sscanf(text, "%016x%016x", &id.Hi, &id.Lo); err != nil {
		return sim.ItemID{}, false
	}
	return id, true
}

// spawnOf turns a placed saved state back into where a Character appears.
func (st savedState) spawnOf() sim.Spawn {
	return sim.Spawn{
		Pos:     physics.Vec3{X: physics.FromMM(st.X), Y: physics.FromMM(st.Y), Z: physics.FromMM(st.Z)},
		Heading: physics.Angle(st.Heading),
	}
}
