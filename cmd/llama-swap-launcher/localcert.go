package main

// llama-swap's HTTPS certificate, kept current (TODO item 95, beta): the
// one the app makes, from its own local authority, whose key is in the
// Secure Enclave, renewed before it ends; and the user's own files,
// watched for a renewal on disk. Either way llama-swap reads its
// certificate only when it starts, so a new one takes a restart.

import (
	"bytes"
	"crypto/x509"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/alron/llama-swap-mac-launcher/internal/certs"
	"github.com/alron/llama-swap-mac-launcher/internal/health"
	"github.com/alron/llama-swap-mac-launcher/internal/localca"
	"github.com/alron/llama-swap-mac-launcher/internal/macos"
	"github.com/alron/llama-swap-mac-launcher/internal/prefs"
	"github.com/alron/llama-swap-mac-launcher/internal/supervisor"
)

const (
	// certPoll is how often the app looks at the certificate: whether the
	// one it makes is due for renewal, whether the user's own files have
	// changed, and whether a new one can be put in use.
	certPoll = time.Hour
	// lastDays is when a renewal stops waiting for a moment with no model
	// loaded, and takes the first with no request in flight.
	lastDays = 7 * 24 * time.Hour
	// warnBefore is how long before the running certificate ends the
	// notices about it begin.
	warnBefore = 14 * 24 * time.Hour
)

// The notices' ids.
const (
	noticeCertChanged  = "certificate-changed"
	noticeCertExpiring = "certificate-expiring"
	noticeCertRenewed  = "certificate-renewed"
)

// certState is what the certificate watch remembers between looks.
type certState struct {
	mu sync.Mutex // also serialises making the certificate
	// notifiedChange is the user's own files' certificate (DER) last
	// noticed as changed, and warned the running certificate's, with the
	// days left last warned of, so each is said once.
	notifiedChange []byte
	warned         []byte
	warnedDays     int
}

// enclaveGroup and enclaveTag find the local authority's key in the
// Secure Enclave: the app's own keychain access group, which its
// entitlements claim (packaging/entitlements.sh), so dev and release
// builds keep their own. A build without a team (ad-hoc) has none.
func enclaveGroup() string { return teamID + "." + bundleID }
func enclaveTag() string   { return bundleID + ".local-authority" }

func (a *app) certStore() localca.Store {
	return localca.Store{Dir: a.paths.CertificateDir()}
}

// localCertificate makes sure the app's local authority and llama-swap's
// certificate from it are there and current, making what isn't, and
// returns where they are. A new authority is needed the first time, when
// its key isn't in this Mac's Secure Enclave (a backup restored to
// another Mac), and when it has ended; clients then trust the new one.
func (a *app) localCertificate(now time.Time) (localca.Store, error) {
	a.cert.mu.Lock()
	defer a.cert.mu.Unlock()
	store := a.certStore()
	if teamID == "" {
		return store, macos.ErrEnclaveUnavailable
	}
	key, err := macos.OpenEnclaveKey(enclaveGroup(), enclaveTag(), true)
	if err != nil {
		return store, err
	}
	host := macos.LocalHostName()
	ca, _, err := store.Authority()
	why := ""
	switch {
	case errors.Is(err, localca.ErrNone):
		why = "the first"
	case err != nil:
		why = "the last one's certificate doesn't read (" + err.Error() + ")"
	case !localca.SameKey(ca, key):
		why = "the last one's key isn't in this Mac's Secure Enclave, so clients that trusted it must trust this one instead"
	case !now.Before(ca.NotAfter):
		why = "the last one ended on " + ca.NotAfter.Local().Format("2 January 2006") + ", so clients must trust this one instead"
	}
	if why != "" {
		if ca, err = localca.NewAuthority(key, host, now); err != nil {
			return store, err
		}
		if err := store.SaveAuthority(ca); err != nil {
			return store, err
		}
		a.sup.Logf("made a local certificate authority, %s: %s", ca.Subject.CommonName, why)
	}
	certPEM, keyPEM, err := store.Leaf()
	if err != nil {
		return store, err
	}
	if why := localca.Renewal(certPEM, keyPEM, ca, host, now); why != "" {
		if certPEM == nil && keyPEM == nil {
			why = "the first"
		}
		if certPEM, keyPEM, err = localca.Issue(ca, key, host, now); err != nil {
			return store, err
		}
		if err := store.SaveLeaf(certPEM, keyPEM); err != nil {
			return store, err
		}
		dns, _ := localca.Names(host)
		a.sup.Logf("made llama-swap's certificate for %s, until %s: %s", strings.Join(dns, ", "),
			now.Add(localca.LeafLifetime).Local().Format("2 January 2006"), why)
	}
	return store, nil
}

// httpsFiles are the certificate and key llama-swap is given: the app's,
// made or renewed first if need be, or the user's own.
func (a *app) httpsFiles(p prefs.Prefs) (cert, key string, err error) {
	if !p.HTTPS.MadeByApp {
		return p.CertificatePath(), p.KeyPath(), nil
	}
	store, err := a.localCertificate(time.Now())
	if err != nil {
		return "", "", fmt.Errorf("the app couldn't make llama-swap's certificate: %w", err)
	}
	return store.CertificatePath(), store.KeyPath(), nil
}

// startCertificateWatch looks at the certificate every certPoll, and once
// soon after launch.
func (a *app) startCertificateWatch() {
	go func() {
		time.Sleep(time.Minute)
		a.lookAtCertificate()
		for range time.Tick(certPoll) {
			a.lookAtCertificate()
		}
	}()
}

// lookAtCertificate renews the app's certificate when it's due, notices
// the user's own files changing, warns as the running certificate's end
// nears, and restarts llama-swap into a renewed certificate of the app's
// when that's due (renewalRestart).
func (a *app) lookAtCertificate() {
	p := a.currentPrefs()
	st := a.sup.Status()
	if !p.HTTPS.On {
		return
	}
	now := time.Now()
	var onDisk []byte
	var renewErr error
	if p.HTTPS.MadeByApp {
		if _, renewErr = a.localCertificate(now); renewErr != nil {
			a.sup.Logf("couldn't renew llama-swap's certificate: %v", renewErr)
		}
		certPEM, _, _ := a.certStore().Leaf()
		onDisk = localca.LeafDER(certPEM)
	} else if info, err := certs.Load(p.CertificatePath(), p.KeyPath(), now); err == nil {
		onDisk = info.Leaf.Raw
	}
	if st.State != supervisor.Running || !st.HTTPS() {
		return
	}
	running, err := x509.ParseCertificate(st.Certificate)
	if err != nil {
		return
	}
	newer := onDisk != nil && !bytes.Equal(onDisk, st.Certificate)
	a.warnExpiry(p, running, newer, renewErr, now)
	switch {
	case !newer:
	case !p.HTTPS.MadeByApp:
		a.offerNewFiles(onDisk)
	case renewalRestart(a.idle(), a.modelLoaded(), running.NotAfter.Sub(now), a.inDialog.Load()):
		a.sup.Logf("restarting llama-swap to use its new certificate")
		a.restartLlamaSwap()
		if after := a.sup.Status(); after.State == supervisor.Running && bytes.Equal(after.Certificate, onDisk) {
			a.postEvent(noticeCertRenewed, notice{
				title: "llama-swap restarted with its new certificate",
				body:  "The app renewed the certificate it makes, and restarted llama-swap to use it while nothing was running.",
			})
		}
	}
}

// renewalRestart decides whether to restart llama-swap now, to use a
// renewed certificate of the app's (the maintainer, 2026-12-19): when it
// has no request in flight and no model loaded, so nothing is unloaded;
// failing that, once the running certificate has less than lastDays left,
// at the first moment with no request in flight. Never with Settings
// open.
func renewalRestart(idle, loaded bool, left time.Duration, dialog bool) bool {
	return idle && !dialog && (!loaded || left < lastDays)
}

// modelLoaded reports whether llama-swap has a model of this Mac's loaded,
// or loading: a restart would unload it.
func (a *app) modelLoaded() bool {
	st := a.sup.Status()
	snap, ok := a.healthFor(st.Pid)
	return ok && localModelLoaded(snap)
}

func localModelLoaded(snap health.Snapshot) bool {
	for _, m := range snap.Models {
		if m.PeerID == "" && m.State != "stopped" && m.State != "" {
			return true
		}
	}
	return false
}

// offerNewFiles says, once per certificate, that the user's own files
// hold a new one, which llama-swap uses once it restarts: the app doesn't
// restart it by itself for those. A click offers the restart.
func (a *app) offerNewFiles(der []byte) {
	a.cert.mu.Lock()
	seen := bytes.Equal(a.cert.notifiedChange, der)
	a.cert.notifiedChange = der
	a.cert.mu.Unlock()
	if seen {
		return
	}
	until := ""
	if c, err := x509.ParseCertificate(der); err == nil {
		until = ", until " + c.NotAfter.Local().Format("2 January 2006")
	}
	a.sup.Logf("llama-swap's certificate files hold a new certificate%s; it uses it once it restarts", until)
	a.postEvent(noticeCertChanged, notice{
		title: "llama-swap's certificate files changed",
		body:  "They hold a new certificate" + until + ". llama-swap uses it once it restarts: click to restart it now.",
	})
}

// confirmNewFiles answers a click on noticeCertChanged.
func (a *app) confirmNewFiles() {
	if macos.Confirm("Restart llama-swap with its new certificate?",
		"llama-swap reads its certificate only when it starts. Restarting unloads the models it has loaded.",
		"Restart Now", "Later") {
		a.restartLlamaSwap()
	}
}

// warnExpiry posts a notice as the running certificate's end nears, once
// for each of 14, 7, 3 and 1 days left, and when it's ended; newer means
// a new certificate is waiting for a restart, and renewErr why the app's
// couldn't be renewed.
func (a *app) warnExpiry(p prefs.Prefs, running *x509.Certificate, newer bool, renewErr error, now time.Time) {
	left := running.NotAfter.Sub(now)
	if left > warnBefore {
		return
	}
	days := expiryStep(left)
	a.cert.mu.Lock()
	said := bytes.Equal(a.cert.warned, running.Raw) && a.cert.warnedDays == days
	a.cert.warned, a.cert.warnedDays = running.Raw, days
	a.cert.mu.Unlock()
	if said {
		return
	}
	n := expiryNotice(p.HTTPS.MadeByApp, running.NotAfter, days, newer, renewErr)
	a.sup.Logf("%s. %s", n.title, n.body)
	a.postEvent(noticeCertExpiring, n)
}

// expiryStep is the step of a warning with left until the end: 14, 7, 3,
// 1, or 0 once it's ended.
func expiryStep(left time.Duration) int {
	for _, d := range []int{1, 3, 7, 14} {
		if left <= time.Duration(d)*24*time.Hour {
			if left <= 0 {
				return 0
			}
			return d
		}
	}
	return 14
}

func expiryNotice(made bool, end time.Time, days int, newer bool, renewErr error) notice {
	title := "llama-swap's certificate ends on " + end.Local().Format("2 January")
	if days == 0 {
		title = "llama-swap's certificate has ended"
	}
	var body string
	switch {
	case newer && made:
		body = "The app has made its next one, and restarts llama-swap to use it once nothing is loaded, " +
			"or in its last week once no request is in flight."
	case newer:
		body = "Its files hold a new one: restart llama-swap to use it."
	case made && renewErr != nil:
		body = "The app couldn't make its next one: " + renewErr.Error() + "."
	case made:
		body = "The app makes its next one before then."
	default:
		body = "Renew it, then restart llama-swap, which reads it only when it starts."
	}
	return notice{title: title, body: body, timeSensitive: days <= 1}
}

// madeLinkHost is the name in links to a llama-swap serving the app's
// certificate: localhost while it listens on this Mac only, otherwise
// this Mac's name.local, which the certificate names and other machines
// on the network reach.
func madeLinkHost(p prefs.Prefs, leaf []byte) string {
	if !prefs.LoopbackOnly(p.ListenAddr()) {
		if cert, err := x509.ParseCertificate(leaf); err == nil {
			for _, name := range cert.DNSNames {
				if strings.HasSuffix(name, ".local") {
					return name
				}
			}
		}
	}
	return "localhost"
}
