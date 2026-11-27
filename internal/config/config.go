package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

const (
	AppID   = "youtube-music-linux"
	AppName = "YouTube Music"
	HomeURL = "https://music.youtube.com/"
	Version = "1.0.0"

	DefaultUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36"
)

// Config stores user preferences and window geometry.
type Config struct {
	Width              int     `json:"width"`
	Height             int     `json:"height"`
	CloseToTray        bool    `json:"close_to_tray"`
	StartMinimized     bool    `json:"start_minimized"`
	TrackNotifications bool    `json:"track_notifications"`
	AlwaysOnTop        bool    `json:"always_on_top"`
	AdBlock            bool    `json:"ad_block"`
	ZoomLevel          float64 `json:"zoom_level"`
	UserAgent          string  `json:"user_agent"`
	LastURL            string  `json:"last_url"`
}

// Manager handles thread-safe loading and saving of Config.
type Manager struct {
	mu   sync.RWMutex
	cfg  Config
	path string
}

// DefaultConfig returns sensible defaults for first launch.
func DefaultConfig() Config {
	return Config{
		Width:              1220,
		Height:             800,
		CloseToTray:        true,
		StartMinimized:     false,
		TrackNotifications: true,
		AlwaysOnTop:        false,
		AdBlock:            true,
		ZoomLevel:          1.0,
		UserAgent:          DefaultUserAgent,
		LastURL:            HomeURL,
	}
}

// ConfigDir returns ~/.config/youtube-music-linux.
func ConfigDir() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, AppID)
}

// DataDir returns ~/.local/share/youtube-music-linux (persistent cookies & localStorage).
func DataDir() string {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, AppID)
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", AppID)
}

// CacheDir returns ~/.cache/youtube-music-linux.
func CacheDir() string {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".cache")
	}
	return filepath.Join(base, AppID)
}

// Load reads config from disk or initializes defaults.
func Load() (*Manager, error) {
	dir := ConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	_ = os.MkdirAll(DataDir(), 0o700)
	_ = os.MkdirAll(CacheDir(), 0o755)

	m := &Manager{
		cfg:  DefaultConfig(),
		path: filepath.Join(dir, "config.json"),
	}

	raw, err := os.ReadFile(m.path)
	if err == nil {
		var loaded Config
		// Pre-populate defaults for fields that may not exist in older config files
		loaded.AdBlock = true
		if json.Unmarshal(raw, &loaded) == nil {
			if loaded.Width >= 400 {
				m.cfg.Width = loaded.Width
			}
			if loaded.Height >= 300 {
				m.cfg.Height = loaded.Height
			}
			m.cfg.CloseToTray = loaded.CloseToTray
			m.cfg.StartMinimized = loaded.StartMinimized
			m.cfg.TrackNotifications = loaded.TrackNotifications
			m.cfg.AlwaysOnTop = loaded.AlwaysOnTop
			m.cfg.AdBlock = loaded.AdBlock
			if loaded.ZoomLevel >= 0.5 && loaded.ZoomLevel <= 2.5 {
				m.cfg.ZoomLevel = loaded.ZoomLevel
			}
			if loaded.UserAgent != "" {
				m.cfg.UserAgent = loaded.UserAgent
			}
			if loaded.LastURL != "" {
				m.cfg.LastURL = loaded.LastURL
			}
		}
	} else {
		_ = m.Save()
	}

	return m, nil
}

// Get returns a snapshot copy of the current configuration.
func (m *Manager) Get() Config {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg
}

// Update mutates configuration atomically and persists it to disk.
func (m *Manager) Update(fn func(*Config)) error {
	m.mu.Lock()
	fn(&m.cfg)
	data, err := json.MarshalIndent(m.cfg, "", "  ")
	m.mu.Unlock()
	if err != nil {
		return err
	}
	return os.WriteFile(m.path, data, 0o644)
}

// Save writes the current configuration to disk.
func (m *Manager) Save() error {
	m.mu.RLock()
	data, err := json.MarshalIndent(m.cfg, "", "  ")
	m.mu.RUnlock()
	if err != nil {
		return err
	}
	return os.WriteFile(m.path, data, 0o644)
}

// AutostartPath returns the XDG autostart desktop file path.
func AutostartPath() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "autostart", AppID+".desktop")
}

// IsAutostartEnabled reports whether the app is configured to start on login.
func IsAutostartEnabled() bool {
	_, err := os.Stat(AutostartPath())
	return err == nil
}

// SetAutostart enables or disables launching minimized in the system tray on login.
func SetAutostart(enabled bool) error {
	p := AutostartPath()
	if !enabled {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	execPath, err := os.Executable()
	if err != nil || execPath == "" {
		execPath = AppID
	}
	content := "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=YouTube Music\n" +
		"Comment=YouTube Music Linux (System Tray)\n" +
		"Exec=" + execPath + " --minimized\n" +
		"Icon=" + AppID + "\n" +
		"Terminal=false\n" +
		"X-GNOME-Autostart-enabled=true\n"
	return os.WriteFile(p, []byte(content), 0o644)
}
