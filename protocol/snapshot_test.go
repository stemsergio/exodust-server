package protocol

import (
	"errors"
	"reflect"
	"testing"
)

// sample uses every part of the format: a keyframe flag, entered entities
// with negative coordinates, changes with each combination of fields, and
// entities that left.
func sample() Snapshot {
	return Snapshot{
		Tick:     123456,
		Keyframe: true,
		Entered: []Entity{
			{ID: 1<<20 | 1, Prefab: 1, X: -3000, Y: 1500, Z: 0, Heading: 1 << 15, Player: 7, State: StateAirborne},
			{ID: 2, Prefab: 2, X: 500_000, Y: -500_000, Z: 992, Heading: 65535},
		},
		Changed: []Change{
			{ID: 3, Fields: ChangedXY, X: -1, Y: 2},
			{ID: 4, Fields: ChangedZ, Z: -10_000},
			{ID: 5, Fields: ChangedHeading, Heading: 1 << 14},
			{ID: 6, Fields: ChangedXY | ChangedZ | ChangedHeading, X: 1, Y: 2, Z: 3, Heading: 4},
			{ID: 7, Fields: ChangedState, State: StateAirborne},
			{ID: 10, Fields: ChangedXY | ChangedZ | ChangedHeading | ChangedState, X: 1, Y: 2, Z: 3, Heading: 4, State: StateNone},
		},
		Left: []uint32{8, 9},
	}
}

func encode(t *testing.T, s Snapshot) []byte {
	t.Helper()
	data, err := AppendSnapshot(nil, &s)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestASnapshotReadsBackAsWritten(t *testing.T) {
	want := sample()
	got, err := ReadSnapshot(encode(t, want))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got\n%+v\nwant\n%+v", got, want)
	}
}

func TestSizes(t *testing.T) {
	if n := len(encode(t, Snapshot{})); n != 13 {
		t.Errorf("an empty snapshot is %d bytes, want 13", n)
	}
	walk := Snapshot{Changed: []Change{{ID: 1, Fields: ChangedXY, X: 1, Y: 1}}}
	if n := len(encode(t, walk)); n != 13+13 {
		t.Errorf("one walking entity is %d bytes, want 26", n)
	}
	enter := Snapshot{Entered: []Entity{{ID: 1}}}
	if n := len(encode(t, enter)); n != 13+25 {
		t.Errorf("one entering entity is %d bytes, want 38", n)
	}
}

func TestChangesCarryOnlyTheirFields(t *testing.T) {
	// Values of fields not named are not written, so they read back as 0.
	s := Snapshot{Changed: []Change{{ID: 1, Fields: ChangedZ, X: 5, Y: 6, Z: 7, Heading: 8}}}
	got, err := ReadSnapshot(encode(t, s))
	if err != nil {
		t.Fatal(err)
	}
	if want := (Change{ID: 1, Fields: ChangedZ, Z: 7}); got.Changed[0] != want {
		t.Fatalf("got %+v, want %+v", got.Changed[0], want)
	}
}

func TestACutSnapshotIsAnError(t *testing.T) {
	data := encode(t, sample())
	for n := range len(data) {
		if _, err := ReadSnapshot(data[:n]); err == nil {
			t.Fatalf("the first %d of %d bytes read as a snapshot", n, len(data))
		}
	}
}

func TestBadSnapshotsAreErrors(t *testing.T) {
	good := encode(t, Snapshot{Changed: []Change{{ID: 1, Fields: ChangedXY}}})
	changed := func(at int, b byte) []byte {
		data := append([]byte(nil), good...)
		data[at] = b
		return data
	}
	cases := map[string][]byte{
		"another kind":    changed(0, 2),
		"an unknown flag": changed(6, 2),
		// The change's fields: after kind, version, tick, flags, two counts (11 bytes) and its id (4).
		"an unknown field": changed(15, ChangedXY|16),
		"a byte too many":  append(append([]byte(nil), good...), 0),
		"nothing at all":   nil,
		"a huge count":     {KindSnapshot, Version, 0, 0, 0, 0, 0, 0xff, 0xff},
	}
	for name, data := range cases {
		if _, err := ReadSnapshot(data); err == nil {
			t.Errorf("%s: read as a snapshot", name)
		}
	}
	if _, err := ReadSnapshot(changed(1, Version+1)); !errors.Is(err, ErrOtherVersion) {
		t.Errorf("another version: got %v, want ErrOtherVersion", err)
	}
}
