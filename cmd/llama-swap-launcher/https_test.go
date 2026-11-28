package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alron/llama-swap-mac-launcher/internal/macos"
	"github.com/alron/llama-swap-mac-launcher/internal/prefs"
	"github.com/alron/llama-swap-mac-launcher/internal/supervisor"
)

// wildcard makes a certificate for *.home.example.com, returning its DER.
func wildcard(t *testing.T) []byte {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "*.home.example.com"},
		DNSNames: []string{"*.home.example.com", "home.example.com"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

// TODO item 35: llama-swap is reached at its local address over HTTPS by the
// app, and at a name the certificate covers by the browser.
func TestHTTPSURLs(t *testing.T) {
	leaf := wildcard(t)
	p := prefs.Prefs{Listen: "0.0.0.0:8443", HTTPS: prefs.HTTPS{On: true, Certificate: "/c/a.crt", Key: "/c/a.key"}}
	st := supervisor.Status{State: supervisor.Running, Listen: "0.0.0.0:8443", Certificate: leaf}
	if got := baseURL(st); got != "https://127.0.0.1:8443" {
		t.Errorf("baseURL: %q", got)
	}
	if got := baseURL(supervisor.Status{Listen: "0.0.0.0:8080"}); got != "http://127.0.0.1:8080" {
		t.Errorf("baseURL over HTTP: %q", got)
	}
	// Whatever this Mac is called, the link's host is one the certificate
	// covers: its short name under the wildcard's domain, or the plain name.
	cert, _ := x509.ParseCertificate(leaf)
	host := linkHost(p, leaf)
	if cert.VerifyHostname(host) != nil || uiURL(p, st) != "https://"+host+":8443/ui" {
		t.Errorf("uiURL: %q, host %q", uiURL(p, st), host)
	}
	p.HTTPS.LinkHost = "llama.example.org"
	if got := uiURL(p, st); got != "https://llama.example.org:8443/ui" {
		t.Errorf("uiURL with an address for links: %q", got)
	}
	if got := uiURL(prefs.Prefs{Listen: "0.0.0.0:8080"}, supervisor.Status{Listen: "0.0.0.0:8080"}); got != "http://127.0.0.1:8080/ui" {
		t.Errorf("uiURL over HTTP: %q", got)
	}
	first := clientFor(st)
	if first == direct || clientFor(st) != first || clientFor(supervisor.Status{}) != direct {
		t.Error("clientFor: HTTPS needs its own client, kept while the certificate is the same")
	}
}

func TestHTTPSRestartAndLaunch(t *testing.T) {
	p := prefs.Prefs{Listen: "0.0.0.0:8443", Binary: "/b", Config: "/c"}
	on := p
	on.HTTPS = prefs.HTTPS{On: true, Certificate: "/pool/a.crt", Key: "/pool/a.key"}
	if !restartNeeded(p, on) {
		t.Error("turning HTTPS on needs llama-swap restarted")
	}
	other := on
	other.HTTPS.Certificate = "/pool/b.crt"
	if !restartNeeded(on, other) {
		t.Error("another certificate needs llama-swap restarted")
	}
	link := on
	link.HTTPS.LinkHost = "x.example.com"
	if restartNeeded(on, link) {
		t.Error("the address for links isn't llama-swap's")
	}
	off := p
	off.HTTPS = prefs.HTTPS{Certificate: "/pool/b.crt"}
	if restartNeeded(p, off) {
		t.Error("a file chosen with HTTPS off changes nothing llama-swap runs with")
	}
	// The certificate and key may be on the disk that mounts late (item 91).
	if got := launchFiles(on); !slices.Equal(got, []string{"/b", "/c", "/pool/a.crt", "/pool/a.key"}) {
		t.Errorf("launchFiles: %q", got)
	}
	if got := launchFiles(off); !slices.Equal(got, []string{"/b", "/c"}) {
		t.Errorf("launchFiles with HTTPS off: %q", got)
	}
}

// The General tab shows the listen address as two fields, and Save makes
// them one again (TODO item 35).
func TestListenFields(t *testing.T) {
	for _, tt := range []struct {
		listen, host, port string
	}{
		{"", "", ""},
		{"127.0.0.1:8080", "127.0.0.1", "8080"},
		{"0.0.0.0:8443", "0.0.0.0", "8443"},
		{":8080", "0.0.0.0", "8080"},
		{"[::]:8443", "::", "8443"},
	} {
		if host, port := splitListen(tt.listen); host != tt.host || port != tt.port {
			t.Errorf("splitListen(%q) = %q, %q", tt.listen, host, port)
		}
	}
	for _, tt := range []struct {
		host, port string
		https      bool
		want       string
	}{
		{"", "", false, ""},
		{"", "", true, ""},
		{"0.0.0.0", "", false, "0.0.0.0:8080"},
		{"0.0.0.0", "", true, "0.0.0.0:8443"},
		{"", "9000", false, "127.0.0.1:9000"},
		{" 192.168.1.20 ", " 8443 ", true, "192.168.1.20:8443"},
		{"::", "8443", true, "[::]:8443"},
		{"[::]", "8443", true, "[::]:8443"},
	} {
		if got := joinListen(tt.host, tt.port, tt.https); got != tt.want {
			t.Errorf("joinListen(%q, %q, %v) = %q, want %q", tt.host, tt.port, tt.https, got, tt.want)
		}
	}
}

// Save checks the pair as llama-swap will, and HTTPS only beyond this Mac;
// the status line follows the fields.
func TestHTTPSFromForm(t *testing.T) {
	dir := t.TempDir()
	certPath, keyPath := writePair(t, dir)
	good := macos.PreferencesForm{ListenHost: "0.0.0.0", ListenPort: "8443", HTTPS: true, HTTPSCertificate: certPath, HTTPSKey: keyPath}
	p, _, err := prefsFrom(good)
	if err != nil || !p.HTTPS.On || p.Listen != "0.0.0.0:8443" {
		t.Fatalf("a good pair: %+v, %v", p.HTTPS, err)
	}
	for name, f := range map[string]macos.PreferencesForm{
		"this Mac only":  {ListenHost: "127.0.0.1", ListenPort: "8443", HTTPS: true, HTTPSCertificate: certPath, HTTPSKey: keyPath},
		"default listen": {HTTPS: true, HTTPSCertificate: certPath, HTTPSKey: keyPath},
		"no key":         {ListenHost: "0.0.0.0", HTTPS: true, HTTPSCertificate: certPath},
		"key as cert":    {ListenHost: "0.0.0.0", HTTPS: true, HTTPSCertificate: keyPath, HTTPSKey: keyPath},
		"missing file":   {ListenHost: "0.0.0.0", HTTPS: true, HTTPSCertificate: filepath.Join(dir, "none.crt"), HTTPSKey: keyPath},
	} {
		if _, _, err := prefsFrom(f); !errors.As(err, new(httpsError)) {
			t.Errorf("%s: %v, want an HTTPS error, so the dialog comes back on Security", name, err)
		}
	}

	r := describeHTTPS(macos.HTTPSQuery{On: true, Certificate: certPath, Key: keyPath, ListenHost: "0.0.0.0", ListenPort: "8443"})
	if !r.Usable || r.Problem || !strings.Contains(r.Status, "*.home.example.com, home.example.com, from Test, valid until") ||
		!strings.Contains(r.Status, "Open llama-swap UI: https://"+r.Placeholder+":8443/ui") {
		t.Errorf("a good pair: %+v", r)
	}
	r = describeHTTPS(macos.HTTPSQuery{On: true, Certificate: certPath, Key: keyPath, LinkHost: "other.example.org", ListenHost: "0.0.0.0"})
	if !strings.Contains(r.Status, "https://other.example.org:8443/ui") || !strings.Contains(r.Status, "doesn't name other.example.org") {
		t.Errorf("an address the certificate doesn't cover: %+v", r)
	}
	r = describeHTTPS(macos.HTTPSQuery{On: true, Certificate: certPath, Key: keyPath})
	if r.Usable || !r.Problem || !strings.Contains(r.Status, "can't name 127.0.0.1") {
		t.Errorf("this Mac only: %+v", r)
	}
	r = describeHTTPS(macos.HTTPSQuery{ListenHost: "0.0.0.0"})
	if !r.Usable || r.Problem || r.Status != "" {
		t.Errorf("off, no files: %+v", r)
	}
	r = describeHTTPS(macos.HTTPSQuery{On: true, Certificate: keyPath, Key: keyPath, ListenHost: "0.0.0.0"})
	if !r.Problem || !strings.Contains(r.Status, "has no certificate in it") {
		t.Errorf("not a pair: %+v", r)
	}
}

// writePair writes a wildcard certificate, alone, and its key.
func writePair(t *testing.T, dir string) (certPath, keyPath string) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "*.home.example.com", Organization: []string{"Test"}},
		Issuer: pkix.Name{Organization: []string{"Test"}}, DNSNames: []string{"*.home.example.com", "home.example.com"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, _ := x509.MarshalPKCS8PrivateKey(key)
	certPath, keyPath = filepath.Join(dir, "a.crt"), filepath.Join(dir, "a.key")
	os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
	os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0o600)
	return certPath, keyPath
}
