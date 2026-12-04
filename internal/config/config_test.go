package config

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestAtomicConfigPersistenceAndResumeFields(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("XDG_DATA_HOME", tmp)
	t.Setenv("XDG_CACHE_HOME", tmp)

	// Simulate a 0-byte corrupted config.json (e.g., after an abrupt reboot)
	cfgDir := filepath.Join(tmp, AppID)
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(cfgDir, "config.json")
	if err := os.WriteFile(cfgPath, []byte{}, 0o644); err != nil {
		t.Fatal(err)
	}

	mgr, err := Load()
	if err != nil {
		t.Fatalf("Load failed on 0-byte config: %v", err)
	}

	// Verify 0-byte file was repaired on disk
	info, err := os.Stat(cfgPath)
	if err != nil || info.Size() == 0 {
		t.Fatalf("expected repaired non-empty config.json, got err=%v size=%d", err, info.Size())
	}

	// Save playback resume state atomically
	const (
		wantURL   = "https://music.youtube.com/watch?v=abc123&list=RDAMVMabc123"
		wantTitle = "Test Track"
		wantPos   = 142.0
	)
	if err := mgr.Update(func(c *Config) {
		c.LastTrackURL = wantURL
		c.LastTrackTitle = wantTitle
		c.LastPosition = wantPos
		c.LastWasPlaying = true
	}); err != nil {
		t.Fatalf("Update failed: %v", err)
	}

	// Reload from disk and verify all resume fields persisted
	mgr2, err := Load()
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	got := mgr2.Get()
	if got.LastTrackURL != wantURL || got.LastTrackTitle != wantTitle || got.LastPosition != wantPos || !got.LastWasPlaying {
		t.Fatalf("resume state mismatch: got %+v", got)
	}

	// Stress test concurrent atomic updates to ensure config.json is never truncated/corrupted
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		pos := float64(i * 10)
		go func(p float64) {
			defer wg.Done()
			if err := mgr2.Update(func(c *Config) {
				c.LastPosition = p
			}); err != nil {
				t.Errorf("concurrent Update failed: %v", err)
			}
		}(pos)
	}
	wg.Wait()

	if _, err := Load(); err != nil {
		t.Fatalf("Load after concurrent updates failed: %v", err)
	}
}

