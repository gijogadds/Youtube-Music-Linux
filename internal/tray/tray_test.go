package tray

import (
	"testing"

	"github.com/gijogadds/Youtube-Music-Linux/internal/state"
)

func TestTruncateAndToggleHelpers(t *testing.T) {
	if got := truncate("curto", 10); got != "curto" {
		t.Fatalf("truncate short = %q", got)
	}
	if got := truncate("música muito longa com acentuação", 10); len([]rune(got)) != 10 {
		t.Fatalf("truncate rune len = %d (%q), want 10", len([]rune(got)), got)
	}
	if boolToToggle(true) != 1 || boolToToggle(false) != 0 {
		t.Fatalf("boolToToggle mismatch")
	}
}

func TestBuildRootLayoutAndNilSafety(t *testing.T) {
	var nilTray *Tray
	nilTray.Update(MenuState{})
	nilTray.Close()

	tr := &Tray{
		st: MenuState{
			Track:         state.TrackState{Title: "Track 1", Artist: "Artist 1", Playing: true},
			WindowVisible: true,
			AdBlock:       true,
		},
		revision: 3,
	}
	rev, root := tr.buildRootLayout()
	if rev != 3 {
		t.Fatalf("rev = %d, want 3", rev)
	}
	if root.ID != idRoot || len(root.Children) == 0 {
		t.Fatalf("unexpected root layout: %+v", root)
	}
}

