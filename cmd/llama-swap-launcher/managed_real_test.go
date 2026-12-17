package main

import (
	"encoding/json"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/alron/llama-swap-mac-launcher/internal/health"
	"github.com/alron/llama-swap-mac-launcher/internal/prefs"
	"github.com/alron/llama-swap-mac-launcher/internal/supervisor"
)

// TestManagedPeersReal runs an actual llama-swap with the peers the app
// writes, skipped unless LLAMA_SWAP_BIN names the binary:
//
//	LLAMA_SWAP_BIN=/opt/homebrew/bin/llama-swap go test ./cmd/llama-swap-launcher -run ManagedPeersReal -v
//
// llama-swap must read peers.yaml, offer the peer's models as name/model
// (not those of a peer that's off), send the peer the key from the secret
// variable, and refuse a peer that the user's own config defines too.
func TestManagedPeersReal(t *testing.T) {
	bin := os.Getenv("LLAMA_SWAP_BIN")
	if bin == "" {
		t.Skip("set LLAMA_SWAP_BIN to run against a real llama-swap")
	}
	var mu sync.Mutex
	var got []string // the keys the stand-in peer was sent
	// A peer that takes 3 s to start answering, against a 1 s timeout.
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(3 * time.Second)
		w.Write([]byte(`{}`))
	}))
	defer slow.Close()
	one := 1
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = append(got, r.Header.Get("Authorization")+" | "+r.Header.Get("x-api-key"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"hi"}}]}`))
	}))
	defer peer.Close()

	dir := t.TempDir()
	config := filepath.Join(dir, "config.yaml")
	os.WriteFile(config, []byte("models:\n  local:\n    cmd: /bin/sleep 600 ${PORT}\n"), 0o600)
	managed := filepath.Join(dir, "llama-swap.d")
	os.Mkdir(managed, 0o700)
	p := prefs.Prefs{
		ConfigDirMode: prefs.ConfigDirManaged,
		SecretEnv:     []string{"STUDIO_KEY"},
		Peers: []prefs.Peer{
			{Name: "studio", URL: peer.URL, KeyVariable: "STUDIO_KEY", Models: []string{"big-model", "org/other"}},
			{Name: "slow", URL: slow.URL, Models: []string{"m"}, Timeouts: prefs.PeerTimeouts{ResponseHeader: &one}},
			{Name: "away", URL: peer.URL, KeyVariable: "GONE", Models: []string{"off-model"}, Disabled: true},
		},
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, data := range managedFiles(p, keysEnv, "") {
		os.WriteFile(filepath.Join(managed, name), data, 0o600)
	}
	env := append(os.Environ(), "STUDIO_KEY=sk-studio")

	validate := func(cfg string) (string, error) {
		cmd := exec.Command(bin, "-config", cfg, "-config-dir", managed, "-validate")
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := validate(config); err != nil {
		t.Fatalf("the managed peers don't validate: %v\n%s", err, out)
	}
	// The same peer in the user's config as well: llama-swap's own error.
	twice := filepath.Join(dir, "twice.yaml")
	os.WriteFile(twice, []byte("peers:\n  studio:\n    proxy: http://h\n    models: [x]\n"), 0o600)
	if out, err := validate(twice); err == nil || !strings.Contains(out, `duplicate peers "studio"`) {
		t.Errorf("a peer in both: got %v\n%s", err, out)
	}

	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	l.Close()
	swap := exec.Command(bin, "-config", config, "-config-dir", managed, "-listen", addr)
	swap.Env = env
	if err := swap.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		swap.Process.Signal(syscall.SIGTERM)
		swap.Wait()
	})
	base := "http://" + addr
	var ids []string
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		resp, err := http.Get(base + "/v1/models")
		if err != nil {
			continue
		}
		var list struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		json.NewDecoder(resp.Body).Decode(&list)
		resp.Body.Close()
		ids = ids[:0]
		for _, m := range list.Data {
			ids = append(ids, m.ID)
		}
		break
	}
	for _, want := range []string{"studio/big-model", "studio/org/other", "local"} {
		if !slices.Contains(ids, want) {
			t.Errorf("/v1/models lacks %s: %v", want, ids)
		}
	}
	if slices.Contains(ids, "away/off-model") {
		t.Errorf("/v1/models lists the peer that's off: %v", ids)
	}
	resp, err := http.Post(base+"/v1/chat/completions", "application/json",
		strings.NewReader(`{"model":"studio/big-model","messages":[{"role":"user","content":"hi"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	start := time.Now()
	resp, err = http.Post(base+"/v1/chat/completions", "application/json",
		strings.NewReader(`{"model":"slow/m","messages":[{"role":"user","content":"hi"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if took := time.Since(start); resp.StatusCode == http.StatusOK || took > 2500*time.Millisecond {
		t.Errorf("the slow peer: HTTP %d after %s, want a failure after about 1 s", resp.StatusCode, took)
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Contains(got, "Bearer sk-studio | sk-studio") {
		t.Errorf("the peer was sent %q, want the secret variable's key", got)
	}
}

// TestManagedCORSReal runs an actual llama-swap with the security.yaml the
// app writes (skipped unless LLAMA_SWAP_BIN is set, as above): listed pages
// are allowed, together with those in the user's own config, others
// aren't, and the switches and cache time apply. A switch the user's
// config sets differently is llama-swap's own error.
func TestManagedCORSReal(t *testing.T) {
	bin := os.Getenv("LLAMA_SWAP_BIN")
	if bin == "" {
		t.Skip("set LLAMA_SWAP_BIN to run against a real llama-swap")
	}
	dir := t.TempDir()
	config := filepath.Join(dir, "config.yaml")
	os.WriteFile(config, []byte("security:\n  cors:\n    allowedOrigins: [\"http://mine.example\"]\n"+
		"models:\n  m:\n    cmd: /bin/sleep 600 ${PORT}\n"), 0o600)
	managed := filepath.Join(dir, "llama-swap.d")
	os.Mkdir(managed, 0o700)
	age := 600
	p := prefs.Prefs{ConfigDirMode: prefs.ConfigDirManaged, CORS: prefs.CORS{
		Restrict: true, AllowedOrigins: []string{"http://localhost:3000"}, AllowPrivateNetwork: true, MaxAge: &age,
	}}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, data := range managedFiles(p, keysEnv, "") {
		os.WriteFile(filepath.Join(managed, name), data, 0o600)
	}

	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	l.Close()
	swap := exec.Command(bin, "-config", config, "-config-dir", managed, "-listen", addr)
	if err := swap.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		swap.Process.Signal(syscall.SIGTERM)
		swap.Wait()
	})
	preflight := func(origin string) http.Header {
		req, _ := http.NewRequest(http.MethodOptions, "http://"+addr+"/v1/chat/completions", nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", "POST")
		req.Header.Set("Access-Control-Request-Private-Network", "true")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil
		}
		resp.Body.Close()
		return resp.Header
	}
	for deadline := time.Now().Add(10 * time.Second); preflight("http://localhost:3000") == nil && time.Now().Before(deadline); {
		time.Sleep(100 * time.Millisecond)
	}
	h := preflight("http://localhost:3000")
	if h.Get("Access-Control-Allow-Origin") != "http://localhost:3000" || h.Get("Access-Control-Max-Age") != "600" ||
		h.Get("Access-Control-Allow-Private-Network") != "true" {
		t.Errorf("a listed page: %v", h)
	}
	if h := preflight("http://mine.example"); h.Get("Access-Control-Allow-Origin") != "http://mine.example" {
		t.Errorf("the user's own page: %v", h)
	}
	if h := preflight("http://elsewhere.example"); h.Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("a page not listed: %v", h)
	}

	clash := filepath.Join(dir, "clash.yaml")
	os.WriteFile(clash, []byte("security:\n  cors:\n    allowedOrigins: [\"http://mine.example\"]\n    allowPrivateNetwork: false\n"), 0o600)
	out, err := exec.Command(bin, "-config", clash, "-config-dir", managed, "-validate").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "security.yaml") {
		t.Errorf("a switch set differently in the user's config: %v\n%s", err, out)
	}
}

// TestManagedAuthFileReal runs an actual llama-swap with the API keys the
// app writes as auth hooks and an authFile (TODO item 96; skipped unless
// LLAMA_SWAP_BIN names a v281 or later): hashed from v282, the keys
// themselves for v281. The app's own key works through the apiKeys hook,
// even with the file broken; a limited key reaches only its models, not
// the operator's routes; a change to the file applies without a restart.
func TestManagedAuthFileReal(t *testing.T) {
	bin := os.Getenv("LLAMA_SWAP_BIN")
	if bin == "" {
		t.Skip("set LLAMA_SWAP_BIN to run against a real llama-swap")
	}
	v, _ := supervisor.BinaryVersion(bin)
	n := supervisor.VersionNumber(v)
	if n < health.AuthFileVersion {
		t.Skipf("llama-swap %s has no authFile", v)
	}
	dir := t.TempDir()
	config := filepath.Join(dir, "config.yaml")
	os.WriteFile(config, []byte("models:\n  qwen-small:\n    cmd: /bin/sleep 600 ${PORT}\n  other:\n    cmd: /bin/sleep 600 ${PORT}\n"), 0o600)
	managed := filepath.Join(dir, "llama-swap.d")
	os.Mkdir(managed, 0o700)
	support := filepath.Join(dir, "Application Support") // a space, as the real path has
	os.Mkdir(support, 0o700)
	authPath := filepath.Join(support, "auth.yaml")

	p := prefs.Prefs{
		ConfigDirMode: prefs.ConfigDirManaged,
		ManageAPIKeys: true,
		APIKeys:       []string{"APP", "FULL", "CHAT"},
		APIKeyAccess:  map[string]prefs.KeyAccess{"CHAT": {Inference: true, Models: []string{"qwen*"}}},
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	values := map[string]string{"LLSL_APP": "sk-app", "LLSL_FULL": "sk-full", "LLSL_CHAT": "sk-chat:with-colon"}
	mode := keyModeFor(p, n)
	t.Logf("llama-swap %s: mode %d", v, mode)
	writeAuth := func(p prefs.Prefs, values map[string]string) {
		t.Helper()
		data, err := authFileData(p, values, mode, n)
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(authPath+".tmp", data, 0o600)
		os.Rename(authPath+".tmp", authPath)
	}
	writeAuth(p, values)
	if b, _ := os.ReadFile(authPath); mode == keysHashed && strings.Contains(string(b), "sk-") {
		t.Errorf("a key is in the hashed file:\n%s", b)
	}
	for name, data := range managedFiles(p, mode, authPath) {
		os.WriteFile(filepath.Join(managed, name), data, 0o600)
	}
	env := os.Environ()
	for k, val := range llamaSwapSecrets(p, values, mode) {
		env = append(env, k+"="+val)
	}

	validate := func(cfg string) (string, error) {
		cmd := exec.Command(bin, "-config", cfg, "-config-dir", managed, "-validate")
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := validate(config); err != nil {
		t.Fatalf("the managed keys don't validate: %v\n%s", err, out)
	}
	// apiKeys in the user's own config as well: llama-swap's own error,
	// which explainInvalid recognises.
	both := filepath.Join(dir, "both.yaml")
	os.WriteFile(both, []byte("apiKeys: [sk-mine]\nmodels:\n  m:\n    cmd: /bin/sleep 600 ${PORT}\n"), 0o600)
	if out, err := validate(both); err == nil || !strings.Contains(explainInvalid(errTest(out)).Error(), "Keep them in one place") {
		t.Errorf("apiKeys in the user's config too: got %v\n%s", err, out)
	}

	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	l.Close()
	swap := exec.Command(bin, "-config", config, "-config-dir", managed, "-listen", addr)
	swap.Env = env
	if err := swap.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		swap.Process.Signal(syscall.SIGTERM)
		swap.Wait()
	})
	base := "http://" + addr
	get := func(path, key string) (int, string) {
		req, _ := http.NewRequest(http.MethodGet, base+path, nil)
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0, err.Error()
		}
		defer resp.Body.Close()
		var b strings.Builder
		io.Copy(&b, io.LimitReader(resp.Body, 1<<16))
		return resp.StatusCode, b.String()
	}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if code, _ := get("/health", ""); code == http.StatusOK {
			break
		}
	}
	for _, tt := range []struct {
		key, path string
		want      int
	}{
		{"sk-app", "/running", http.StatusOK},  // the app's own, in the apiKeys hook
		{"sk-full", "/running", http.StatusOK}, // everything, in the file
		{"sk-chat:with-colon", "/v1/models", http.StatusOK},
		{"sk-chat:with-colon", "/running", http.StatusForbidden}, // not an operator
		{"sk-nobody", "/running", http.StatusUnauthorized},
		{"", "/running", http.StatusUnauthorized},
	} {
		if code, body := get(tt.path, tt.key); code != tt.want {
			t.Errorf("%q on %s: HTTP %d, want %d: %s", tt.key, tt.path, code, tt.want, body)
		}
	}
	if _, body := get("/v1/models", "sk-chat:with-colon"); !strings.Contains(body, "qwen-small") || strings.Contains(body, `"other"`) {
		t.Errorf("the limited key's models: %s", body)
	}

	// A change to the file applies at the first request two seconds after
	// llama-swap last looked: CHAT gets everything, NEW is added.
	more := p
	more.APIKeys = []string{"APP", "FULL", "CHAT", "NEW"}
	more.APIKeyAccess = nil
	moreValues := maps.Clone(values)
	moreValues["LLSL_NEW"] = "sk-new"
	writeAuth(more, moreValues)
	waitFor := func(key, path string, want int) {
		t.Helper()
		code, body := 0, ""
		for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); time.Sleep(250 * time.Millisecond) {
			if code, body = get(path, key); code == want {
				return
			}
		}
		t.Errorf("%q on %s: still HTTP %d, want %d: %s", key, path, code, want, body)
	}
	waitFor("sk-chat:with-colon", "/running", http.StatusOK)
	waitFor("sk-new", "/running", http.StatusOK)

	// A broken file refuses its keys, and leaves the app's working.
	os.WriteFile(authPath, []byte("keys: [this isn't a key]\n"), 0o600)
	waitFor("sk-full", "/running", http.StatusUnauthorized)
	if code, body := get("/running", "sk-app"); code != http.StatusOK {
		t.Errorf("the app's key with the file broken: HTTP %d: %s", code, body)
	}
}
