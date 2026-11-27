package instance

import (
	"testing"
	"time"
)

func TestSingleInstanceCoordination(t *testing.T) {
	dir := t.TempDir()
	gotCh := make(chan string, 1)

	guard, running, err := Acquire(dir, "SHOW", func(cmd string) {
		gotCh <- cmd
	})
	if err != nil {
		t.Fatalf("first Acquire failed: %v", err)
	}
	if running {
		t.Fatalf("expected first instance to become primary")
	}
	defer guard.Close()

	// Second instance should send PLAY_PAUSE and report alreadyRunning=true.
	guard2, running2, err := Acquire(dir, "PLAY_PAUSE", nil)
	if err != nil {
		t.Fatalf("second Acquire failed: %v", err)
	}
	if !running2 || guard2 != nil {
		t.Fatalf("expected second instance to detect running primary")
	}

	select {
	case cmd := <-gotCh:
		if cmd != "PLAY_PAUSE" {
			t.Fatalf("expected PLAY_PAUSE, got %q", cmd)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for forwarded command")
	}
}
