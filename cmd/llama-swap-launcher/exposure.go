package main

// Warnings when llama-swap can be used without an API key: the likeliest
// way a user gets hurt is listening beyond this Mac with no keys, or
// adding keys in the app but never to llama-swap's config, which then
// ignores them.

import (
	"net"

	"github.com/alron/llama-swap-mac-launcher/internal/health"
	"github.com/alron/llama-swap-mac-launcher/internal/prefs"
	"github.com/alron/llama-swap-mac-launcher/internal/supervisor"
)

// exposed reports whether llama-swap listening on listen can be reached
// from other machines: every interface, or an address that isn't loopback.
func exposed(listen string) bool {
	host, _, err := net.SplitHostPort(listen)
	if err != nil {
		return false
	}
	switch host {
	case "", "0.0.0.0", "::":
		return true
	case "localhost":
		return false
	}
	ip := net.ParseIP(host)
	return ip == nil || !ip.IsLoopback() // a host name may resolve anywhere
}

// openWarning says what an unprotected llama-swap risks, when it's worth
// saying: the app has keys that llama-swap isn't asking for, or llama-swap
// listens beyond this Mac with no key at all. A loopback llama-swap with no
// keys is the usual setup, and isn't warned about (the README says what web
// pages can do with it).
func openWarning(p prefs.Prefs, st supervisor.Status, snap health.Snapshot) string {
	if st.State != supervisor.Running || !snap.Healthy || !snap.Open {
		return ""
	}
	switch {
	case len(p.APIKeys) > 0 && p.ManagesAPIKeys():
		// Saved since llama-swap started; the managed file is written at
		// the next start.
		return "llama-swap isn't asking for API keys yet. Restart it, and it will require the app's keys"
	case len(p.APIKeys) > 0:
		return "llama-swap isn't asking for API keys, though the app has some. Turn on Require these keys " +
			`under Settings… → API Keys, or list them in its config as apiKeys: ["${env.` + prefs.KeyPrefix + `NAME}"]`
	case exposed(st.Listen):
		return "llama-swap is open to the network without an API key: anyone who can reach this Mac " +
			"can use it, unload its models and read its logs. Add a key under Settings… → API Keys"
	}
	return ""
}

// stopsRequiringKeys reports whether going from old to p stops llama-swap
// requiring the app's keys while it listens beyond this Mac: they were in
// the managed folder, and won't be. Its own config may list them too, so
// the Save is confirmed rather than refused.
func stopsRequiringKeys(old, p prefs.Prefs) bool {
	required := func(q prefs.Prefs) bool { return q.ManagesAPIKeys() && len(q.APIKeys) > 0 }
	return exposed(p.ListenAddr()) && required(old) && !required(p)
}

// opensWithUnlistedKeys reports whether going from old to p opens
// llama-swap to other machines while the app has API keys but isn't
// listing them for llama-swap to require. They protect it only if its own
// config lists them, which the app can't see, so the Save is confirmed.
func opensWithUnlistedKeys(old, p prefs.Prefs) bool {
	return exposed(p.ListenAddr()) && !exposed(old.ListenAddr()) && len(p.APIKeys) > 0 && !p.ManagesAPIKeys()
}

// opensWithoutKey reports whether going from old to p opens llama-swap to
// other machines with no API key, so the Save is worth confirming. It's
// asked once, when that starts, not on every Save after.
func opensWithoutKey(old, p prefs.Prefs) bool {
	open := func(q prefs.Prefs) bool { return exposed(q.ListenAddr()) && len(q.APIKeys) == 0 }
	return open(p) && !open(old)
}
