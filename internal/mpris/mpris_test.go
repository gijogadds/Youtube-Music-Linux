package mpris

import (
	"testing"

	"github.com/gijogadds/Youtube-Music-Linux/internal/state"
	"github.com/godbus/dbus/v5"
)

func TestBuildMetadata(t *testing.T) {
	tr := state.TrackState{
		Title:       "Bohemian Rhapsody",
		Artist:      "Queen",
		Album:       "A Night at the Opera",
		ArtworkURL:  "https://i.ytimg.com/vi/fJ9rUzIMcZQ/hqdefault.jpg",
		URL:         "https://music.youtube.com/watch?v=fJ9rUzIMcZQ",
		DurationSec: 354,
	}
	meta := buildMetadata(tr, 7)

	if got := meta["mpris:trackid"].Value(); got != dbus.ObjectPath("/org/mpris/MediaPlayer2/youtubemusic/track/7") {
		t.Fatalf("trackid = %v", got)
	}
	if got := meta["xesam:title"].Value(); got != tr.Title {
		t.Fatalf("title = %v, want %q", got, tr.Title)
	}
	if got := meta["mpris:length"].Value(); got != int64(354_000_000) {
		t.Fatalf("length = %v, want 354000000", got)
	}
}

func TestNilServerSafety(t *testing.T) {
	var s *Server
	s.Update(state.TrackState{Title: "Safe"})
	s.Close()
}

