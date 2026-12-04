package state

import "testing"

func TestDisplayTitle(t *testing.T) {
	cases := []struct {
		name string
		in   TrackState
		want string
	}{
		{"empty", TrackState{}, "YouTube Music"},
		{"title only", TrackState{Title: "Song A"}, "Song A"},
		{"title and artist", TrackState{Title: "Song A", Artist: "Artist B"}, "Song A — Artist B"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.in.DisplayTitle(); got != tc.want {
				t.Fatalf("DisplayTitle() = %q, want %q", got, tc.want)
			}
		})
	}
}

