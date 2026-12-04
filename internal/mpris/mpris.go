package mpris

import (
	"fmt"
	"sync"

	"github.com/gijogadds/Youtube-Music-Linux/internal/config"
	"github.com/gijogadds/Youtube-Music-Linux/internal/state"
	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	busName    = "org.mpris.MediaPlayer2.youtubemusic"
	objectPath = dbus.ObjectPath("/org/mpris/MediaPlayer2")
	ifaceRoot  = "org.mpris.MediaPlayer2"
	ifacePlay  = "org.mpris.MediaPlayer2.Player"
)

// Handlers maps MPRIS2 desktop commands back to the application.
type Handlers struct {
	Raise       func()
	Quit        func()
	Play        func()
	Pause       func()
	PlayPause   func()
	Next        func()
	Previous    func()
	Stop        func()
	Seek        func(offsetSec float64)
	SetPosition func(posSec float64)
	SetVolume   func(vol float64)
}

// Server exposes the MPRIS2 D-Bus interface for GNOME media controls and media keys.
type Server struct {
	mu       sync.Mutex
	conn     *dbus.Conn
	props    *prop.Properties
	handlers Handlers
	track    state.TrackState
	trackSeq uint64
}

// Start registers the MPRIS2 service on the session bus.
func Start(h Handlers) (*Server, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}

	s := &Server{
		conn:     conn,
		handlers: h,
	}

	// Export all D-Bus interfaces, properties, and introspection BEFORE requesting
	// the well-known bus name. Otherwise daemons like BlueZ mpris-proxy and
	// gsd-media-keys immediately query Properties.GetAll on NameOwnerChanged and
	// fail with "Object does not implement org.freedesktop.DBus.Properties".
	if err := conn.Export(&rootMethods{s: s}, objectPath, ifaceRoot); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err := conn.Export(&playerMethods{s: s}, objectPath, ifacePlay); err != nil {
		_ = conn.Close()
		return nil, err
	}

	propsSpec := prop.Map{
		ifaceRoot: {
			"CanQuit":             {Value: true, Writable: false, Emit: prop.EmitTrue},
			"CanRaise":            {Value: true, Writable: false, Emit: prop.EmitTrue},
			"HasTrackList":        {Value: false, Writable: false, Emit: prop.EmitTrue},
			"Identity":            {Value: config.AppName, Writable: false, Emit: prop.EmitTrue},
			"DesktopEntry":        {Value: config.AppID, Writable: false, Emit: prop.EmitTrue},
			"SupportedUriSchemes": {Value: []string{"https", "http"}, Writable: false, Emit: prop.EmitTrue},
			"SupportedMimeTypes":  {Value: []string{"audio/mpeg", "audio/ogg", "audio/webm"}, Writable: false, Emit: prop.EmitTrue},
		},
		ifacePlay: {
			"PlaybackStatus": {Value: "Stopped", Writable: false, Emit: prop.EmitTrue},
			"LoopStatus":     {Value: "None", Writable: false, Emit: prop.EmitTrue},
			"Rate":           {Value: 1.0, Writable: false, Emit: prop.EmitTrue},
			"Shuffle":        {Value: false, Writable: false, Emit: prop.EmitTrue},
			"Metadata":       {Value: buildMetadata(state.TrackState{}, 0), Writable: false, Emit: prop.EmitTrue},
			"Volume": {
				Value:    1.0,
				Writable: true,
				Emit:     prop.EmitTrue,
				Callback: func(c *prop.Change) *dbus.Error {
					if v, ok := c.Value.(float64); ok && s.handlers.SetVolume != nil {
						s.handlers.SetVolume(v)
					}
					return nil
				},
			},
			"Position":      {Value: int64(0), Writable: false, Emit: prop.EmitFalse},
			"MinimumRate":   {Value: 1.0, Writable: false, Emit: prop.EmitTrue},
			"MaximumRate":   {Value: 1.0, Writable: false, Emit: prop.EmitTrue},
			"CanGoNext":     {Value: true, Writable: false, Emit: prop.EmitTrue},
			"CanGoPrevious": {Value: true, Writable: false, Emit: prop.EmitTrue},
			"CanPlay":       {Value: true, Writable: false, Emit: prop.EmitTrue},
			"CanPause":      {Value: true, Writable: false, Emit: prop.EmitTrue},
			"CanSeek":       {Value: true, Writable: false, Emit: prop.EmitTrue},
			"CanControl":    {Value: true, Writable: false, Emit: prop.EmitTrue},
		},
	}

	p, err := prop.Export(conn, objectPath, propsSpec)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	s.props = p

	node := &introspect.Node{
		Name: string(objectPath),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			{
				Name:       ifaceRoot,
				Methods:    introspect.Methods(&rootMethods{s: s}),
				Properties: p.Introspection(ifaceRoot),
			},
			{
				Name:       ifacePlay,
				Methods:    introspect.Methods(&playerMethods{s: s}),
				Properties: p.Introspection(ifacePlay),
				Signals: []introspect.Signal{
					{
						Name: "Seeked",
						Args: []introspect.Arg{{Name: "Position", Type: "x"}},
					},
				},
			},
		},
	}
	if err := conn.Export(introspect.NewIntrospectable(node), objectPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		_ = conn.Close()
		return nil, err
	}

	reply, err := conn.RequestName(busName, dbus.NameFlagReplaceExisting)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if reply != dbus.RequestNameReplyPrimaryOwner && reply != dbus.RequestNameReplyAlreadyOwner {
		_ = conn.Close()
		return nil, fmt.Errorf("mpris: bus name %s already owned", busName)
	}

	return s, nil
}

// Update refreshes MPRIS2 playback metadata, status, position, and volume.
func (s *Server) Update(t state.TrackState) {
	if s == nil {
		return
	}
	s.mu.Lock()
	props := s.props
	if s.conn == nil || props == nil {
		s.mu.Unlock()
		return
	}
	prev := s.track
	s.track = t
	metaChanged := t.Title != prev.Title || t.Artist != prev.Artist || t.Album != prev.Album ||
		t.ArtworkURL != prev.ArtworkURL || int64(t.DurationSec) != int64(prev.DurationSec)
	if t.Title != prev.Title || t.Artist != prev.Artist {
		s.trackSeq++
	}
	seq := s.trackSeq
	s.mu.Unlock()

	status := "Stopped"
	if t.Title != "" {
		if t.Playing {
			status = "Playing"
		} else {
			status = "Paused"
		}
	}

	prevStatus := "Stopped"
	if prev.Title != "" {
		if prev.Playing {
			prevStatus = "Playing"
		} else {
			prevStatus = "Paused"
		}
	}

	if status != prevStatus {
		props.SetMust(ifacePlay, "PlaybackStatus", status)
	}

	if metaChanged {
		props.SetMust(ifacePlay, "Metadata", buildMetadata(t, seq))
	}

	if t.Volume >= 0 && t.Volume <= 1 && t.Volume != prev.Volume {
		props.SetMust(ifacePlay, "Volume", t.Volume)
	}

	posUS := int64(t.PositionSec * 1_000_000)
	props.SetMust(ifacePlay, "Position", posUS)
}

// Close releases the D-Bus connection.
func (s *Server) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	conn := s.conn
	s.conn = nil
	s.props = nil
	s.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
}

func buildMetadata(t state.TrackState, seq uint64) map[string]dbus.Variant {
	trackID := dbus.ObjectPath(fmt.Sprintf("/org/mpris/MediaPlayer2/youtubemusic/track/%d", seq))
	m := map[string]dbus.Variant{
		"mpris:trackid": dbus.MakeVariant(trackID),
	}
	if t.Title != "" {
		m["xesam:title"] = dbus.MakeVariant(t.Title)
	}
	if t.Artist != "" {
		m["xesam:artist"] = dbus.MakeVariant([]string{t.Artist})
	}
	if t.Album != "" {
		m["xesam:album"] = dbus.MakeVariant(t.Album)
	}
	if t.ArtworkURL != "" {
		m["mpris:artUrl"] = dbus.MakeVariant(t.ArtworkURL)
	}
	if t.DurationSec > 0 {
		m["mpris:length"] = dbus.MakeVariant(int64(t.DurationSec * 1_000_000))
	}
	if t.URL != "" {
		m["xesam:url"] = dbus.MakeVariant(t.URL)
	}
	return m
}

type rootMethods struct {
	s *Server
}

func (r *rootMethods) Raise() *dbus.Error {
	if r.s.handlers.Raise != nil {
		r.s.handlers.Raise()
	}
	return nil
}

func (r *rootMethods) Quit() *dbus.Error {
	if r.s.handlers.Quit != nil {
		r.s.handlers.Quit()
	}
	return nil
}

type playerMethods struct {
	s *Server
}

func (p *playerMethods) Next() *dbus.Error {
	if p.s.handlers.Next != nil {
		p.s.handlers.Next()
	}
	return nil
}

func (p *playerMethods) Previous() *dbus.Error {
	if p.s.handlers.Previous != nil {
		p.s.handlers.Previous()
	}
	return nil
}

func (p *playerMethods) Pause() *dbus.Error {
	if p.s.handlers.Pause != nil {
		p.s.handlers.Pause()
	}
	return nil
}

func (p *playerMethods) PlayPause() *dbus.Error {
	if p.s.handlers.PlayPause != nil {
		p.s.handlers.PlayPause()
	}
	return nil
}

func (p *playerMethods) Stop() *dbus.Error {
	if p.s.handlers.Stop != nil {
		p.s.handlers.Stop()
	}
	return nil
}

func (p *playerMethods) Play() *dbus.Error {
	if p.s.handlers.Play != nil {
		p.s.handlers.Play()
	}
	return nil
}

func (p *playerMethods) Seek(offset int64) *dbus.Error {
	if p.s.handlers.Seek != nil {
		p.s.handlers.Seek(float64(offset) / 1_000_000.0)
	}
	p.s.mu.Lock()
	conn := p.s.conn
	newPosUS := int64(p.s.track.PositionSec*1_000_000) + offset
	if newPosUS < 0 {
		newPosUS = 0
	}
	p.s.mu.Unlock()
	if conn != nil {
		_ = conn.Emit(objectPath, ifacePlay+".Seeked", newPosUS)
	}
	return nil
}

func (p *playerMethods) SetPosition(trackID dbus.ObjectPath, position int64) *dbus.Error {
	_ = trackID
	if position < 0 {
		position = 0
	}
	if p.s.handlers.SetPosition != nil {
		p.s.handlers.SetPosition(float64(position) / 1_000_000.0)
	}
	p.s.mu.Lock()
	conn := p.s.conn
	p.s.mu.Unlock()
	if conn != nil {
		_ = conn.Emit(objectPath, ifacePlay+".Seeked", position)
	}
	return nil
}

func (p *playerMethods) OpenUri(uri string) *dbus.Error {
	_ = uri
	return nil
}
