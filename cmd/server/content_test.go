package main

import "testing"

func TestParseMilliIsExact(t *testing.T) {
	cases := []struct {
		text string
		want int64
	}{
		{"0", 0},
		{"60", 60_000},
		{"1.5", 1_500},
		{"0.251", 251},
		{"-0.288", -288},
		{"0.3", 300},    // 0.3 is no exact float; here it is exactly 300 thousandths
		{"2.50", 2_500}, // exodustWeb may keep a trailing zero
		{"720", 720_000},
		{"999999999999.999", 999_999_999_999_999},
	}
	for _, tc := range cases {
		if got, ok := parseMilli(tc.text); !ok || got != tc.want {
			t.Errorf("%q: got %d (%v), want %d", tc.text, got, ok, tc.want)
		}
	}
}

func TestParseMilliRefusesWhatIsNotExact(t *testing.T) {
	for _, bad := range []string{"", "-", ".5", "1.", "0.2515", "6e1", "+1", "1,5", "1.5.0", "- 1", "0x10", "1000000000000"} {
		if got, ok := parseMilli(bad); ok {
			t.Errorf("%q: got %d, want refused", bad, got)
		}
	}
}
