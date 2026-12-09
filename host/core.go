package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"
)

// childLog receives the core's stdout/stderr. It is never os.Stdout: that is
// the native-messaging channel. main() points it at the log file.
var childLog io.Writer = os.Stderr

// Core manages one sing-box child process.
type Core struct {
	mu   sync.Mutex
	cmd  *exec.Cmd
	done chan struct{}
	dir  string
}

// findCore locates the sing-box binary: $HY2_CORE, next to this executable,
// then $PATH.
func findCore() (string, error) {
	if p := os.Getenv("HY2_CORE"); p != "" {
		return p, nil
	}
	name := "sing-box"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if exe, err := os.Executable(); err == nil {
		cand := filepath.Join(filepath.Dir(exe), name)
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand, nil
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p, nil
	}
	return "", errors.New("sing-box binary not found (put it next to the host, in PATH, or set HY2_CORE)")
}

func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // no entropy: nothing sensible to do
	}
	return hex.EncodeToString(b)
}

// Start launches the core for the profile and waits until the local inbound
// accepts connections. It does not verify upstream connectivity (sing-box
// connects lazily). onExit is called if the core dies without Stop.
func (c *Core) Start(p Profile, onExit func(error)) (Listen, error) {
	c.Stop()

	bin, err := findCore()
	if err != nil {
		return Listen{}, err
	}
	port, err := freePort()
	if err != nil {
		return Listen{}, err
	}
	l := Listen{Host: "127.0.0.1", Port: port, Username: randHex(8), Password: randHex(16)}

	cfg, err := BuildConfig(p, l)
	if err != nil {
		return Listen{}, err
	}
	if lv := os.Getenv("HY2_CORE_LOG"); lv != "" { // e.g. "info" or "debug" while troubleshooting
		cfg["log"] = map[string]any{"level": lv}
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return Listen{}, err
	}
	dir, err := os.MkdirTemp("", "hy2host-")
	if err != nil {
		return Listen{}, err
	}
	cfgPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfgPath, data, 0o600); err != nil {
		os.RemoveAll(dir)
		return Listen{}, err
	}

	cmd := exec.Command(bin, "run", "-c", cfgPath)
	// stdout of this process is the native-messaging channel: the child must
	// never write to it.
	cmd.Stdout = childLog
	cmd.Stderr = childLog
	configureChild(cmd)
	if err := cmd.Start(); err != nil {
		os.RemoveAll(dir)
		return Listen{}, fmt.Errorf("start core: %w", err)
	}

	done := make(chan struct{})
	c.mu.Lock()
	c.cmd, c.done, c.dir = cmd, done, dir
	c.mu.Unlock()

	go func() {
		werr := cmd.Wait()
		close(done)
		c.mu.Lock()
		deliberate := c.cmd != cmd
		c.mu.Unlock()
		if !deliberate && onExit != nil {
			if werr == nil {
				werr = errors.New("core exited")
			}
			onExit(werr)
		}
	}()

	addr := net.JoinHostPort(l.Host, strconv.Itoa(l.Port))
	for i := 0; i < 50; i++ {
		select {
		case <-done:
			c.Stop()
			return Listen{}, errors.New("core exited during startup (check the profile and the core's stderr)")
		default:
		}
		if conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond); err == nil {
			conn.Close()
			return l, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	c.Stop()
	return Listen{}, errors.New("core did not open its local port in time")
}

// Stop terminates the core (if any) and removes its config.
func (c *Core) Stop() {
	c.mu.Lock()
	cmd, done, dir := c.cmd, c.done, c.dir
	c.cmd, c.done, c.dir = nil, nil, ""
	c.mu.Unlock()

	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
}

// Running reports whether a core process is currently supervised.
func (c *Core) Running() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cmd != nil
}
