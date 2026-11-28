package certs

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

type issued struct {
	cert *x509.Certificate
	der  []byte
	key  *ecdsa.PrivateKey
}

// issue makes a certificate from tmpl, signed by parent (or itself).
func issue(t *testing.T, tmpl *x509.Certificate, parent *issued) issued {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, signerCert := key, tmpl
	if parent != nil {
		signer, signerCert = parent.key, parent.cert
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, signerCert, &key.PublicKey, signer)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	return issued{cert, der, key}
}

func ca(name string, serial int64) *x509.Certificate {
	return &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: name, Organization: []string{"Test Authority"}},
		NotBefore: now.AddDate(-1, 0, 0), NotAfter: now.AddDate(10, 0, 0), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign}
}

func leafTmpl(notBefore, notAfter time.Time, names ...string) *x509.Certificate {
	return &x509.Certificate{SerialNumber: big.NewInt(9), Subject: pkix.Name{CommonName: names[0]}, DNSNames: names,
		NotBefore: notBefore, NotAfter: notAfter, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
}

func writePEM(t *testing.T, path string, mode os.FileMode, blocks ...*pem.Block) string {
	t.Helper()
	var b []byte
	for _, block := range blocks {
		b = append(b, pem.EncodeToMemory(block)...)
	}
	if err := os.WriteFile(path, b, mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func keyBlock(t *testing.T, key *ecdsa.PrivateKey) *pem.Block {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return &pem.Block{Type: "PRIVATE KEY", Bytes: der}
}

func certBlock(i issued) *pem.Block { return &pem.Block{Type: "CERTIFICATE", Bytes: i.der} }

// A wildcard certificate from an intermediate, as public authorities issue
// them, with its bundle and its file alone.
func TestLoad(t *testing.T) {
	dir := t.TempDir()
	root := issue(t, ca("Test Root", 1), nil)
	inter := issue(t, ca("Test Intermediate", 2), &root)
	leaf := issue(t, leafTmpl(now.AddDate(0, -1, 0), now.AddDate(1, 0, 0), "*.home.example.com", "home.example.com"), &inter)
	bundle := writePEM(t, filepath.Join(dir, "bundle.crt"), 0o644, certBlock(leaf), certBlock(inter))
	alone := writePEM(t, filepath.Join(dir, "alone.crt"), 0o644, certBlock(leaf))
	key := writePEM(t, filepath.Join(dir, "key.pem"), 0o600, keyBlock(t, leaf.key))

	info, err := Load(bundle, key, now)
	if err != nil {
		t.Fatal(err)
	}
	if info.Chain != 2 || info.Issuer() != "Test Authority" || info.SelfSigned() || info.KeyMode != 0o600 {
		t.Errorf("bundle: chain %d, issuer %q, self-signed %v, key mode %o", info.Chain, info.Issuer(), info.SelfSigned(), info.KeyMode)
	}
	if got := strings.Join(info.Names(), " "); got != "*.home.example.com home.example.com" {
		t.Errorf("names: %q", got)
	}
	if w := info.Warnings("studio.home.example.com"); len(w) != 0 {
		t.Errorf("bundle, a 0600 key and a covered name: %q", w)
	}

	// The link's name: this Mac's own when covered; its short name under the
	// wildcard; or the first plain name.
	for host, want := range map[string]string{
		"studio.home.example.com":  "studio.home.example.com",
		"studio.home.example.com.": "studio.home.example.com",
		"Studio.local":             "Studio.home.example.com",
		"":                         "home.example.com",
	} {
		if got := info.LinkHost(host); got != want {
			t.Errorf("LinkHost(%q) = %q, want %q", host, got, want)
		}
	}

	info, err = Load(alone, key, now)
	if err != nil {
		t.Fatal(err)
	}
	w := info.Warnings("other.example.org")
	if len(w) != 2 || !strings.Contains(w[0], "intermediate") || !strings.Contains(w[1], "doesn't name other.example.org") {
		t.Errorf("certificate alone, uncovered name: %q", w)
	}

	os.Chmod(key, 0o644)
	if info, _ = Load(bundle, key, now); len(info.Warnings("")) != 1 || !strings.Contains(info.Warnings("")[0], "permissions 644") {
		t.Errorf("a key others can read: %q", info.Warnings(""))
	}
}

// What makes Settings refuse the pair.
func TestLoadRefuses(t *testing.T) {
	dir := t.TempDir()
	root := issue(t, ca("Test Root", 1), nil)
	leaf := issue(t, leafTmpl(now.AddDate(0, -1, 0), now.AddDate(1, 0, 0), "a.example.com"), &root)
	other := issue(t, leafTmpl(now.AddDate(0, -1, 0), now.AddDate(1, 0, 0), "b.example.com"), &root)
	expired := issue(t, leafTmpl(now.AddDate(-2, 0, 0), now.AddDate(-1, 0, 0), "a.example.com"), &root)
	cert := writePEM(t, filepath.Join(dir, "a.crt"), 0o644, certBlock(leaf))
	key := writePEM(t, filepath.Join(dir, "a.key"), 0o600, keyBlock(t, leaf.key))
	for name, tt := range map[string]struct {
		cert, key, want string
	}{
		"no certificate file": {filepath.Join(dir, "none.crt"), key, "can't read the certificate"},
		"no key file":         {cert, filepath.Join(dir, "none.key"), "can't read the private key"},
		"key for another":     {cert, writePEM(t, filepath.Join(dir, "b.key"), 0o600, keyBlock(t, other.key)), "isn't the certificate's"},
		"certificate as key":  {cert, cert, "has no private key in it"},
		"key as certificate":  {key, key, "has no certificate in it"},
		"expired":             {writePEM(t, filepath.Join(dir, "old.crt"), 0o644, certBlock(expired)), writePEM(t, filepath.Join(dir, "old.key"), 0o600, keyBlock(t, expired.key)), "expired on"},
	} {
		if _, err := Load(tt.cert, tt.key, now); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v, want %q", name, err, tt.want)
		}
	}
}

// A self-signed certificate is its own chain, so it isn't warned about as a
// certificate without intermediates.
func TestSelfSigned(t *testing.T) {
	dir := t.TempDir()
	self := issue(t, leafTmpl(now.AddDate(0, -1, 0), now.AddDate(1, 0, 0), "llama.local"), nil)
	info, err := Load(writePEM(t, filepath.Join(dir, "s.crt"), 0o644, certBlock(self)),
		writePEM(t, filepath.Join(dir, "s.key"), 0o600, keyBlock(t, self.key)), now)
	if err != nil {
		t.Fatal(err)
	}
	if !info.SelfSigned() || len(info.Warnings("llama.local")) != 0 {
		t.Errorf("self-signed %v, warnings %q", info.SelfSigned(), info.Warnings("llama.local"))
	}
}
