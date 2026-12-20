package main

import (
	"strings"
	"testing"

	"github.com/alron/llama-swap-mac-launcher/internal/health"
	"github.com/alron/llama-swap-mac-launcher/internal/prefs"
	"github.com/alron/llama-swap-mac-launcher/internal/supervisor"
)

func TestExposed(t *testing.T) {
	for listen, want := range map[string]bool{
		"127.0.0.1:8080": false, "localhost:8080": false, "[::1]:8080": false,
		":8080": true, "0.0.0.0:8080": true, "[::]:8080": true, "192.168.1.20:8080": true, "studio.local:8080": true,
	} {
		if got := exposed(listen); got != want {
			t.Errorf("exposed(%q) = %v, want %v", listen, got, want)
		}
	}
}

func TestOpenWarning(t *testing.T) {
	open := health.Snapshot{Healthy: true, Open: true}
	running := func(listen string) supervisor.Status {
		return supervisor.Status{State: supervisor.Running, Listen: listen}
	}
	keys := prefs.Prefs{APIKeys: []string{"ADMIN"}}
	managed := prefs.Prefs{APIKeys: []string{"ADMIN"}, ConfigDirMode: prefs.ConfigDirManaged, ManageAPIKeys: true}
	for _, tt := range []struct {
		name string
		p    prefs.Prefs
		st   supervisor.Status
		snap health.Snapshot
		want string
	}{
		{"keys not in the config", keys, running("127.0.0.1:8080"), open, "isn't asking for API keys"},
		{"keys not in the config: says how to require them", keys, running("127.0.0.1:8080"), open, "Turn on Require these keys"},
		{"managed keys, not restarted yet", managed, running("127.0.0.1:8080"), open, "Restart it"},
		{"open to the network", prefs.Prefs{}, running("0.0.0.0:8080"), open, "open to the network"},
		{"loopback without keys", prefs.Prefs{}, running("127.0.0.1:8080"), open, ""},
		{"asking for keys", keys, running("0.0.0.0:8080"), health.Snapshot{Healthy: true}, ""},
		{"not running", keys, supervisor.Status{State: supervisor.Stopped}, open, ""},
	} {
		got := openWarning(tt.p, tt.st, tt.snap)
		if (tt.want == "") != (got == "") || !strings.Contains(got, tt.want) {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestOpensWithoutKey(t *testing.T) {
	local := prefs.Prefs{Listen: "127.0.0.1:8080"}
	open := prefs.Prefs{Listen: "0.0.0.0:8080"}
	keyed := prefs.Prefs{Listen: "0.0.0.0:8080", APIKeys: []string{"A"}}
	for _, tt := range []struct {
		name   string
		old, p prefs.Prefs
		want   bool
	}{
		{"opening it", local, open, true},
		{"removing the last key", keyed, open, true},
		{"already open", open, open, false},
		{"with a key", local, keyed, false},
		{"closing it", open, local, false},
	} {
		if got := opensWithoutKey(tt.old, tt.p); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestStopsRequiringKeys(t *testing.T) {
	required := prefs.Prefs{Listen: "0.0.0.0:8080", APIKeys: []string{"A"}, ConfigDirMode: prefs.ConfigDirManaged, ManageAPIKeys: true}
	off := required
	off.ManageAPIKeys = false
	ownFolder := required
	ownFolder.ConfigDirMode = prefs.ConfigDirOwn
	noKeys := required
	noKeys.APIKeys = nil
	local := required
	local.Listen = "127.0.0.1:8080"
	localOff := off
	localOff.Listen = "127.0.0.1:8080"
	for _, tt := range []struct {
		name   string
		old, p prefs.Prefs
		want   bool
	}{
		{"unticked", required, off, true},
		{"folder no longer managed", required, ownFolder, true},
		{"keys removed", required, noKeys, true},
		{"no change", required, required, false},
		{"turned on", off, required, false},
		{"only on this Mac", local, localOff, false},
	} {
		if got := stopsRequiringKeys(tt.old, tt.p); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestManagedFiles(t *testing.T) {
	p := prefs.Prefs{APIKeys: []string{"ADMIN", "CLAUDE"}, ConfigDirMode: prefs.ConfigDirManaged, ManageAPIKeys: true}
	got := string(managedFiles(p, keysEnv, "")["api-keys.yaml"])
	want := managedHeader + "apiKeys:\n  - \"${env.LLSL_ADMIN}\"\n  - \"${env.LLSL_CLAUDE}\"\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	peers := prefs.Prefs{ConfigDirMode: prefs.ConfigDirManaged, Peers: []prefs.Peer{
		{Name: "studio", URL: "http://192.168.1.20:8080", KeyVariable: "STUDIO_KEY", Models: []string{"gemma", "org/model \"q\""}, CustomModels: []string{"hidden"}},
		{Name: "open", URL: "https://example.com/api", Models: []string{"x"}, Timeouts: prefs.PeerTimeouts{ResponseHeader: seconds(600), Connect: seconds(0)}},
	}}
	wantPeers := managedHeader + `peers:
  "studio":
    proxy: "http://192.168.1.20:8080"
    apiKey: "${env.STUDIO_KEY}"
    models:
      - "gemma"
      - "org/model \"q\""
      - "hidden"
  "open":
    proxy: "https://example.com/api"
    models:
      - "x"
    timeouts:
      connect: 0
      responseHeader: 600
`
	if got := string(managedFiles(peers, keysEnv, "")["peers.yaml"]); got != wantPeers {
		t.Errorf("peers: got\n%s\nwant\n%s", got, wantPeers)
	}
	// A peer that's off is left out, as if commented out; with none on,
	// the file is only the note.
	off := peers
	off.Peers = append([]prefs.Peer{{Name: "away", URL: "http://h", Models: []string{"y"}, Disabled: true}}, peers.Peers...)
	if got := string(managedFiles(off, keysEnv, "")["peers.yaml"]); got != wantPeers {
		t.Errorf("with a peer that's off: got\n%s\nwant\n%s", got, wantPeers)
	}
	off.Peers = off.Peers[:1]
	if off.ManagesPeers() || string(managedFiles(off, keysEnv, "")["peers.yaml"]) != managedHeader {
		t.Errorf("with every peer off: got %q, want only the note", managedFiles(off, keysEnv, "")["peers.yaml"])
	}
	unmanaged := peers
	unmanaged.ConfigDirMode = prefs.ConfigDirOwn
	if got := string(managedFiles(unmanaged, keysEnv, "")["peers.yaml"]); got != managedHeader {
		t.Errorf("peers without the managed folder: got %q, want only the note", got)
	}
	// Not managed, or no keys: only the note, so the setting turns off.
	for _, q := range []prefs.Prefs{
		{APIKeys: []string{"ADMIN"}, ConfigDirMode: prefs.ConfigDirManaged},
		{ConfigDirMode: prefs.ConfigDirManaged, ManageAPIKeys: true},
	} {
		if got := string(managedFiles(q, keysEnv, "")["api-keys.yaml"]); got != managedHeader {
			t.Errorf("%+v: got %q, want only the note", q, got)
		}
	}
}

func seconds(n int) *int { return &n }

// ui.yaml has only what isn't llama-swap's default (TODO item 97), and the
// secret by the variable that carries it; nothing without the managed
// folder.
func TestUIFile(t *testing.T) {
	file := func(s prefs.UISession, mode string) string {
		return string(managedFiles(prefs.Prefs{ConfigDirMode: mode, UISession: s}, keysEnv, "")["ui.yaml"])
	}
	for _, tt := range []struct {
		name string
		s    prefs.UISession
		want string
	}{
		{"nothing set", prefs.UISession{}, managedHeader},
		{"the defaults, set by hand", prefs.UISession{TTLMinutes: seconds(prefs.DefaultSessionTTL), MaxLifetimeMinutes: seconds(prefs.DefaultSessionMaxLifetime)}, managedHeader},
		{"all", prefs.UISession{TTLMinutes: seconds(15), MaxLifetimeMinutes: seconds(0), KeepSignedIn: true},
			managedHeader + "ui:\n  session:\n    ttl: \"15m\"\n    maxLifetime: \"0s\"\n    secret: \"${env.LLSL_UI_SESSION_SECRET}\"\n"},
		{"days", prefs.UISession{MaxLifetimeMinutes: seconds(90 * 24 * 60)}, managedHeader + "ui:\n  session:\n    maxLifetime: \"2160h\"\n"},
	} {
		if got := file(tt.s, prefs.ConfigDirManaged); got != tt.want {
			t.Errorf("%s: got\n%s\nwant\n%s", tt.name, got, tt.want)
		}
	}
	if got := file(prefs.UISession{TTLMinutes: seconds(15), KeepSignedIn: true}, prefs.ConfigDirOwn); got != managedHeader {
		t.Errorf("without the managed folder: got %q", got)
	}
}

func TestSecurityFile(t *testing.T) {
	p := prefs.Prefs{ConfigDirMode: prefs.ConfigDirManaged, CORS: prefs.CORS{
		Restrict: true, AllowedOrigins: []string{"http://localhost:3000", "https://app.example.com"}, AllowPrivateNetwork: true, MaxAge: seconds(600),
	}}
	want := managedHeader + `security:
  cors:
    allowedOrigins:
      - "http://localhost:3000"
      - "https://app.example.com"
    allowPrivateNetwork: true
    maxAge: 600
`
	if got := string(managedFiles(p, keysEnv, "")["security.yaml"]); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	for _, q := range []prefs.Prefs{
		{ConfigDirMode: prefs.ConfigDirManaged, CORS: prefs.CORS{AllowedOrigins: []string{"http://localhost:3000"}}},
		{ConfigDirMode: prefs.ConfigDirOwn, CORS: prefs.CORS{Restrict: true, AllowedOrigins: []string{"http://localhost:3000"}}},
	} {
		if got := string(managedFiles(q, keysEnv, "")["security.yaml"]); got != managedHeader {
			t.Errorf("%+v: got %q, want only the note", q.CORS, got)
		}
	}
}

func TestOpensWithUnlistedKeys(t *testing.T) {
	local := prefs.Prefs{Listen: "127.0.0.1:8080", APIKeys: []string{"A"}}
	open := local
	open.Listen = "0.0.0.0:8080"
	listed := open
	listed.ConfigDirMode, listed.ManageAPIKeys = prefs.ConfigDirManaged, true
	noKeys := open
	noKeys.APIKeys = nil
	for _, tt := range []struct {
		name   string
		old, p prefs.Prefs
		want   bool
	}{
		{"opened with keys the app doesn't list", local, open, true},
		{"opened with the keys listed", local, listed, false},
		{"opened with no keys (the other question)", local, noKeys, false},
		{"already open", open, open, false},
	} {
		if got := opensWithUnlistedKeys(tt.old, tt.p); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}
