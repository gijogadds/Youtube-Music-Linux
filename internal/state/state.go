package state

// TrackState represents the current playback state reported by YouTube Music.
type TrackState struct {
	Title       string  `json:"title"`
	Artist      string  `json:"artist"`
	Album       string  `json:"album"`
	ArtworkURL  string  `json:"artwork"`
	URL         string  `json:"url"`
	WatchURL    string  `json:"watch_url"`
	Playing     bool    `json:"playing"`
	PositionSec float64 `json:"position"`
	DurationSec float64 `json:"duration"`
	Volume      float64 `json:"volume"`
}

// DisplayTitle returns a human-readable track label for window titles and menus.
func (t TrackState) DisplayTitle() string {
	if t.Title == "" {
		return "YouTube Music"
	}
	if t.Artist != "" {
		return t.Title + " — " + t.Artist
	}
	return t.Title
}
