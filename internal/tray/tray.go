package tray

import (
	"fmt"
	"os"
	"sync"

	"github.com/gijogadds/Youtube-Music-Linux/internal/config"
	"github.com/gijogadds/Youtube-Music-Linux/internal/icon"
	"github.com/gijogadds/Youtube-Music-Linux/internal/state"
	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	sniPath      = dbus.ObjectPath("/StatusNotifierItem")
	menuPath     = dbus.ObjectPath("/MenuBar")
	sniInterface = "org.kde.StatusNotifierItem"
	menuIface    = "com.canonical.dbusmenu"
)

const (
	idRoot         int32 = 0
	idNowPlaying   int32 = 1
	idMiniPlayer   int32 = 2
	idSep1         int32 = 3
	idPlayPause    int32 = 4
	idNext         int32 = 5
	idPrev         int32 = 6
	idSep2         int32 = 7
	idToggleWindow int32 = 8
	idAdBlock      int32 = 9
	idAlwaysOnTop  int32 = 10
	idTrackNotify  int32 = 11
	idCloseToTray  int32 = 12
	idAutostart    int32 = 13
	idSep3         int32 = 14
	idQuit         int32 = 15
)

// Callbacks handles user interactions from the system tray icon and menu.
type Callbacks struct {
	OnToggleWindow      func()
	OnToggleMiniPlayer  func()
	OnPlayPause         func()
	OnNext              func()
	OnPrevious          func()
	OnToggleAdBlock     func()
	OnToggleAlwaysOnTop func()
	OnToggleTrackNotify func()
	OnToggleCloseToTray func()
	OnToggleAutostart   func()
	OnQuit              func()
}

// MenuState reflects dynamic menu labels, thumbnail bytes, and toggle states.
type MenuState struct {
	Track              state.TrackState
	ThumbBytes         []byte
	WindowVisible      bool
	MiniPlayerVisible  bool
	AdBlock            bool
	AlwaysOnTop        bool
	TrackNotifications bool
	CloseToTray        bool
	Autostart          bool
}

type iconPixmap struct {
	Width  int32
	Height int32
	Pixels []byte
}

type toolTip struct {
	IconName    string
	IconPixmap  []iconPixmap
	Title       string
	Description string
}

type menuLayout struct {
	ID       int32
	Props    map[string]dbus.Variant
	Children []dbus.Variant
}

type groupProps struct {
	ID    int32
	Props map[string]dbus.Variant
}

type menuEvent struct {
	ID        int32
	EventID   string
	Data      dbus.Variant
	Timestamp uint32
}

// Tray implements org.kde.StatusNotifierItem + com.canonical.dbusmenu over pure D-Bus.
type Tray struct {
	mu       sync.Mutex
	conn     *dbus.Conn
	busName  string
	sniProps *prop.Properties
	cb       Callbacks
	st       MenuState
	revision uint32
}

// Start registers the system tray icon with StatusNotifierWatcher (GNOME AppIndicator / KDE).
func Start(initial MenuState, cb Callbacks) (*Tray, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}

	busName := fmt.Sprintf("org.kde.StatusNotifierItem-%d-1", os.Getpid())

	t := &Tray{
		conn:     conn,
		busName:  busName,
		cb:       cb,
		st:       initial,
		revision: 1,
	}

	// Export all D-Bus objects, properties, and introspection BEFORE requesting
	// the bus name so watchers never see an unexported object.
	if err := conn.Export(&sniMethods{t: t}, sniPath, sniInterface); err != nil {
		_ = conn.Close()
		return nil, err
	}

	pix48 := icon.RenderARGB32(48)
	pix24 := icon.RenderARGB32(24)
	pixmaps := []iconPixmap{
		{Width: 48, Height: 48, Pixels: pix48},
		{Width: 24, Height: 24, Pixels: pix24},
	}

	sniSpec := prop.Map{
		sniInterface: {
			"Category":   {Value: "ApplicationStatus", Writable: false, Emit: prop.EmitTrue},
			"Id":         {Value: config.AppID, Writable: false, Emit: prop.EmitTrue},
			"Title":      {Value: config.AppName, Writable: false, Emit: prop.EmitTrue},
			"Status":     {Value: "Active", Writable: false, Emit: prop.EmitTrue},
			"WindowId":   {Value: uint32(0), Writable: false, Emit: prop.EmitTrue},
			"IconName":   {Value: "", Writable: false, Emit: prop.EmitTrue},
			"IconPixmap": {Value: pixmaps, Writable: false, Emit: prop.EmitTrue},
			"ToolTip": {
				Value: toolTip{
					Title:       config.AppName,
					Description: initial.Track.DisplayTitle(),
				},
				Writable: false,
				Emit:     prop.EmitTrue,
			},
			"ItemIsMenu": {Value: false, Writable: false, Emit: prop.EmitTrue},
			"Menu":       {Value: menuPath, Writable: false, Emit: prop.EmitTrue},
		},
	}

	sniProps, err := prop.Export(conn, sniPath, sniSpec)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	t.sniProps = sniProps

	sniNode := &introspect.Node{
		Name: string(sniPath),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			{
				Name:       sniInterface,
				Methods:    introspect.Methods(&sniMethods{t: t}),
				Properties: sniProps.Introspection(sniInterface),
				Signals: []introspect.Signal{
					{Name: "NewTitle"},
					{Name: "NewIcon"},
					{Name: "NewToolTip"},
					{Name: "NewStatus", Args: []introspect.Arg{{Name: "status", Type: "s"}}},
				},
			},
		},
	}
	_ = conn.Export(introspect.NewIntrospectable(sniNode), sniPath, "org.freedesktop.DBus.Introspectable")

	if err := conn.Export(&menuMethods{t: t}, menuPath, menuIface); err != nil {
		_ = conn.Close()
		return nil, err
	}

	menuSpec := prop.Map{
		menuIface: {
			"Version":       {Value: uint32(3), Writable: false, Emit: prop.EmitTrue},
			"TextDirection": {Value: "ltr", Writable: false, Emit: prop.EmitTrue},
			"Status":        {Value: "normal", Writable: false, Emit: prop.EmitTrue},
			"IconThemePath": {Value: []string{}, Writable: false, Emit: prop.EmitTrue},
		},
	}
	menuProps, err := prop.Export(conn, menuPath, menuSpec)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}

	menuNode := &introspect.Node{
		Name: string(menuPath),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			{
				Name:       menuIface,
				Methods:    introspect.Methods(&menuMethods{t: t}),
				Properties: menuProps.Introspection(menuIface),
				Signals: []introspect.Signal{
					{
						Name: "LayoutUpdated",
						Args: []introspect.Arg{
							{Name: "revision", Type: "u"},
							{Name: "parent", Type: "i"},
						},
					},
					{
						Name: "ItemsPropertiesUpdated",
						Args: []introspect.Arg{
							{Name: "updatedProps", Type: "a(ia{sv})"},
							{Name: "removedProps", Type: "a(ias)"},
						},
					},
				},
			},
		},
	}
	if err := conn.Export(introspect.NewIntrospectable(menuNode), menuPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		_ = conn.Close()
		return nil, err
	}

	if _, err := conn.RequestName(busName, dbus.NameFlagDoNotQueue); err != nil {
		_ = conn.Close()
		return nil, err
	}

	t.registerWithWatcher()
	return t, nil
}

func (t *Tray) registerWithWatcher() {
	watcher := t.conn.Object("org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher")
	_ = watcher.Call("org.kde.StatusNotifierWatcher.RegisterStatusNotifierItem", 0, t.busName).Err
}

// Update updates the tray tooltip and menu items, emitting LayoutUpdated.
func (t *Tray) Update(st MenuState) {
	if t == nil {
		return
	}
	t.mu.Lock()
	conn := t.conn
	sniProps := t.sniProps
	if conn == nil {
		t.mu.Unlock()
		return
	}
	t.st = st
	t.revision++
	rev := t.revision
	t.mu.Unlock()

	if sniProps != nil {
		desc := st.Track.DisplayTitle()
		if st.Track.Title != "" {
			if st.Track.Playing {
				desc = "▶ " + desc
			} else {
				desc = "⏸ " + desc
			}
		}
		sniProps.SetMust(sniInterface, "ToolTip", toolTip{
			Title:       config.AppName,
			Description: desc,
		})
		_ = conn.Emit(sniPath, sniInterface+".NewToolTip")
	}

	_ = conn.Emit(menuPath, menuIface+".LayoutUpdated", rev, int32(0))
}

// Close closes the tray D-Bus connection.
func (t *Tray) Close() {
	if t == nil {
		return
	}
	t.mu.Lock()
	conn := t.conn
	t.conn = nil
	t.sniProps = nil
	t.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
}

func (t *Tray) buildItems() map[int32]map[string]dbus.Variant {
	t.mu.Lock()
	st := t.st
	t.mu.Unlock()

	nowPlaying := "YouTube Music — Pronto"
	if st.Track.Title != "" {
		prefix := "⏸ "
		if st.Track.Playing {
			prefix = "▶ "
		}
		nowPlaying = prefix + truncate(st.Track.DisplayTitle(), 44)
	}

	nowPlayingProps := map[string]dbus.Variant{
		"label":   dbus.MakeVariant(nowPlaying),
		"enabled": dbus.MakeVariant(true),
		"visible": dbus.MakeVariant(true),
	}
	if len(st.ThumbBytes) > 0 {
		nowPlayingProps["icon-data"] = dbus.MakeVariant(st.ThumbBytes)
	}

	miniLabel := "Visualizar miniatura (Mini-player)"
	if st.MiniPlayerVisible {
		miniLabel = "Ocultar miniatura (Mini-player)"
	}

	playLabel := "Reproduzir"
	if st.Track.Playing {
		playLabel = "Pausar"
	}

	windowLabel := "Abrir janela completa"
	if st.WindowVisible {
		windowLabel = "Minimizar para a bandeja"
	}

	return map[int32]map[string]dbus.Variant{
		idRoot: {
			"children-display": dbus.MakeVariant("submenu"),
		},
		idNowPlaying: nowPlayingProps,
		idMiniPlayer: {
			"label":     dbus.MakeVariant(miniLabel),
			"icon-name": dbus.MakeVariant("video-display-symbolic"),
			"enabled":   dbus.MakeVariant(true),
			"visible":   dbus.MakeVariant(true),
		},
		idSep1: {
			"type":    dbus.MakeVariant("separator"),
			"visible": dbus.MakeVariant(true),
		},
		idPlayPause: {
			"label":   dbus.MakeVariant(playLabel),
			"enabled": dbus.MakeVariant(true),
			"visible": dbus.MakeVariant(true),
		},
		idNext: {
			"label":   dbus.MakeVariant("Próxima faixa"),
			"enabled": dbus.MakeVariant(true),
			"visible": dbus.MakeVariant(true),
		},
		idPrev: {
			"label":   dbus.MakeVariant("Faixa anterior"),
			"enabled": dbus.MakeVariant(true),
			"visible": dbus.MakeVariant(true),
		},
		idSep2: {
			"type":    dbus.MakeVariant("separator"),
			"visible": dbus.MakeVariant(true),
		},
		idToggleWindow: {
			"label":   dbus.MakeVariant(windowLabel),
			"enabled": dbus.MakeVariant(true),
			"visible": dbus.MakeVariant(true),
		},
		idAdBlock: {
			"label":        dbus.MakeVariant("Bloquear anúncios"),
			"toggle-type":  dbus.MakeVariant("checkmark"),
			"toggle-state": dbus.MakeVariant(boolToToggle(st.AdBlock)),
			"enabled":      dbus.MakeVariant(true),
			"visible":      dbus.MakeVariant(true),
		},
		idAlwaysOnTop: {
			"label":        dbus.MakeVariant("Sempre no topo"),
			"toggle-type":  dbus.MakeVariant("checkmark"),
			"toggle-state": dbus.MakeVariant(boolToToggle(st.AlwaysOnTop)),
			"enabled":      dbus.MakeVariant(true),
			"visible":      dbus.MakeVariant(true),
		},
		idTrackNotify: {
			"label":        dbus.MakeVariant("Notificar troca de música"),
			"toggle-type":  dbus.MakeVariant("checkmark"),
			"toggle-state": dbus.MakeVariant(boolToToggle(st.TrackNotifications)),
			"enabled":      dbus.MakeVariant(true),
			"visible":      dbus.MakeVariant(true),
		},
		idCloseToTray: {
			"label":        dbus.MakeVariant("Manter na bandeja ao fechar"),
			"toggle-type":  dbus.MakeVariant("checkmark"),
			"toggle-state": dbus.MakeVariant(boolToToggle(st.CloseToTray)),
			"enabled":      dbus.MakeVariant(true),
			"visible":      dbus.MakeVariant(true),
		},
		idAutostart: {
			"label":        dbus.MakeVariant("Iniciar com o sistema"),
			"toggle-type":  dbus.MakeVariant("checkmark"),
			"toggle-state": dbus.MakeVariant(boolToToggle(st.Autostart)),
			"enabled":      dbus.MakeVariant(true),
			"visible":      dbus.MakeVariant(true),
		},
		idSep3: {
			"type":    dbus.MakeVariant("separator"),
			"visible": dbus.MakeVariant(true),
		},
		idQuit: {
			"label":   dbus.MakeVariant("Sair do YouTube Music"),
			"enabled": dbus.MakeVariant(true),
			"visible": dbus.MakeVariant(true),
		},
	}
}

func (t *Tray) buildRootLayout() (uint32, menuLayout) {
	items := t.buildItems()
	order := []int32{
		idNowPlaying,
		idMiniPlayer,
		idSep1,
		idPlayPause,
		idNext,
		idPrev,
		idSep2,
		idToggleWindow,
		idAdBlock,
		idAlwaysOnTop,
		idTrackNotify,
		idCloseToTray,
		idAutostart,
		idSep3,
		idQuit,
	}

	children := make([]dbus.Variant, 0, len(order))
	for _, id := range order {
		children = append(children, dbus.MakeVariant(menuLayout{
			ID:       id,
			Props:    items[id],
			Children: []dbus.Variant{},
		}))
	}

	t.mu.Lock()
	rev := t.revision
	t.mu.Unlock()

	return rev, menuLayout{
		ID:       idRoot,
		Props:    items[idRoot],
		Children: children,
	}
}

func (t *Tray) handleClick(id int32) {
	switch id {
	case idNowPlaying, idMiniPlayer:
		if t.cb.OnToggleMiniPlayer != nil {
			t.cb.OnToggleMiniPlayer()
		}
	case idPlayPause:
		if t.cb.OnPlayPause != nil {
			t.cb.OnPlayPause()
		}
	case idNext:
		if t.cb.OnNext != nil {
			t.cb.OnNext()
		}
	case idPrev:
		if t.cb.OnPrevious != nil {
			t.cb.OnPrevious()
		}
	case idToggleWindow:
		if t.cb.OnToggleWindow != nil {
			t.cb.OnToggleWindow()
		}
	case idAdBlock:
		if t.cb.OnToggleAdBlock != nil {
			t.cb.OnToggleAdBlock()
		}
	case idAlwaysOnTop:
		if t.cb.OnToggleAlwaysOnTop != nil {
			t.cb.OnToggleAlwaysOnTop()
		}
	case idTrackNotify:
		if t.cb.OnToggleTrackNotify != nil {
			t.cb.OnToggleTrackNotify()
		}
	case idCloseToTray:
		if t.cb.OnToggleCloseToTray != nil {
			t.cb.OnToggleCloseToTray()
		}
	case idAutostart:
		if t.cb.OnToggleAutostart != nil {
			t.cb.OnToggleAutostart()
		}
	case idQuit:
		if t.cb.OnQuit != nil {
			t.cb.OnQuit()
		}
	}
}

type sniMethods struct {
	t *Tray
}

func (m *sniMethods) Activate(x, y int32) *dbus.Error {
	_, _ = x, y
	m.t.mu.Lock()
	vis := m.t.st.WindowVisible
	m.t.mu.Unlock()
	// When minimized to tray, clicking the tray icon previews the floating Mini-Player
	if !vis && m.t.cb.OnToggleMiniPlayer != nil {
		m.t.cb.OnToggleMiniPlayer()
		return nil
	}
	if m.t.cb.OnToggleWindow != nil {
		m.t.cb.OnToggleWindow()
	}
	return nil
}

func (m *sniMethods) SecondaryActivate(x, y int32) *dbus.Error {
	_, _ = x, y
	if m.t.cb.OnPlayPause != nil {
		m.t.cb.OnPlayPause()
	}
	return nil
}

func (m *sniMethods) ContextMenu(x, y int32) *dbus.Error {
	_, _ = x, y
	return nil
}

func (m *sniMethods) Scroll(delta int32, orientation string) *dbus.Error {
	_, _ = delta, orientation
	return nil
}

type menuMethods struct {
	t *Tray
}

func (m *menuMethods) GetLayout(parentID int32, recursionDepth int32, propertyNames []string) (uint32, menuLayout, *dbus.Error) {
	_, _ = recursionDepth, propertyNames
	rev, root := m.t.buildRootLayout()
	if parentID == idRoot {
		return rev, root, nil
	}
	items := m.t.buildItems()
	if props, ok := items[parentID]; ok {
		return rev, menuLayout{ID: parentID, Props: props, Children: []dbus.Variant{}}, nil
	}
	return rev, menuLayout{ID: parentID, Props: map[string]dbus.Variant{}, Children: []dbus.Variant{}}, nil
}

func (m *menuMethods) GetGroupProperties(ids []int32, propertyNames []string) ([]groupProps, *dbus.Error) {
	_ = propertyNames
	items := m.t.buildItems()
	out := make([]groupProps, 0, len(ids))
	for _, id := range ids {
		if props, ok := items[id]; ok {
			out = append(out, groupProps{ID: id, Props: props})
		}
	}
	return out, nil
}

func (m *menuMethods) GetProperty(id int32, name string) (dbus.Variant, *dbus.Error) {
	items := m.t.buildItems()
	if props, ok := items[id]; ok {
		if v, exists := props[name]; exists {
			return v, nil
		}
	}
	return dbus.MakeVariant(""), nil
}

func (m *menuMethods) Event(id int32, eventID string, data dbus.Variant, timestamp uint32) *dbus.Error {
	_, _ = data, timestamp
	if eventID == "clicked" {
		go m.t.handleClick(id)
	}
	return nil
}

func (m *menuMethods) EventGroup(events []menuEvent) ([]int32, *dbus.Error) {
	for _, ev := range events {
		if ev.EventID == "clicked" {
			id := ev.ID
			go m.t.handleClick(id)
		}
	}
	return []int32{}, nil
}

func (m *menuMethods) AboutToShow(id int32) (bool, *dbus.Error) {
	_ = id
	return false, nil
}

func (m *menuMethods) AboutToShowGroup(ids []int32) ([]int32, []int32, *dbus.Error) {
	_ = ids
	return []int32{}, []int32{}, nil
}

func boolToToggle(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

func truncate(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes-1]) + "…"
}
