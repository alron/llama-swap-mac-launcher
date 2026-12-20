package main

// API keys with their own access (TODO item 96): from v281, llama-swap
// checks keys through a list of hooks (auth:), one of which reads them,
// with what each may use, from a file of their own (authFile). The app
// writes that file beside its managed folder, with every key but its own;
// its own goes in an apiKeys hook after it, from llama-swap's environment,
// so the app keeps working even if the file can't be read. From v282 the
// file holds each key's SHA-256, not the key.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode"

	"github.com/alron/llama-swap-mac-launcher/internal/health"
	"github.com/alron/llama-swap-mac-launcher/internal/prefs"
)

// keyMode is how the app gives llama-swap the API keys it manages.
type keyMode int

const (
	// keysEnv lists every key in llama-swap's apiKeys, each from its
	// environment, as before item 96: without keys to manage, for a
	// llama-swap older than v281 or of unknown version, and for v281
	// while no key is limited, so its keys stay out of files.
	keysEnv keyMode = iota
	// keysFile writes the keys themselves to the authFile: v281, which
	// can't read hashes, with a key limited.
	keysFile
	// keysHashed writes their SHA-256s: v282 and later.
	keysHashed
)

// keyModeFor is how p's keys go to a llama-swap of version (its number,
// supervisor.VersionNumber; 0 when unknown).
func keyModeFor(p prefs.Prefs, version int) keyMode {
	switch {
	case !p.ManagesAPIKeys() || len(p.APIKeys) == 0:
		return keysEnv
	case version >= health.HashedKeysVersion:
		return keysHashed
	case version >= health.AuthFileVersion && p.LimitsKeys():
		return keysFile
	}
	return keysEnv
}

// authFileHeader starts the authFile. The supervisor replaces a file only
// if it starts with the same line, as it does the managed folder's.
const authFileHeader = "# Written by Llama Swap Launcher, which replaces this file whenever its API keys change.\n" +
	"# Change them in the app's Settings, on the API Keys tab.\n"

// authFileData is the authFile for p's keys in mode, for a llama-swap of
// version (its number): every key but the app's own, with its access, as
// the key's SHA-256 with keysHashed and as the key itself with keysFile. With keysEnv nothing uses the file, and
// it lists no keys, so none is left on disk. values are the keys by
// variable (LLSL_NAME).
//
// The keys are checked as llama-swap checks them, since -validate doesn't
// read the file (until its pull request #1453) and llama-swap won't start
// with one it refuses: none empty or with a space, and none twice. The app
// keeps its own key out of the file, but it mustn't be another's either.
func authFileData(p prefs.Prefs, values map[string]string, mode keyMode, version int) ([]byte, error) {
	var b strings.Builder
	b.WriteString(authFileHeader)
	if mode == keysEnv {
		b.WriteString("keys: []\n")
		return []byte(b.String()), nil
	}
	if mode == keysFile {
		b.WriteString("# It holds the keys themselves: llama-swap before v282 can't read their hashes.\n")
	}
	var keys strings.Builder
	owner := map[string]string{} // variable by key
	for _, name := range p.APIKeys {
		v := prefs.KeyPrefix + name
		key := values[v]
		switch {
		case key == "":
			return nil, fmt.Errorf("the API key %s has no value. Set one in Settings… → API Keys", v)
		case strings.ContainsFunc(key, unicode.IsSpace):
			return nil, fmt.Errorf("the API key %s has a space in it, which llama-swap refuses", v)
		case owner[key] != "":
			return nil, fmt.Errorf("the API keys %s and %s are the same key; llama-swap takes each key only once", owner[key], v)
		}
		owner[key] = v
		if name == p.AppKey() {
			continue
		}
		// Names are LLSL_ and capitals, digits and underscores, which
		// llama-swap takes as they are; keys and patterns are quoted.
		fmt.Fprintf(&keys, "  - name: %s\n    key: %s\n    grants:\n", v, quoted(fileKey(key, mode)))
		access, limited := p.APIKeyAccess[name]
		if !limited {
			for _, g := range fullAccess(version) {
				fmt.Fprintf(&keys, "      - %s\n", g)
			}
			continue
		}
		for _, g := range []struct {
			on   bool
			name string
		}{{access.Operator, "operator"}, {access.Inference, "inference"}, {access.Upstream, "upstream"}} {
			if g.on {
				fmt.Fprintf(&keys, "      - %s\n", g.name)
			}
		}
		if access.ReachesModels() {
			for _, m := range access.Models {
				fmt.Fprintf(&keys, "      - model: %s\n", quoted(m))
			}
		}
	}
	if keys.Len() == 0 {
		b.WriteString("keys: []\n") // only the app's key, in the apiKeys hook
	} else {
		b.WriteString("keys:\n")
		b.WriteString(keys.String())
	}
	return []byte(b.String()), nil
}

// fullAccess is everything a key may do, as the grants that list it, for a
// llama-swap of version. Not root, which llama-swap removed after v284 (its
// pull request #1497: a file naming it no longer loads), in favour of this
// list: up to v283 these four were every grant there was, and v284 added
// allowHeaderFlag, which an older llama-swap would refuse. The grants added
// since stay out, as llama-swap's own full access leaves them out.
func fullAccess(version int) []string {
	g := []string{"operator", "inference", "upstream", `model: "**"`}
	if version >= health.HeaderFlagVersion {
		g = append(g, `allowHeaderFlag: "*"`)
	}
	return g
}

// fileKey is key as the authFile gives it in mode: "sha256:" and the hex
// of its SHA-256, or the key itself for v281, which doesn't read prefixes
// (so a key with a colon needs no "plain:").
func fileKey(key string, mode keyMode) string {
	if mode == keysHashed {
		sum := sha256.Sum256([]byte(key))
		return "sha256:" + hex.EncodeToString(sum[:])
	}
	return key
}

// explainInvalid says what to do when llama-swap refuses a config for
// what the app's folder sets and its own config sets too: apiKeys and auth
// both, one from each (Require these keys); or a browser sign-in setting
// set differently (TODO item 97).
func explainInvalid(err error) error {
	switch {
	case err == nil:
	case strings.Contains(err.Error(), "apiKeys and auth cannot both be set"):
		return fmt.Errorf("%w. llama-swap's own config and the app's folder both give it API keys, one as apiKeys and one as auth. "+
			"Keep them in one place: move the keys in llama-swap's config to Settings… → API Keys, or turn off Require these keys there", err)
	case strings.Contains(err.Error(), `conflict at "ui.session.`):
		return fmt.Errorf("%w. llama-swap's own config sets how long browsers stay signed in, and so does Settings… → Sign-In, "+
			"differently. Keep it in one place: remove ui.session from llama-swap's config, or set the Sign-In tab to match", err)
	}
	return err
}

// llamaSwapSecrets returns the secrets llama-swap's environment gets in
// mode, by variable: the secret variables, and the API keys llamaSwapKeys
// picks. values are all of them; they can't clash, as only API keys start
// with KeyPrefix.
func llamaSwapSecrets(p prefs.Prefs, values map[string]string, mode keyMode) map[string]string {
	env := llamaSwapKeys(p, values, mode)
	for _, name := range p.SecretEnv {
		env[name] = values[name]
	}
	if p.KeepsSignIn() { // ui.yaml names it (TODO item 97)
		env[prefs.SessionSecretVariable] = values[prefs.SessionSecretVariable]
	}
	return env
}

// llamaSwapKeys returns the API keys, by variable, that llama-swap's
// environment needs in mode: every one with keysEnv, as its apiKeys names
// them; only the app's own otherwise, as the rest are in the authFile.
// values are all of them, by variable.
func llamaSwapKeys(p prefs.Prefs, values map[string]string, mode keyMode) map[string]string {
	env := map[string]string{}
	for _, name := range p.APIKeys {
		if name == p.AppKey() || (mode == keysEnv && !leftOutKey(p, name)) {
			v := prefs.KeyPrefix + name
			env[v] = values[v]
		}
	}
	return env
}

// leftOutKey reports whether llama-swap is denied the API key name with
// keysEnv: a key the app manages and limits, whose limits only an authFile
// can carry. As apiKeys it would have everything, so it isn't given at all
// (a llama-swap older than v281, or one whose version the app can't tell).
func leftOutKey(p prefs.Prefs, name string) bool {
	return p.ManagesAPIKeys() && p.Limited(name) && name != p.AppKey()
}

// leftOut names the keys left out in mode, by variable, for the log.
func leftOut(p prefs.Prefs, mode keyMode) []string {
	var names []string
	if mode == keysEnv {
		for _, name := range p.APIKeys {
			if leftOutKey(p, name) {
				names = append(names, prefs.KeyPrefix+name)
			}
		}
	}
	return names
}

// describeVersion names a llama-swap by its version, for messages.
func describeVersion(v string) string {
	if v == "" {
		return "a llama-swap whose version the app can't tell"
	}
	return "llama-swap " + v
}
