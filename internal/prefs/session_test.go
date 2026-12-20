package prefs

import (
	"slices"
	"strings"
	"testing"
)

func minutes(n int) *int { return &n }

// The lifetimes are checked as llama-swap checks them (v285's
// ui_session.go): 0 or at least 5 minutes, and a session's whole life no
// shorter than its idle timeout, defaults included.
func TestCheckUISession(t *testing.T) {
	for _, tt := range []struct {
		name string
		s    UISession
		want string // part of the error, or "" for none
	}{
		{"defaults", UISession{}, ""},
		{"shortest", UISession{TTLMinutes: minutes(5), MaxLifetimeMinutes: minutes(5)}, ""},
		{"never", UISession{TTLMinutes: minutes(0), MaxLifetimeMinutes: minutes(0)}, ""},
		{"idle too short", UISession{TTLMinutes: minutes(4)}, "ttlMinutes is 4"},
		{"life too short", UISession{MaxLifetimeMinutes: minutes(1)}, "maxLifetimeMinutes is 1"},
		{"negative", UISession{TTLMinutes: minutes(-5)}, "ttlMinutes is -5"},
		// The default idle timeout, 7 days, is longer than a 1-day life.
		{"life under the default idle", UISession{MaxLifetimeMinutes: minutes(24 * 60)}, "1 day, is shorter than its idle timeout, 7 days"},
		{"idle over the default life", UISession{TTLMinutes: minutes(60 * 24 * 60)}, "30 days, is shorter than its idle timeout, 60 days"},
		{"no idle timeout, any life", UISession{TTLMinutes: minutes(0), MaxLifetimeMinutes: minutes(5)}, ""},
		{"no limit, any idle", UISession{TTLMinutes: minutes(365 * 24 * 60), MaxLifetimeMinutes: minutes(0)}, ""},
	} {
		err := Prefs{UISession: tt.s}.Validate()
		switch {
		case tt.want == "" && err != nil:
			t.Errorf("%s: %v", tt.name, err)
		case tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want) || !strings.HasPrefix(err.Error(), "uiSession: ")):
			t.Errorf("%s: got %v, want an error with %q", tt.name, err, tt.want)
		}
	}
}

// The variable that carries the secret is an API key's name with the
// prefix, so that key is refused.
func TestSessionSecretNameReserved(t *testing.T) {
	err := Prefs{APIKeys: []string{"UI_SESSION_SECRET"}}.Validate()
	if err == nil || !strings.Contains(err.Error(), "Sign-In") {
		t.Errorf("got %v, want the name refused", err)
	}
	if SessionSecretVariable != "LLSL_UI_SESSION_SECRET" {
		t.Errorf("the variable is %s", SessionSecretVariable)
	}
}

func TestCheckSessionSecret(t *testing.T) {
	for _, tt := range []struct {
		secret string
		ok     bool
	}{
		{strings.Repeat("a", 32), true},
		{strings.Repeat("a", 31), false},
		{"G/G0uEaalcyRKHtt5RumWO5DOt+BU7Z2Kq9cX0mJ4tE=", true}, // as Generate makes them
		{strings.Repeat("a", 32) + "\n", false},
		{strings.Repeat("a", 32) + "${env.X}", false},
		{strings.Repeat(`"\`, 16), true}, // llama-swap escapes these for a quoted string
	} {
		if err := CheckSessionSecret(tt.secret); (err == nil) != tt.ok {
			t.Errorf("%q: got %v, want ok %v", tt.secret, err, tt.ok)
		}
	}
}

func TestDescribeAndWriteMinutes(t *testing.T) {
	for _, tt := range []struct {
		m             int
		words, config string
	}{
		{0, "never", "0s"},
		{5, "5 minutes", "5m"},
		{60, "1 hour", "1h"},
		{90, "90 minutes", "90m"},
		{24 * 60, "1 day", "24h"},
		{7 * 24 * 60, "7 days", "168h"},
		{365 * 24 * 60, "365 days", "8760h"},
		{25 * 60, "25 hours", "25h"},
	} {
		if got := DescribeMinutes(tt.m); got != tt.words {
			t.Errorf("DescribeMinutes(%d) = %q, want %q", tt.m, got, tt.words)
		}
		if got := SessionDuration(tt.m); got != tt.config {
			t.Errorf("SessionDuration(%d) = %q, want %q", tt.m, got, tt.config)
		}
	}
}

// The sliders' stops go up, start at the shortest llama-swap takes, and
// include both defaults, which the dialog shows when nothing's set.
func TestSessionStops(t *testing.T) {
	if !slices.IsSorted(SessionStops) || SessionStops[0] != MinSessionMinutes {
		t.Errorf("stops %v", SessionStops)
	}
	for _, d := range []int{DefaultSessionTTL, DefaultSessionMaxLifetime} {
		if !slices.Contains(SessionStops, d) {
			t.Errorf("no stop at the default %d", d)
		}
	}
}

// KeepsSignIn needs the managed folder, which gives llama-swap the secret.
func TestKeepsSignIn(t *testing.T) {
	p := Prefs{UISession: UISession{KeepSignedIn: true}}
	if p.KeepsSignIn() {
		t.Error("kept without the managed folder")
	}
	p.ConfigDirMode = ConfigDirManaged
	if !p.KeepsSignIn() {
		t.Error("not kept with the managed folder")
	}
}
