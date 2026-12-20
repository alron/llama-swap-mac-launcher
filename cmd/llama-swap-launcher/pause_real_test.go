package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/alron/llama-swap-mac-launcher/internal/health"
	"github.com/alron/llama-swap-mac-launcher/internal/prefs"
	"github.com/alron/llama-swap-mac-launcher/internal/supervisor"
)

// From v285 llama-swap keeps a pause in its store across its restarts, and
// the Tweaks settings still decide: a pause is kept with Keep inference
// paused when llama-swap restarts, and resumed without it, or when the app
// has just launched without keeping one.
func TestKeptPauseReal(t *testing.T) {
	bin := os.Getenv("LLAMA_SWAP_BIN")
	if bin == "" {
		t.Skip("set LLAMA_SWAP_BIN to run against a real llama-swap")
	}
	v, _ := supervisor.BinaryVersion(bin)
	if n := supervisor.VersionNumber(v); n < health.PauseKeptVersion {
		t.Skipf("llama-swap %s forgets a pause when it restarts", v)
	}
	off := false
	notKept := prefs.Defaults()
	notKept.KeepPausedOnRestart = &off
	for _, tt := range []struct {
		name   string
		p      prefs.Prefs
		wanted bool // paused before the restart, as the app saw it
		paused bool // afterwards
	}{
		{"kept", prefs.Defaults(), true, true},
		{"not kept", notKept, true, false},
		{"after a launch", prefs.Defaults(), false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			config := filepath.Join(dir, "config.yaml")
			os.WriteFile(config, []byte("store:\n  path: "+filepath.Join(dir, "store.sqlite")+
				"\nmodels:\n  m:\n    cmd: /bin/sleep 600 ${PORT}\n"), 0o600)
			l, _ := net.Listen("tcp", "127.0.0.1:0")
			addr := l.Addr().String()
			l.Close()
			base := "http://" + addr
			start := func() *exec.Cmd {
				t.Helper()
				swap := exec.Command(bin, "-config", config, "-listen", addr)
				if err := swap.Start(); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					swap.Process.Signal(syscall.SIGTERM)
					swap.Wait()
				})
				for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
					if resp, err := http.Get(base + "/health"); err == nil {
						resp.Body.Close()
						return swap
					}
				}
				t.Fatal("llama-swap didn't start")
				return nil
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			// Paused, then restarted: llama-swap comes back paused.
			swap := start()
			if err := health.New(base).Pause(ctx); err != nil {
				t.Fatal(err)
			}
			swap.Process.Signal(syscall.SIGTERM)
			swap.Wait()
			swap = start()
			if !pausedNow(t, base) {
				t.Fatal("llama-swap forgot its pause")
			}

			a := launch(t.TempDir(), tt.p)
			a.wantPause(tt.wanted)
			pid := swap.Process.Pid
			m := health.New(base)
			a.mu.Lock()
			a.mon, a.monPid = m, pid
			a.mu.Unlock()
			ran := make(chan struct{})
			go func() { m.Run(ctx); close(ran) }()
			defer func() { cancel(); <-ran }() // before llama-swap stops
			go func() {                        // watchHealth, without the menu
				for {
					select {
					case <-ctx.Done():
						return
					case <-m.Changed():
						if snap := m.Snapshot(); snap.CanPause {
							a.followPause(ctx, m, pid, snap.Paused)
						}
					}
				}
			}()
			a.settlePause(ctx, pid)
			if got := a.inferencePaused(m.Snapshot()); got != tt.paused {
				t.Errorf("the app says paused %v, want %v", got, tt.paused)
			}
			if got := pausedNow(t, base); got != tt.paused {
				t.Errorf("llama-swap says paused %v, want %v", got, tt.paused)
			}
			if got := paused(a); got != tt.paused {
				t.Errorf("pause wanted %v, want %v", got, tt.paused)
			}
		})
	}
}

// pausedNow is whether llama-swap at base says it's paused, in the first
// pauseChanged event of a stream of its own.
func pausedNow(t *testing.T, base string) bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		var ev struct{ Type, Data string }
		if json.Unmarshal([]byte(strings.TrimPrefix(sc.Text(), "data:")), &ev) != nil || ev.Type != "pauseChanged" {
			continue
		}
		var p struct{ Paused bool }
		json.Unmarshal([]byte(ev.Data), &p)
		return p.Paused
	}
	t.Fatal("no pauseChanged event")
	return false
}
