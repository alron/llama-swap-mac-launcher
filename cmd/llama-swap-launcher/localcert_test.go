package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alron/llama-swap-mac-launcher/internal/health"
	"github.com/alron/llama-swap-mac-launcher/internal/localca"
	"github.com/alron/llama-swap-mac-launcher/internal/macos"
	"github.com/alron/llama-swap-mac-launcher/internal/paths"
	"github.com/alron/llama-swap-mac-launcher/internal/prefs"
)

// A renewed certificate is put in use when no request is in flight and no
// model is loaded; with under a week left, loaded models don't hold it
// back; never with Settings open.
func TestRenewalRestart(t *testing.T) {
	month, days := 30*24*time.Hour, 5*24*time.Hour
	for _, tt := range []struct {
		name                 string
		idle, loaded, dialog bool
		left                 time.Duration
		want                 bool
	}{
		{"idle, nothing loaded", true, false, false, month, true},
		{"a model loaded", true, true, false, month, false},
		{"a request in flight", false, false, false, month, false},
		{"a model loaded, under a week left", true, true, false, days, true},
		{"a request in flight, under a week left", false, true, false, days, false},
		{"Settings open", true, false, true, month, false},
	} {
		if got := renewalRestart(tt.idle, tt.loaded, tt.left, tt.dialog); got != tt.want {
			t.Errorf("%s: got %v", tt.name, got)
		}
	}
}

func TestLocalModelLoaded(t *testing.T) {
	for _, tt := range []struct {
		models []health.Model
		want   bool
	}{
		{nil, false},
		{[]health.Model{{ID: "a", State: "stopped"}}, false},
		{[]health.Model{{ID: "a", State: "ready"}}, true},
		{[]health.Model{{ID: "a", State: "starting"}}, true},
		{[]health.Model{{ID: "studio/b", State: "ready", PeerID: "studio"}}, false}, // a peer's: not unloaded by a restart
	} {
		if got := localModelLoaded(health.Snapshot{Models: tt.models}); got != tt.want {
			t.Errorf("%+v: got %v", tt.models, got)
		}
	}
}

func TestExpiryWarnings(t *testing.T) {
	for left, want := range map[time.Duration]int{
		14 * 24 * time.Hour: 14, 10 * 24 * time.Hour: 14, 7 * 24 * time.Hour: 7, 5 * 24 * time.Hour: 7,
		3 * 24 * time.Hour: 3, 30 * time.Hour: 3, 20 * time.Hour: 1, time.Minute: 1, 0: 0, -time.Hour: 0,
	} {
		if got := expiryStep(left); got != want {
			t.Errorf("%v left: step %d, want %d", left, got, want)
		}
	}
	end := time.Date(2027, 3, 19, 12, 0, 0, 0, time.Local)
	for _, tt := range []struct {
		made, newer bool
		err         error
		want        string
	}{
		{true, true, nil, "restarts llama-swap to use it once nothing is loaded"},
		{false, true, nil, "Its files hold a new one"},
		{true, false, macos.ErrEnclaveUnavailable, "couldn't make its next one: this build can't keep keys"},
		{true, false, nil, "makes its next one before then"},
		{false, false, nil, "Renew it"},
	} {
		n := expiryNotice(tt.made, end, 3, tt.newer, tt.err)
		if !strings.Contains(n.body, tt.want) || n.title != "llama-swap's certificate ends on 19 March" || n.timeSensitive {
			t.Errorf("%+v: %+v", tt, n)
		}
	}
	if n := expiryNotice(false, end, 0, false, nil); n.title != "llama-swap's certificate has ended" || !n.timeSensitive {
		t.Errorf("ended: %+v", n)
	}
}

// madeCertificate makes an authority and leaf with a software key, standing
// in for the Secure Enclave's, in dir's store.
func madeCertificate(t *testing.T, dir, host string) (localca.Store, *x509.Certificate, []byte) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ca, err := localca.NewAuthority(key, host, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	certPEM, keyPEM, err := localca.Issue(ca, key, host, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	store := localca.Store{Dir: dir}
	if err := store.SaveAuthority(ca); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveLeaf(certPEM, keyPEM); err != nil {
		t.Fatal(err)
	}
	return store, ca, localca.LeafDER(certPEM)
}

// Links to a llama-swap serving the made certificate: localhost while it
// listens on this Mac only, its name.local otherwise, or the address set.
func TestMadeLinkHost(t *testing.T) {
	_, _, leaf := madeCertificate(t, t.TempDir(), "Studio")
	for _, tt := range []struct {
		listen, linkHost, want string
	}{
		{"127.0.0.1:8443", "", "localhost"},
		{"0.0.0.0:8443", "", "studio.local"},
		{"0.0.0.0:8443", "llama.local", "llama.local"},
	} {
		p := prefs.Prefs{Listen: tt.listen, HTTPS: prefs.HTTPS{On: true, MadeByApp: true, LinkHost: tt.linkHost}}
		if got := linkHost(p, leaf); got != tt.want {
			t.Errorf("%s %q: got %s, want %s", tt.listen, tt.linkHost, got, tt.want)
		}
	}
}

// The HTTPS section's line for the made certificate: what it's for and
// until when, the authority's file for Export and Trust, and a network
// address refused. Run from a test, a build without a team, it also says
// it can't make one.
func TestDescribeMade(t *testing.T) {
	dir := t.TempDir()
	a := &app{paths: paths.Paths{SupportDir: dir}}
	q := macos.HTTPSQuery{On: true, MadeByApp: true, ListenHost: "127.0.0.1", ListenPort: "8443"}
	r := a.describeMade(q, time.Now())
	if !strings.Contains(r.Status, "made when llama-swap starts") || r.Authority != "" || !r.Usable || r.Placeholder != "localhost" {
		t.Errorf("before one's made: %+v", r)
	}
	if teamID == "" && !strings.Contains(r.Status, "This build can't make certificates") {
		t.Errorf("without a team: %+v", r)
	}
	host := macos.LocalHostName()
	madeCertificate(t, filepath.Join(dir, "certificate"), host)
	r = a.describeMade(q, time.Now())
	if !strings.Contains(r.Status, "renewed 30 days before") || r.Authority == "" || !strings.Contains(r.Status, "Open llama-swap UI: https://localhost:8443/ui") {
		t.Errorf("made: %+v", r)
	}
	q.ListenHost = "192.168.1.20"
	if r = a.describeMade(q, time.Now()); r.Usable || !r.Problem || !strings.Contains(r.Status, "not 192.168.1.20") {
		t.Errorf("on a network address: %+v", r)
	}
}

// Choosing the made certificate, or going back to the files, restarts
// llama-swap; the files' paths don't matter while it's chosen.
func TestRestartForCertificateChoice(t *testing.T) {
	own := prefs.Prefs{Listen: "0.0.0.0:8443", HTTPS: prefs.HTTPS{On: true, Certificate: "/c/a.crt", Key: "/c/a.key"}}
	made := own
	made.HTTPS.MadeByApp = true
	if !restartNeeded(own, made) || !restartNeeded(made, own) {
		t.Error("switching certificates needs no restart")
	}
	other := made
	other.HTTPS.Certificate = "/c/b.crt"
	if restartNeeded(made, other) {
		t.Error("the unused files' path restarts llama-swap")
	}
}

// A build without a team can't reach the Secure Enclave, so Save refuses
// the made certificate there, rather than a start failing later.
func TestMadeNeedsTheEnclave(t *testing.T) {
	_, err := httpsFrom(macos.PreferencesForm{HTTPS: true, HTTPSMadeByApp: true})
	if teamID == "" && (!errors.As(err, new(httpsError)) || !strings.Contains(err.Error(), macos.ErrEnclaveUnavailable.Error())) {
		t.Errorf("without a team: %v", err)
	}
	if _, err := httpsFrom(macos.PreferencesForm{HTTPS: false, HTTPSMadeByApp: true}); err != nil {
		t.Errorf("with HTTPS off: %v", err)
	}
}
