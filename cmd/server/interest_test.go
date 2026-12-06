package main

import (
	"slices"
	"testing"

	"exodust/server/physics"
	"exodust/server/protocol"
	"exodust/server/sim"
)

// Positions below are multiples of 125 mm: exact both in sim's fixed point
// and in a snapshot's millimetres.

// at is a visible entity at (x, y) mm, driven by player (0: nobody).
func at(id sim.EntityID, xMM, yMM int64, player sim.PlayerID) sim.EntityView {
	return sim.EntityView{
		ID:      id,
		Prefab:  1,
		Pos:     physics.Vec3{X: physics.FromMM(xMM), Y: physics.FromMM(yMM)},
		Heading: physics.HalfTurn,
		Player:  player,
	}
}

// snapshotFor builds the next snapshot of v for player 1 from views, and
// reads it back as a client would.
func snapshotFor(t *testing.T, v *tabView, views ...sim.EntityView) protocol.Snapshot {
	t.Helper()
	var w world
	w.build(views)
	data, err := v.next(&w, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	s, err := protocol.ReadSnapshot(data)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func ids(entered []protocol.Entity) []uint32 {
	var out []uint32
	for _, e := range entered {
		out = append(out, e.ID)
	}
	return out
}

const me, npc, chair = 1, 2, 3 // entity ids: player 1's Character, an NPC, a chair

func TestTheFirstSnapshotIsAKeyframeOfWhatIsNear(t *testing.T) {
	var v tabView
	s := snapshotFor(t, &v, at(me, 0, 0, 1), at(npc, 50_000, 0, 0), at(chair, 150_000, 0, 0))
	if !s.Keyframe || !slices.Equal(ids(s.Entered), []uint32{me, npc}) || len(s.Changed)+len(s.Left) != 0 {
		t.Fatalf("got %+v, want a keyframe with me and the NPC 50 m away, not the chair 150 m away", s)
	}
}

func TestOnlyChangesFollow(t *testing.T) {
	var v tabView
	snapshotFor(t, &v, at(me, 0, 0, 1), at(npc, 50_000, 0, 0))
	s := snapshotFor(t, &v, at(me, 0, 0, 1), at(npc, 50_125, 0, 0))
	want := protocol.Change{ID: npc, Fields: protocol.ChangedXY, X: 50_125, Y: 0}
	if s.Keyframe || len(s.Entered) != 0 || len(s.Left) != 0 || len(s.Changed) != 1 || s.Changed[0] != want {
		t.Fatalf("got %+v, want only the NPC's step east, %+v", s, want)
	}
	if s := snapshotFor(t, &v, at(me, 0, 0, 1), at(npc, 50_125, 0, 0)); len(s.Entered)+len(s.Changed)+len(s.Left) != 0 {
		t.Fatalf("nothing moved, but got %+v", s)
	}
}

func TestTheBorderDoesNotFlicker(t *testing.T) {
	var v tabView
	steps := []struct {
		xMM           int64
		entered, left bool
		changed       bool
		why           string
	}{
		{105_000, false, false, false, "105 m away and unseen: not yet in view (it comes in within 100 m)"},
		{95_000, true, false, false, "95 m away: comes into view"},
		{105_000, false, false, true, "105 m away and seen: stays in view (it leaves beyond 110 m)"},
		{111_000, false, true, false, "111 m away: leaves"},
	}
	for _, step := range steps {
		s := snapshotFor(t, &v, at(me, 0, 0, 1), at(npc, step.xMM, 0, 0))
		entered := slices.Contains(ids(s.Entered), npc)
		left := slices.Contains(s.Left, npc)
		changed := len(s.Changed) == 1 && s.Changed[0].ID == npc
		if entered != step.entered || left != step.left || changed != step.changed {
			t.Fatalf("%s: got %+v", step.why, s)
		}
	}
}

func TestADroppedSnapshotStartsOver(t *testing.T) {
	var v tabView
	snapshotFor(t, &v, at(me, 0, 0, 1), at(npc, 50_000, 0, 0))
	v.forget()
	s := snapshotFor(t, &v, at(me, 0, 0, 1), at(npc, 50_000, 0, 0))
	if !s.Keyframe || !slices.Equal(ids(s.Entered), []uint32{me, npc}) || len(s.Changed)+len(s.Left) != 0 {
		t.Fatalf("got %+v, want a keyframe with everything in view again", s)
	}
}

func TestWhatLeavesIsSorted(t *testing.T) {
	var v tabView
	snapshotFor(t, &v, at(me, 0, 0, 1), at(9, 1_000, 0, 0), at(5, 2_000, 0, 0), at(7, 3_000, 0, 0))
	s := snapshotFor(t, &v, at(me, 0, 0, 1)) // the three are gone
	if !slices.Equal(s.Left, []uint32{5, 7, 9}) {
		t.Fatalf("left %v, want [5 7 9]", s.Left)
	}
}

func TestTheViewKeepsItsPlaceWhileTheCharacterIsUnseen(t *testing.T) {
	var v tabView
	snapshotFor(t, &v, at(me, 50_000, 0, 1))
	// Its Character is gone from sight (made invisible, say): the view stays
	// centred 50 m east, so something at 140 m is 90 m away, in view.
	s := snapshotFor(t, &v, at(npc, 140_000, 0, 0))
	if !slices.Contains(ids(s.Entered), npc) {
		t.Fatalf("got %+v, want the NPC 90 m from where the Character was", s)
	}
}

func TestCellsBelowZero(t *testing.T) {
	cases := []struct{ mm, want int32 }{
		{0, 0}, {interestCellMM - 1, 0}, {interestCellMM, 1}, {-1, -1}, {-interestCellMM, -1}, {-interestCellMM - 1, -2},
	}
	for _, tc := range cases {
		if got := floorDiv(tc.mm, interestCellMM); got != tc.want {
			t.Errorf("%d mm: cell %d, want %d", tc.mm, got, tc.want)
		}
	}
}
