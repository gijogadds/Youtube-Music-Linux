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

// Close closes the underlying D-Bus connection.
func (n *Notifier) Close() {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.conn != nil {
		_ = n.conn.Close()
		n.conn = nil
	}
}

// ShowTrack displays a transient notification for the currently playing track.
func (n *Notifier) ShowTrack(title, body string) {
	if title == "" {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.conn == nil {
		return
	}

	obj := n.conn.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications")
	hints := map[string]dbus.Variant{
		"transient": dbus.MakeVariant(true),
		"category":  dbus.MakeVariant("x-gnome.music"),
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
