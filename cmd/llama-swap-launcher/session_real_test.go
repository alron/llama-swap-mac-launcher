package main

import (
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

// The Sign-In tab's settings against a real llama-swap (v285 on; TODO item
// 97), in the files and environment the app gives it: a browser's sign-in
// lasts the idle time set, outlasts a restart with the secret, and doesn't
// without it; and one set differently in the user's own config is refused.
func TestManagedUISessionReal(t *testing.T) {
	bin := os.Getenv("LLAMA_SWAP_BIN")
	if bin == "" {
		t.Skip("set LLAMA_SWAP_BIN to run against a real llama-swap")
	}
	v, _ := supervisor.BinaryVersion(bin)
	n := supervisor.VersionNumber(v)
	if n < health.UISessionVersion {
		t.Skipf("llama-swap %s has no ui.session", v)
	}
	dir := t.TempDir()
	config := filepath.Join(dir, "config.yaml")
	os.WriteFile(config, []byte("models:\n  m:\n    cmd: /bin/sleep 600 ${PORT}\n"), 0o600)
	managed := filepath.Join(dir, "llama-swap.d")
	os.Mkdir(managed, 0o700)
	authPath := filepath.Join(dir, "auth.yaml")
	values := map[string]string{"LLSL_APP": "sk-app", prefs.SessionSecretVariable: "G/G0uEaalcyRKHtt5RumWO5DOt+BU7Z2Kq9cX0mJ4tE="}

	// write puts p's files where the app would, and returns llama-swap's
	// environment.
	write := func(p prefs.Prefs) []string {
		t.Helper()
		if err := p.Validate(); err != nil {
			t.Fatal(err)
		}
		mode := keyModeFor(p, n)
		if mode != keysEnv {
			data, err := authFileData(p, values, mode, n)
			if err != nil {
				t.Fatal(err)
			}
			os.WriteFile(authPath, data, 0o600)
		}
		for name, data := range managedFiles(p, mode, authPath) {
			os.WriteFile(filepath.Join(managed, name), data, 0o600)
		}
		env := os.Environ()
		for k, val := range llamaSwapSecrets(p, values, mode) {
			env = append(env, k+"="+val)
		}
		return env
	}
	p := prefs.Prefs{
		ConfigDirMode: prefs.ConfigDirManaged,
		ManageAPIKeys: true,
		APIKeys:       []string{"APP"},
		UISession:     prefs.UISession{TTLMinutes: seconds(15), KeepSignedIn: true},
	}
	env := write(p)
	if b, _ := os.ReadFile(filepath.Join(managed, "ui.yaml")); !strings.Contains(string(b), "secret:") || strings.Contains(string(b), "G/G0") {
		t.Errorf("ui.yaml should name the secret's variable, not hold it:\n%s", b)
	}

	validate := func(cfg string, env []string) (string, error) {
		cmd := exec.Command(bin, "-config", cfg, "-config-dir", managed, "-validate")
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := validate(config, env); err != nil {
		t.Fatalf("the managed files don't validate: %v\n%s", err, out)
	}
	// A lifetime set differently in the user's own config.
	clash := filepath.Join(dir, "clash.yaml")
	os.WriteFile(clash, []byte("ui:\n  session:\n    ttl: 1h\nmodels:\n  m:\n    cmd: /bin/sleep 600 ${PORT}\n"), 0o600)
	if out, err := validate(clash, env); err == nil || !strings.Contains(out, "ui.session.ttl") {
		t.Errorf("a clash with the user's ttl: got %v\n%s", err, out)
	}

	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	l.Close()
	base := "http://" + addr
	start := func(env []string) func() {
		t.Helper()
		swap := exec.Command(bin, "-config", config, "-config-dir", managed, "-listen", addr)
		swap.Env = env
		if err := swap.Start(); err != nil {
			t.Fatal(err)
		}
		stop := func() {
			// Connections dialed and never used would hold llama-swap's
			// shutdown for 5 seconds.
			http.DefaultClient.CloseIdleConnections()
			swap.Process.Signal(syscall.SIGTERM)
			swap.Wait()
		}
		t.Cleanup(stop)
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
			if resp, err := http.Get(base + "/health"); err == nil {
				resp.Body.Close()
				return stop
			}
		}
		t.Fatal("llama-swap didn't start")
		return nil
	}
	// session asks /api/ui/session as llama-swap's own pages do: a sign-in
	// with the key (POST), or a probe with the cookie (GET).
	session := func(method string, key string, cookie *http.Cookie) *http.Response {
		t.Helper()
		req, _ := http.NewRequest(method, base+"/api/ui/session", nil)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp
	}
	signedIn := func(cookie *http.Cookie) bool {
		return session(http.MethodGet, "", cookie).Header.Get("X-Llama-Swap-Session") == "1"
	}

	stop := start(env)
	resp := session(http.MethodPost, "sk-app", nil)
	var cookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == "llama-swap-ui-session" {
			cookie = c
		}
	}
	if resp.StatusCode != http.StatusNoContent || cookie == nil {
		t.Fatalf("signing in: HTTP %d, cookies %v", resp.StatusCode, resp.Cookies())
	}
	// 15 minutes unused, as set; llama-swap's default would be 7 days.
	if cookie.MaxAge < 14*60 || cookie.MaxAge > 15*60 {
		t.Errorf("the cookie lasts %d seconds, want 15 minutes", cookie.MaxAge)
	}
	if !signedIn(cookie) {
		t.Fatal("not signed in after signing in")
	}

	// Restarted with the secret: still signed in.
	stop()
	stop = start(env)
	if !signedIn(cookie) {
		t.Error("signed out by a restart, with the secret")
	}

	// Without it, as llama-swap's default: a restart signs browsers out.
	stop()
	p.UISession.KeepSignedIn = false
	env = write(p)
	start(env)
	if signedIn(cookie) {
		t.Error("still signed in after a restart without the secret")
	}
}
