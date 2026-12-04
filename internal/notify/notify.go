package notify

import (
	"sync"

	"github.com/godbus/dbus/v5"
)

// Notifier sends desktop notifications via org.freedesktop.Notifications,
// replacing the previous track notification to keep the notification tray clean.
type Notifier struct {
	mu     sync.Mutex
	conn   *dbus.Conn
	lastID uint32
}

// New creates a Notifier using the user's session D-Bus.
func New() *Notifier {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return &Notifier{}
	}
	return &Notifier{conn: conn}
}

// Close closes any active track notification and the underlying D-Bus connection.
func (n *Notifier) Close() {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.conn != nil {
		n.closeLastLocked()
		_ = n.conn.Close()
		n.conn = nil
	}
}

func (n *Notifier) closeLastLocked() {
	if n.conn == nil || n.lastID == 0 {
		return
	}
	obj := n.conn.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications")
	_ = obj.Call("org.freedesktop.Notifications.CloseNotification", 0, n.lastID).Err
	n.lastID = 0
}

func (n *Notifier) isScreenLockedLocked() bool {
	if n.conn == nil {
		return false
	}
	// Check GNOME / Freedesktop ScreenSaver active state so we never pile up
	// redundant track-change notifications on the Ubuntu lock/login screen
	// (which already displays the native MPRIS2 media player widget).
	for _, svc := range []struct {
		dest, path, method string
	}{
		{"org.gnome.ScreenSaver", "/org/gnome/ScreenSaver", "org.gnome.ScreenSaver.GetActive"},
		{"org.freedesktop.ScreenSaver", "/org/freedesktop/ScreenSaver", "org.freedesktop.ScreenSaver.GetActive"},
	} {
		obj := n.conn.Object(svc.dest, dbus.ObjectPath(svc.path))
		var active bool
		if err := obj.Call(svc.method, 0).Store(&active); err == nil {
			return active
		}
	}
	return false
}

// ShowTrack displays a single transient, low-urgency notification for the currently playing track.
func (n *Notifier) ShowTrack(title, body string) {
	if title == "" {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.conn == nil {
		return
	}

	if n.isScreenLockedLocked() {
		n.closeLastLocked()
		return
	}

	obj := n.conn.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications")
	hints := map[string]dbus.Variant{
		"transient":      dbus.MakeVariant(true),
		"urgency":        dbus.MakeVariant(byte(0)), // Low urgency: silent, non-intrusive
		"suppress-sound": dbus.MakeVariant(true),
		"desktop-entry":  dbus.MakeVariant("youtube-music-linux"),
		"category":       dbus.MakeVariant("x-gnome.music"),
	}
	call := obj.Call(
		"org.freedesktop.Notifications.Notify",
		0,
		"YouTube Music",       // app_name
		n.lastID,              // replaces_id
		"youtube-music-linux", // app_icon
		title,                 // summary
		body,                  // body
		[]string{},            // actions
		hints,                 // hints
		int32(3500),           // expire_timeout (ms)
	)
	if call.Err == nil {
		var id uint32
		if err := call.Store(&id); err == nil {
			n.lastID = id
		}
	}
}
