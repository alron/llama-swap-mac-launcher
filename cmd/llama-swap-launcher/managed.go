package main

// The settings the app manages for llama-swap, as files in its managed
// config folder (-config-dir; TODO item 34). Each one must be a list, or
// new named entries, which add to what the user's own config sets:
// llama-swap refuses to load when two files set a single value differently.

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/alron/llama-swap-mac-launcher/internal/prefs"
)

// managedHeader starts every managed file. The supervisor only replaces a
// file that starts with the same line, so a file of the user's own with the
// same name is never overwritten.
const managedHeader = "# Written by Llama Swap Launcher, which replaces this file each time it starts llama-swap.\n" +
	"# Change it in the app's Settings instead.\n"

// managedFiles returns the managed folder's files, by name, with the API
// keys given to llama-swap in mode, and authPath the authFile's. Each is
// always there, and only the note when there's nothing in it to manage,
// so turning a setting off takes effect.
func managedFiles(p prefs.Prefs, mode keyMode, authPath string) map[string][]byte {
	return map[string][]byte{
		"api-keys.yaml": apiKeysFile(p, mode, authPath),
		"peers.yaml":    peersFile(p),
		"security.yaml": securityFile(p),
		"ui.yaml":       uiFile(p),
	}
}

// apiKeysFile requires the API keys while the app manages them: as
// llama-swap's apiKeys with keysEnv, and otherwise as its auth hooks, the
// authFile at authPath (authfile.go) and then the app's own key.
func apiKeysFile(p prefs.Prefs, mode keyMode, authPath string) []byte {
	var b strings.Builder
	b.WriteString(managedHeader)
	if !p.ManagesAPIKeys() || len(p.APIKeys) == 0 {
		return []byte(b.String())
	}
	// The keys llama-swap's environment has (llamaSwapKeys) are named, not
	// written, here. Key names are capitals, digits and underscores, which
	// need no escaping.
	if mode == keysEnv {
		// Limited keys are left out: as apiKeys they'd have everything.
		b.WriteString("apiKeys:\n")
		for _, name := range p.APIKeys {
			if !leftOutKey(p, name) {
				fmt.Fprintf(&b, "  - \"${env.%s%s}\"\n", prefs.KeyPrefix, name)
			}
		}
		return []byte(b.String())
	}
	// A key the authFile doesn't list moves on to the next hook, so the
	// app's own still works when the file can't be read.
	fmt.Fprintf(&b, "auth:\n  - use: authFile\n    settings:\n      path: %s\n", quoted(authPath))
	fmt.Fprintf(&b, "  - use: apiKeys\n    settings:\n      keys:\n        - \"${env.%s%s}\"\n", prefs.KeyPrefix, p.AppKey())
	return []byte(b.String())
}

// peersFile lists the peers. Every name, address and model is written as a
// JSON string, which YAML reads as a quoted string, so none of them can be
// taken for YAML syntax; the preferences refuse "${" in them, which
// llama-swap would fill in. A key is the secret variable holding it, which
// llama-swap fills in from its environment. A peer that's off is left out.
func peersFile(p prefs.Prefs) []byte {
	var b strings.Builder
	b.WriteString(managedHeader)
	if p.ManagesPeers() {
		b.WriteString("peers:\n")
		for _, peer := range p.Peers {
			if peer.Disabled {
				continue
			}
			fmt.Fprintf(&b, "  %s:\n    proxy: %s\n", quoted(peer.Name), quoted(peer.URL))
			if peer.KeyVariable != "" {
				fmt.Fprintf(&b, "    apiKey: %s\n", quoted("${env."+peer.KeyVariable+"}"))
			}
			b.WriteString("    models:\n")
			for _, m := range slices.Concat(peer.Models, peer.CustomModels) {
				fmt.Fprintf(&b, "      - %s\n", quoted(m))
			}
			// Only those changed from llama-swap's defaults.
			if to := peer.Timeouts; to.ResponseHeader != nil || to.Connect != nil || to.KeepAlive != nil {
				b.WriteString("    timeouts:\n")
				for _, t := range []struct {
					name string
					v    *int
				}{{"connect", to.Connect}, {"keepalive", to.KeepAlive}, {"responseHeader", to.ResponseHeader}} {
					if t.v != nil {
						fmt.Fprintf(&b, "      %s: %d\n", t.name, *t.v)
					}
				}
			}
		}
	}
	return []byte(b.String())
}

// securityFile limits which web pages may use llama-swap, while the app
// restricts them. The two switches are written only when on and maxAge
// only when changed, since each is a single value that would clash with
// a different one in the user's own config; the origins are a list, which
// adds to the user's.
func securityFile(p prefs.Prefs) []byte {
	var b strings.Builder
	b.WriteString(managedHeader)
	if !p.ManagesCORS() {
		return []byte(b.String())
	}
	c := p.CORS
	b.WriteString("security:\n  cors:\n    allowedOrigins:\n")
	for _, o := range c.AllowedOrigins {
		fmt.Fprintf(&b, "      - %s\n", quoted(o))
	}
	if c.AllowCredentials {
		b.WriteString("    allowCredentials: true\n")
	}
	if c.AllowPrivateNetwork {
		b.WriteString("    allowPrivateNetwork: true\n")
	}
	if c.MaxAge != nil {
		fmt.Fprintf(&b, "    maxAge: %d\n", *c.MaxAge)
	}
	return []byte(b.String())
}

// uiFile sets how long browsers stay signed in to llama-swap's web UI,
// its ui.session (v285; TODO item 97; older ones ignore it). Each lifetime
// is written only when it isn't llama-swap's default, since it's a single
// value that would clash with a different one in the user's own config;
// the secret, as the variable that carries it (llamaSwapSecrets), only to
// keep sign-ins across restarts.
func uiFile(p prefs.Prefs) []byte {
	var lines []string
	s := p.UISession
	if s.TTLMinutes != nil && *s.TTLMinutes != prefs.DefaultSessionTTL {
		lines = append(lines, "ttl: "+quoted(prefs.SessionDuration(*s.TTLMinutes)))
	}
	if s.MaxLifetimeMinutes != nil && *s.MaxLifetimeMinutes != prefs.DefaultSessionMaxLifetime {
		lines = append(lines, "maxLifetime: "+quoted(prefs.SessionDuration(*s.MaxLifetimeMinutes)))
	}
	if s.KeepSignedIn {
		lines = append(lines, "secret: "+quoted("${env."+prefs.SessionSecretVariable+"}"))
	}
	var b strings.Builder
	b.WriteString(managedHeader)
	if p.ManagesUISession() && len(lines) > 0 {
		b.WriteString("ui:\n  session:\n")
		for _, l := range lines {
			b.WriteString("    " + l + "\n")
		}
	}
	return []byte(b.String())
}

// quoted is s as a double-quoted string that YAML reads back as s.
func quoted(s string) string {
	b, _ := json.Marshal(s) // a string always marshals
	return string(b)
}
