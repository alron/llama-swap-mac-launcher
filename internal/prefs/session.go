package prefs

import (
	"fmt"
	"strings"
)

// UISession is how long a browser stays signed in to llama-swap's web UI,
// and whether a sign-in outlasts llama-swap's restarts: its ui.session
// (v285; TODO item 97), written to the managed config folder, so it
// applies only with ConfigDirManaged. Only written once something's set,
// so a file without it is one an older app, which refuses keys it doesn't
// know, still reads.
type UISession struct {
	// TTLMinutes ends a session unused this long; 0, never. Nil keeps
	// llama-swap's default, DefaultSessionTTL, which isn't written to its
	// config, so it can't clash with the user's own.
	TTLMinutes *int `json:"ttlMinutes,omitempty"`
	// MaxLifetimeMinutes ends a session this long after signing in,
	// however much it's used; 0, never. Nil keeps DefaultSessionMaxLifetime.
	MaxLifetimeMinutes *int `json:"maxLifetimeMinutes,omitempty"`
	// KeepSignedIn gives llama-swap a secret to seal its session cookies
	// with, so browsers stay signed in when it restarts; without one it
	// makes a new key each start. The secret is in the login keychain,
	// never here, as SessionSecretVariable.
	KeepSignedIn bool `json:"keepSignedIn,omitempty"`
}

// llama-swap's defaults for ui.session's ttl and maxLifetime (v285), in
// minutes, which the Settings dialog shows when they aren't set; and the
// shortest it takes besides 0, since its UI renews a session at most once
// a minute.
const (
	DefaultSessionTTL         = 7 * 24 * 60
	DefaultSessionMaxLifetime = 30 * 24 * 60
	MinSessionMinutes         = 5
)

// SessionStops are the lifetimes the Settings dialog's sliders move
// between, in minutes: 5, 15 and 30 minutes; 1, 2, 6 and 12 hours; 1, 2,
// 3, 7, 14 and 30 days; 60, 90, 180 and 365 days. Both defaults are
// among them. A value set by hand may be any other of at least
// MinSessionMinutes.
var SessionStops = []int{
	5, 15, 30,
	60, 2 * 60, 6 * 60, 12 * 60,
	24 * 60, 2 * 24 * 60, 3 * 24 * 60, 7 * 24 * 60, 14 * 24 * 60, 30 * 24 * 60,
	60 * 24 * 60, 90 * 24 * 60, 180 * 24 * 60, 365 * 24 * 60,
}

// SessionSecretVariable carries the session secret to llama-swap, whose
// config names it as "${env.LLSL_UI_SESSION_SECRET}", and names it in the
// keychain. It starts with KeyPrefix, so it can't clash with a secret
// variable, and the API key whose variable it would be is refused.
const SessionSecretVariable = KeyPrefix + sessionKeyName

const sessionKeyName = "UI_SESSION_SECRET"

// MinSessionSecret is the shortest secret llama-swap takes, in bytes.
const MinSessionSecret = 32

// ManagesUISession reports whether the app writes ui.session into
// llama-swap's config: the managed folder is in use.
func (p Prefs) ManagesUISession() bool {
	return p.ConfigDirSetting() == ConfigDirManaged
}

// KeepsSignIn reports whether llama-swap is given the session secret.
func (p Prefs) KeepsSignIn() bool {
	return p.ManagesUISession() && p.UISession.KeepSignedIn
}

// TTL is the idle timeout in minutes as llama-swap takes it, its default
// when it isn't set; 0 means never.
func (s UISession) TTL() int {
	return orDefault(s.TTLMinutes, DefaultSessionTTL)
}

// MaxLifetime is a session's whole life in minutes, likewise.
func (s UISession) MaxLifetime() int {
	return orDefault(s.MaxLifetimeMinutes, DefaultSessionMaxLifetime)
}

func orDefault(v *int, def int) int {
	if v == nil {
		return def
	}
	return *v
}

// checkUISession checks the lifetimes as llama-swap would (its
// internal/config/ui_session.go): each 0, or at least MinSessionMinutes,
// and a session's whole life no shorter than its idle timeout.
func (p Prefs) checkUISession() error {
	s := p.UISession
	for _, v := range []struct {
		name    string
		minutes *int
	}{{"ttlMinutes", s.TTLMinutes}, {"maxLifetimeMinutes", s.MaxLifetimeMinutes}} {
		if m := v.minutes; m != nil && *m != 0 && *m < MinSessionMinutes {
			return fmt.Errorf("uiSession: %s is %d; it must be 0, for never, or at least %d", v.name, *m, MinSessionMinutes)
		}
	}
	if ttl, max := s.TTL(), s.MaxLifetime(); ttl > 0 && max > 0 && max < ttl {
		return fmt.Errorf("uiSession: a session's longest life, %s, is shorter than its idle timeout, %s",
			DescribeMinutes(max), DescribeMinutes(ttl))
	}
	return nil
}

// CheckSessionSecret checks a session secret as llama-swap takes it: at
// least MinSessionSecret bytes, and on one line, since it's put into its
// config's text. "${" is refused, as in API keys, since llama-swap fills
// in ${…} in its config.
func CheckSessionSecret(secret string) error {
	switch {
	case len(secret) < MinSessionSecret:
		return fmt.Errorf("the secret is %d characters; llama-swap needs at least %d. Generate makes one", len(secret), MinSessionSecret)
	case strings.ContainsAny(secret, "\r\n\x00"):
		return fmt.Errorf("the secret has a line break in it")
	case strings.Contains(secret, "${"):
		return fmt.Errorf("the secret has ${ in it, which llama-swap would try to fill in")
	}
	return nil
}

// DescribeMinutes is a lifetime in words: "never" for 0, then days, hours
// or minutes, whichever divides it.
func DescribeMinutes(m int) string {
	unit := func(n int, one string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %ss", n, one)
	}
	switch {
	case m == 0:
		return "never"
	case m%(24*60) == 0:
		return unit(m/(24*60), "day")
	case m%60 == 0:
		return unit(m/60, "hour")
	}
	return unit(m, "minute")
}

// SessionDuration is a lifetime as llama-swap's config takes it, a Go
// duration: "0s" for never, then whole hours or minutes.
func SessionDuration(m int) string {
	switch {
	case m == 0:
		return "0s"
	case m%60 == 0:
		return fmt.Sprintf("%dh", m/60)
	}
	return fmt.Sprintf("%dm", m)
}
