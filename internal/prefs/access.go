package prefs

// What an API key may use (TODO item 96), as llama-swap's grants in its
// authFile (v281 on): every key has everything (root) unless the
// preferences limit it.

import (
	"fmt"
	"maps"
	"slices"
)

// KeyAccess is what a limited API key may use. Each field is one of
// llama-swap's grants; a key with none would be refused, so a limited key
// has at least one.
type KeyAccess struct {
	// Operator is the web UI, /api/*, the logs, /metrics and /running:
	// signing in to the UI, unloading, pausing, and reading the logs.
	Operator bool `json:"operator,omitempty"`
	// Inference is the models through the API (/v1/…), and Upstream the
	// model servers directly (/upstream/…), each only for the models a
	// pattern in Models matches.
	Inference bool `json:"inference,omitempty"`
	Upstream  bool `json:"upstream,omitempty"`
	// Models are the patterns of the models Inference and Upstream reach,
	// as llama-swap matches them: * within one /-separated part of a
	// model's ID, ** across them, so ** is every model, and a peer's are
	// <peer>/<model>. They're kept without either, but not written.
	Models []string `json:"models,omitempty"`
}

// ReachesModels reports whether the key uses models, so Models applies.
func (a KeyAccess) ReachesModels() bool { return a.Inference || a.Upstream }

// Limited reports whether the API key name has less than everything.
func (p Prefs) Limited(name string) bool {
	_, ok := p.APIKeyAccess[name]
	return ok
}

// LimitsKeys reports whether any API key has less than everything.
func (p Prefs) LimitsKeys() bool {
	return slices.ContainsFunc(p.APIKeys, p.Limited)
}

// checkAccess checks APIKeyAccess against the API keys: each entry is for
// one of them, not the app's own, which reads events and logs and unloads,
// and gives the key something to use.
func (p Prefs) checkAccess() error {
	for _, name := range slices.Sorted(maps.Keys(p.APIKeyAccess)) {
		a := p.APIKeyAccess[name]
		switch {
		case !slices.Contains(p.APIKeys, name):
			return fmt.Errorf("apiKeyAccess: %s isn't one of the API keys", name)
		case name == p.AppKey():
			return fmt.Errorf("apiKeyAccess: %s is the key the app uses, which keeps everything", KeyPrefix+name)
		case !a.Operator && !a.ReachesModels():
			return fmt.Errorf("apiKeyAccess: %s has nothing it may use. Tick something, or give it everything", KeyPrefix+name)
		case a.ReachesModels() && len(a.Models) == 0:
			return fmt.Errorf("apiKeyAccess: %s can't reach any model. List the models it may use, or ** for all of them", KeyPrefix+name)
		}
		for i, m := range a.Models {
			switch {
			case !UsableModelID(m):
				return fmt.Errorf("apiKeyAccess: %s's model pattern %q can't be used: no spaces at either end, no control characters or ${, "+
					"and at most %d characters", KeyPrefix+name, m, MaxModelID)
			case slices.Contains(a.Models[:i], m):
				return fmt.Errorf("apiKeyAccess: %s lists the model pattern %q twice", KeyPrefix+name, m)
			}
		}
	}
	return nil
}
