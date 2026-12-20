package main

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/alron/llama-swap-mac-launcher/internal/prefs"
)

// keyPrefs manages three keys: APP (the app's), FULL, and CHAT, limited to
// the API and qwen models.
func keyPrefs() (prefs.Prefs, map[string]string) {
	p := prefs.Defaults()
	p.ConfigDirMode = prefs.ConfigDirManaged
	p.ManageAPIKeys = true
	p.APIKeys = []string{"APP", "FULL", "CHAT"}
	p.APIKeyAccess = map[string]prefs.KeyAccess{"CHAT": {Inference: true, Models: []string{"qwen*", "studio/**"}}}
	p.SecretEnv = []string{"HF_TOKEN"}
	return p, map[string]string{"LLSL_APP": "sk-app", "LLSL_FULL": "abc", "LLSL_CHAT": "sk-chat:x", "HF_TOKEN": "hf_1"}
}

func TestKeyModeFor(t *testing.T) {
	p, _ := keyPrefs()
	unlimited := p
	unlimited.APIKeyAccess = nil
	unmanaged := p
	unmanaged.ManageAPIKeys = false
	for _, tt := range []struct {
		name    string
		p       prefs.Prefs
		version int
		want    keyMode
	}{
		{"unknown version", p, 0, keysEnv},
		{"before auth hooks", p, 280, keysEnv},
		{"v281 with a key limited", p, 281, keysFile},
		{"v281 with none limited", unlimited, 281, keysEnv},
		{"v282", unlimited, 282, keysHashed},
		{"later", p, 290, keysHashed},
		{"keys not managed", unmanaged, 282, keysEnv},
	} {
		if got := keyModeFor(tt.p, tt.version); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestAuthFileHashed(t *testing.T) {
	p, values := keyPrefs()
	got, err := authFileData(p, values, keysHashed, 284)
	if err != nil {
		t.Fatal(err)
	}
	// FULL's key is "abc", whose SHA-256 is the standard test vector. The
	// app's own key isn't in the file: it's in the apiKeys hook after it.
	want := authFileHeader + `keys:
  - name: LLSL_FULL
    key: "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
    grants:
      - operator
      - inference
      - upstream
      - model: "**"
      - allowHeaderFlag: "*"
  - name: LLSL_CHAT
    key: "sha256:` + strings.TrimPrefix(fileKey("sk-chat:x", keysHashed), "sha256:") + `"
    grants:
      - inference
      - model: "qwen*"
      - model: "studio/**"
`
	if string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if strings.Contains(string(got), "sk-") {
		t.Error("a key is in the hashed file")
	}
}

// Full access is a list of grants, never root, which llama-swap removed
// after v284 (its pull request #1497): a file naming it no longer loads.
// allowHeaderFlag only from v284, which added it; an older one refuses it.
func TestFullAccess(t *testing.T) {
	p, values := keyPrefs()
	for _, tt := range []struct {
		version    int
		headerFlag bool
	}{{281, false}, {283, false}, {284, true}, {290, true}} {
		got, err := authFileData(p, values, keysHashed, tt.version)
		if err != nil {
			t.Fatal(err)
		}
		s := string(got)
		if strings.Contains(s, "root") {
			t.Errorf("v%d: root is written:\n%s", tt.version, s)
		}
		if !strings.Contains(s, "      - operator\n      - inference\n      - upstream\n      - model: \"**\"\n") {
			t.Errorf("v%d: no full access for LLSL_FULL:\n%s", tt.version, s)
		}
		if strings.Contains(s, `allowHeaderFlag: "*"`) != tt.headerFlag {
			t.Errorf("v%d: allowHeaderFlag written %v, want %v", tt.version, !tt.headerFlag, tt.headerFlag)
		}
	}
}

func TestAuthFilePlainForV281(t *testing.T) {
	p, values := keyPrefs()
	got, err := authFileData(p, values, keysFile, 281)
	if err != nil {
		t.Fatal(err)
	}
	// v281 reads no prefixes, so a key with a colon is written as it is.
	for _, want := range []string{`key: "sk-chat:x"`, `key: "abc"`, "before v282 can't read their hashes"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if strings.Contains(string(got), "sk-app") {
		t.Error("the app's own key is in the file")
	}
}

func TestAuthFileUnused(t *testing.T) {
	p, values := keyPrefs()
	got, err := authFileData(p, values, keysEnv, 284)
	if err != nil || string(got) != authFileHeader+"keys: []\n" {
		t.Errorf("got %q, %v; want no keys", got, err)
	}
	only := p
	only.APIKeys, only.APIKeyAccess = []string{"APP"}, nil
	if got, _ := authFileData(only, values, keysHashed, 284); !strings.HasSuffix(string(got), "keys: []\n") {
		t.Errorf("with only the app's key: got %q", got)
	}
}

func TestAuthFileErrors(t *testing.T) {
	p, values := keyPrefs()
	same := maps.Clone(values)
	same["LLSL_CHAT"] = "sk-app" // the app's own, which isn't in the file
	missing := maps.Clone(values)
	delete(missing, "LLSL_FULL")
	spaced := maps.Clone(values)
	spaced["LLSL_FULL"] = "a b"
	for _, tt := range []struct {
		values map[string]string
		want   string
	}{
		{same, "LLSL_APP and LLSL_CHAT are the same key"},
		{missing, "LLSL_FULL has no value"},
		{spaced, "LLSL_FULL has a space"},
	} {
		if _, err := authFileData(p, tt.values, keysHashed, 284); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("got %v, want %q", err, tt.want)
		}
	}
}

func TestAPIKeysFileAuth(t *testing.T) {
	p, _ := keyPrefs()
	got := string(apiKeysFile(p, keysHashed, "/Users/x/Library/Application Support/id/auth.yaml"))
	want := managedHeader + `auth:
  - use: authFile
    settings:
      path: "/Users/x/Library/Application Support/id/auth.yaml"
  - use: apiKeys
    settings:
      keys:
        - "${env.LLSL_APP}"
`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if env := string(apiKeysFile(p, keysEnv, "")); !strings.Contains(env, "apiKeys:\n") || strings.Contains(env, "auth:") {
		t.Errorf("keysEnv: got\n%s", env)
	}
}

// Only the keys in llama-swap's environment need a restart to change: all
// of them as apiKeys, only the app's with the authFile.
func TestLlamaSwapSecrets(t *testing.T) {
	p, values := keyPrefs()
	env := llamaSwapSecrets(p, values, keysEnv)
	if !maps.Equal(env, map[string]string{"LLSL_APP": "sk-app", "LLSL_FULL": "abc", "HF_TOKEN": "hf_1"}) {
		t.Errorf("keysEnv: got %v, want every key but the limited one, and the secret variable", env)
	}
	hashed := llamaSwapSecrets(p, values, keysHashed)
	if !maps.Equal(hashed, map[string]string{"LLSL_APP": "sk-app", "HF_TOKEN": "hf_1"}) {
		t.Errorf("keysHashed: got %v, want only the app's key and the secret variable", hashed)
	}

	// A new key, or a changed one, is only in the file.
	added := p
	added.APIKeys = append(append([]string{}, p.APIKeys...), "NEW")
	addedValues := maps.Clone(values)
	addedValues["LLSL_NEW"] = "sk-new"
	addedValues["LLSL_CHAT"] = "sk-chat-2"
	if !maps.Equal(hashed, llamaSwapSecrets(added, addedValues, keysHashed)) {
		t.Error("adding or changing a key other than the app's changes llama-swap's environment")
	}
	if maps.Equal(env, llamaSwapSecrets(added, addedValues, keysEnv)) {
		t.Error("as apiKeys, a new key isn't in llama-swap's environment")
	}
	// The browser sign-in secret, while it's kept (TODO item 97), and only
	// with the managed folder, whose ui.yaml names it.
	kept := p
	kept.UISession.KeepSignedIn = true
	keptValues := maps.Clone(values)
	keptValues[prefs.SessionSecretVariable] = "s3cret"
	if got := llamaSwapSecrets(kept, keptValues, keysHashed); got[prefs.SessionSecretVariable] != "s3cret" {
		t.Errorf("kept: got %v, want the sign-in secret", got)
	}
	kept.ConfigDirMode = prefs.ConfigDirOwn
	if got := llamaSwapSecrets(kept, keptValues, keysHashed); got[prefs.SessionSecretVariable] != "" {
		t.Errorf("without the managed folder: got %v", got)
	}
	if !slices.Contains(secretVariables(kept), prefs.SessionSecretVariable) {
		t.Error("the keychain loses the secret when the folder isn't the managed one")
	}

	// Another key for the app does need one.
	other := p
	other.AppAPIKey = "FULL"
	if maps.Equal(hashed, llamaSwapSecrets(other, values, keysHashed)) {
		t.Error("the app's key changed, and llama-swap's environment didn't")
	}
}

func TestExplainInvalid(t *testing.T) {
	err := explainInvalid(errTest("config validation failed: apiKeys and auth cannot both be set"))
	if err == nil || !strings.Contains(err.Error(), "Keep them in one place") {
		t.Errorf("got %v", err)
	}
	// v285's wording, for a lifetime set in both (TODO item 97).
	err = explainInvalid(errTest(`config validation failed: conflict at "ui.session.ttl": /x/llama-swap.d/ui.yaml sets a different value than a previous source`))
	if err == nil || !strings.Contains(err.Error(), "Sign-In") {
		t.Errorf("got %v", err)
	}
	if explainInvalid(nil) != nil {
		t.Error("nil isn't an error")
	}
}

type errTest string

func (e errTest) Error() string { return string(e) }

func TestAuthKeysLeftOut(t *testing.T) {
	p, values := keyPrefs()
	b, _ := authFileData(p, values, keysFile, 281)
	got := string(authKeysLeftOut(b))
	for _, secret := range []string{"abc", "sk-chat"} {
		if strings.Contains(got, secret) {
			t.Errorf("%q is still in\n%s", secret, got)
		}
	}
	if !strings.Contains(got, "name: LLSL_CHAT") || !strings.Contains(got, `model: "qwen*"`) {
		t.Errorf("more than the keys went:\n%s", got)
	}
}

// A limited key is never given to llama-swap as apiKeys, where it would
// have everything: older than v281, or with the version unknown, it's left
// out (refused) until llama-swap can take its limits.
func TestLimitedKeysLeftOut(t *testing.T) {
	p, values := keyPrefs()
	for _, version := range []int{0, 280} {
		mode := keyModeFor(p, version)
		if mode != keysEnv {
			t.Fatalf("v%d: mode %v", version, mode)
		}
		file := string(apiKeysFile(p, mode, ""))
		if strings.Contains(file, "LLSL_CHAT") || !strings.Contains(file, "LLSL_FULL") || !strings.Contains(file, "LLSL_APP") {
			t.Errorf("v%d: apiKeys:\n%s", version, file)
		}
		env := llamaSwapKeys(p, values, mode)
		if _, ok := env["LLSL_CHAT"]; ok || env["LLSL_FULL"] == "" || env["LLSL_APP"] == "" {
			t.Errorf("v%d: environment %v", version, env)
		}
		if got := leftOut(p, mode); len(got) != 1 || got[0] != "LLSL_CHAT" {
			t.Errorf("v%d: left out %v", version, got)
		}
	}
	// With an authFile, nothing's left out: the limits go in the file.
	if got := leftOut(p, keysHashed); len(got) != 0 {
		t.Errorf("hashed: left out %v", got)
	}
	// Keys the app doesn't manage go to llama-swap as they are, for the
	// user's own config to name.
	unmanaged := p
	unmanaged.ManageAPIKeys = false
	if _, ok := llamaSwapKeys(unmanaged, values, keysEnv)["LLSL_CHAT"]; !ok {
		t.Error("an unmanaged limited key isn't in llama-swap's environment")
	}
}
