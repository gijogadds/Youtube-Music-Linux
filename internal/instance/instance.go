package instance

import (
	"bufio"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Guard manages single-instance coordination over a Unix domain socket.
type Guard struct {
	sockPath string
	listener net.Listener
}

// Acquire tries to contact an existing instance. If one responds, it sends cmd
// and returns (nil, true, nil) so the caller can exit cleanly.
// Otherwise it starts listening and returns (guard, false, nil).
func Acquire(cacheDir, cmd string, onCommand func(string)) (*Guard, bool, error) {
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, false, err
	}
	sockPath := filepath.Join(cacheDir, "instance.sock")

	// Try connecting to an already running instance.
	if conn, err := net.DialTimeout("unix", sockPath, 350*time.Millisecond); err == nil {
		if cmd == "" {
			cmd = "SHOW"
		}
		_, _ = conn.Write([]byte(cmd + "\n"))
		_ = conn.Close()
		return nil, true, nil
	}

	// Remove stale socket if previous process crashed.
	_ = os.Remove(sockPath)

	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		return nil, false, err
	}
	_ = os.Chmod(sockPath, 0o600)

	g := &Guard{
		sockPath: sockPath,
		listener: ln,
	}

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_ = c.SetReadDeadline(time.Now().Add(1 * time.Second))
				line, err := bufio.NewReader(c).ReadString('\n')
				if err != nil {
					return
				}
				command := strings.TrimSpace(line)
				if command != "" && onCommand != nil {
					onCommand(command)
				}
			}(conn)
		}
	}()

	return g, false, nil
}

// Close shuts down the listener and removes the socket file.
func (g *Guard) Close() {
	if g == nil {
		return
	}
	if g.listener != nil {
		_ = g.listener.Close()
	}
	if g.sockPath != "" {
		_ = os.Remove(g.sockPath)
	}
}
