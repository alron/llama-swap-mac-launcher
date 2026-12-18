package supervisor

import (
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestConfigDirReal checks the managed config folder against an actual
// llama-swap, skipped unless LLAMA_SWAP_BIN names the binary:
//
//	LLAMA_SWAP_BIN=/opt/homebrew/bin/llama-swap go test ./internal/supervisor -run ConfigDirReal -v
//
// llama-swap must skip a file that's only the note, validation in the
// folder's copy must catch an unset variable and name the real folder, and
// a llama-swap started with the folder must require the key it lists.
func TestConfigDirReal(t *testing.T) {
	bin := os.Getenv("LLAMA_SWAP_BIN")
	if bin == "" {
		t.Skip("set LLAMA_SWAP_BIN to run against a real llama-swap")
	}
	base := t.TempDir()
	config := filepath.Join(base, "config.yaml")
	os.WriteFile(config, []byte("models:\n  m:\n    cmd: /bin/sleep 600 ${PORT}\n"), 0o600)
	dir := filepath.Join(base, "llama-swap.d")
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	l.Close()
	note := "# Written by the app.\n"
	spec := func(file string, env ...string) Spec {
		return Spec{
			Binary:      bin,
			Args:        []string{"-config", config, "-listen", addr, "-config-dir", dir},
			Env:         append(os.Environ(), env...),
			Dir:         base,
			Listen:      addr,
			ConfigDir:   dir,
			ConfigFiles: map[string][]byte{"api-keys.yaml": []byte(note + file)},
		}
	}

	if err := Validate(spec("")); err != nil {
		t.Errorf("a file that's only the note: %v", err)
	}
	err := Validate(spec("apiKeys:\n  - \"${env.LLSL_UNSET}\"\n"))
	if !errors.Is(err, ErrInvalidConfig) || !strings.Contains(err.Error(), filepath.Join(dir, "api-keys.yaml")) ||
		!strings.Contains(err.Error(), "LLSL_UNSET") {
		t.Errorf("an unset variable: got %v, want it reported in %s", err, dir)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("validating touched the real folder: %v", err)
	}

	withKey := spec("apiKeys:\n  - \"${env.LLSL_TEST}\"\n", "LLSL_TEST=sk-test")
	if err := Validate(withKey); err != nil {
		t.Fatalf("a key that's set: %v", err)
	}
	s, _ := newTestSupervisor(t, Policy{})
	if err := s.Start(withKey); err != nil {
		t.Fatal(err)
	}
	get := func(key string) int {
		req, _ := http.NewRequest("GET", "http://"+addr+"/api/version", nil)
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	waitFor(t, "llama-swap to answer", func() bool { return get("sk-test") == 200 })
	if code := get(""); code != 401 {
		t.Errorf("without the key: got %d, want 401", code)
	}
	if info, err := os.Stat(filepath.Join(dir, "api-keys.yaml")); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the managed file: %v, %v", info, err)
	}
}

// TestUpdateConfigFilesReal updates the folder's files under an actual
// llama-swap watching its config (skipped unless LLAMA_SWAP_BIN is set):
// it reloads them, requiring the key it now lists, without a restart.
func TestUpdateConfigFilesReal(t *testing.T) {
	bin := os.Getenv("LLAMA_SWAP_BIN")
	if bin == "" {
		t.Skip("set LLAMA_SWAP_BIN to run against a real llama-swap")
	}
	base := t.TempDir()
	config := filepath.Join(base, "config.yaml")
	os.WriteFile(config, []byte("models:\n  m:\n    cmd: /bin/sleep 600 ${PORT}\n"), 0o600)
	dir := filepath.Join(base, "llama-swap.d")
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	l.Close()
	note := "# Written by the app.\n"
	spec := func(file string) Spec {
		return Spec{
			Binary:      bin,
			Args:        []string{"-config", config, "-listen", addr, "-config-dir", dir, "-watch-config"},
			Env:         append(os.Environ(), "LLSL_TEST=sk-test"),
			Dir:         base,
			Listen:      addr,
			ConfigDir:   dir,
			ConfigFiles: map[string][]byte{"api-keys.yaml": []byte(note + file)},
			WatchConfig: true,
		}
	}
	get := func() int {
		resp, err := http.Get("http://" + addr + "/api/version")
		if err != nil {
			return 0
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	s, _ := newTestSupervisor(t, Policy{})
	if err := s.Start(spec("")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "llama-swap to answer without a key", func() bool { return get() == 200 })
	pid := s.Status().Pid

	listed := spec("apiKeys:\n  - \"${env.LLSL_TEST}\"\n")
	if err := Validate(listed); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateConfigFiles(listed); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "llama-swap to reload and require the key", func() bool { return get() == 401 })
	if st := s.Status(); st.Pid != pid || st.State != Running {
		t.Errorf("llama-swap was restarted: %+v, pid was %d", st, pid)
	}
}

// TestValidateAuthFileReal checks the authFile the app stages for
// -validate against an actual llama-swap (LLAMA_SWAP_BIN): from llama-swap's
// pull request #1453 (v285) its -validate reads the file, so a broken one
// is caught before a restart, named by its real path, and the real file is
// never written. A llama-swap before it passes the broken file, and the
// test says so and stops.
func TestValidateAuthFileReal(t *testing.T) {
	bin := os.Getenv("LLAMA_SWAP_BIN")
	if bin == "" {
		t.Skip("set LLAMA_SWAP_BIN to run against a real llama-swap")
	}
	root := t.TempDir()
	config := filepath.Join(root, "config.yaml")
	os.WriteFile(config, []byte("models:\n  m:\n    cmd: /bin/sleep 600 ${PORT}\n"), 0o600)
	dir := filepath.Join(root, "llama-swap.d")
	os.Mkdir(dir, 0o700)
	auth := filepath.Join(root, "Application Support", "auth.yaml") // a space, as the real path has
	spec := Spec{
		Binary:    bin,
		Args:      []string{"-config", config, "-config-dir", dir},
		Dir:       root,
		ConfigDir: dir,
		ConfigFiles: map[string][]byte{"api-keys.yaml": []byte(header +
			"auth:\n  - use: authFile\n    settings:\n      path: \"" + auth + "\"\n")},
		AuthFile: AuthFile{Path: auth, InUse: true},
	}
	spec.AuthFile.Data = []byte(header + "keys:\n  - name: K\n    key: \"sk-test-key-1234\"\n    grants:\n      - nonsense\n")
	err := Validate(spec)
	if err == nil {
		t.Skip("this llama-swap's -validate doesn't read authFiles (it does from v285, llama-swap's pull request #1453)")
	}
	if msg := err.Error(); !strings.Contains(msg, "building auth hooks") || !strings.Contains(msg, auth) || strings.Contains(msg, os.TempDir()+"llama-swap-config-") {
		t.Errorf("want llama-swap's refusal naming %s: %v", auth, err)
	}
	if _, err := os.Stat(auth); !os.IsNotExist(err) {
		t.Error("the real authFile was written before the check passed")
	}
	spec.AuthFile.Data = []byte(header + "keys:\n  - name: K\n    key: \"sk-test-key-1234\"\n    grants:\n      - operator\n")
	if err := Validate(spec); err != nil {
		t.Errorf("a good authFile: %v", err)
	}
}
