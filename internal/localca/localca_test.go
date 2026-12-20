package localca

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)

// authority makes an authority with a software key, standing in for the
// Secure Enclave's.
func authority(t *testing.T) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ca, err := NewAuthority(key, "Studio", now)
	if err != nil {
		t.Fatal(err)
	}
	return ca, key
}

func TestAuthority(t *testing.T) {
	ca, key := authority(t)
	switch {
	case !ca.IsCA || !ca.MaxPathLenZero || ca.MaxPathLen != 0:
		t.Error("not an authority for leaves alone")
	case !ca.PermittedDNSDomainsCritical:
		t.Error("its name constraints aren't critical")
	case strings.Join(ca.PermittedDNSDomains, ",") != "localhost,local" || len(ca.PermittedIPRanges) != 2:
		t.Errorf("constraints %v %v", ca.PermittedDNSDomains, ca.PermittedIPRanges)
	case !ca.NotAfter.Equal(now.AddDate(10, 0, 0)):
		t.Errorf("lasts until %v", ca.NotAfter)
	case ca.Subject.CommonName != "Llama Swap Launcher local authority (Studio)":
		t.Errorf("named %q", ca.Subject.CommonName)
	case !SameKey(ca, key):
		t.Error("not its key")
	}
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if SameKey(ca, other) {
		t.Error("another key passes for its own")
	}
}

// verify checks certPEM against ca alone, for name, as a client trusting
// the authority would, with Go's verifier.
func verify(t *testing.T, ca *x509.Certificate, certPEM []byte, name string) error {
	t.Helper()
	leaf, err := x509.ParseCertificate(LeafDER(certPEM))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	_, err = leaf.Verify(x509.VerifyOptions{DNSName: name, Roots: roots, CurrentTime: now})
	return err
}

func TestIssue(t *testing.T) {
	ca, key := authority(t)
	certPEM, keyPEM, err := Issue(ca, key, "Studio", now)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"localhost", "studio.local", "127.0.0.1", "::1"} {
		if err := verify(t, ca, certPEM, name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, name := range []string{"studio.home.example.com", "192.168.1.20", "other.local"} {
		if verify(t, ca, certPEM, name) == nil {
			t.Errorf("%s: verified, but the certificate isn't for it", name)
		}
	}
	leaf, _ := x509.ParseCertificate(LeafDER(certPEM))
	if !leaf.NotAfter.Equal(now.Add(LeafLifetime)) || leaf.IsCA || len(leaf.ExtKeyUsage) != 1 || leaf.ExtKeyUsage[0] != x509.ExtKeyUsageServerAuth {
		t.Errorf("leaf: until %v, CA %v, uses %v", leaf.NotAfter, leaf.IsCA, leaf.ExtKeyUsage)
	}
	if block, _ := pem.Decode(keyPEM); block == nil || block.Type != "PRIVATE KEY" {
		t.Error("the key isn't PKCS #8 PEM")
	}
	if Renewal(certPEM, keyPEM, ca, "Studio", now) != "" {
		t.Error("a new leaf needs renewing")
	}
}

// outside is a leaf for names the authority mayn't vouch for, signed by it
// anyway, as a stolen key could.
func outside(t *testing.T, ca *x509.Certificate, key *ecdsa.PrivateKey, dns []string, ips []net.IP) []byte {
	t.Helper()
	leafKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{
		SerialNumber: serialOrFail(t), Subject: pkix.Name{CommonName: "x"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour),
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, DNSNames: dns, IPAddresses: ips,
	}, ca, &leafKey.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func serialOrFail(t *testing.T) *big.Int {
	t.Helper()
	s, err := serialNumber()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// The constraints hold against the authority's own key.
func TestConstraints(t *testing.T) {
	ca, key := authority(t)
	for _, tt := range []struct {
		name string
		dns  []string
		ips  []net.IP
	}{
		{"example.com", []string{"example.com"}, nil},
		{"localhost.example.com", []string{"localhost.example.com"}, nil},
		{"192.168.1.20", nil, []net.IP{net.ParseIP("192.168.1.20")}},
		{"studio.local", []string{"studio.local", "example.com"}, nil}, // one bad name spoils the leaf
	} {
		if verify(t, ca, outside(t, ca, key, tt.dns, tt.ips), tt.name) == nil {
			t.Errorf("%v %v: verified for %s", tt.dns, tt.ips, tt.name)
		}
	}
}

// macOS's own verifier (security verify-cert, through SecTrust) agrees,
// with the authority as the only anchor.
func TestConstraintsSecTrust(t *testing.T) {
	if _, err := os.Stat("/usr/bin/security"); err != nil {
		t.Skip("no security command")
	}
	ca, key := authority(t)
	dir := t.TempDir()
	caPath := filepath.Join(dir, "ca.pem")
	os.WriteFile(caPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.Raw}), 0o600)
	certPEM, _, err := Issue(ca, key, "Studio", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	check := func(certPEM []byte, name string) error {
		leaf := filepath.Join(dir, "leaf.pem")
		os.WriteFile(leaf, certPEM, 0o600)
		out, err := exec.Command("/usr/bin/security", "verify-cert", "-c", leaf, "-r", caPath, "-p", "ssl", "-n", name, "-N", "-L", "-q").CombinedOutput()
		if err != nil {
			return &exec.ExitError{Stderr: out}
		}
		return nil
	}
	for _, name := range []string{"localhost", "studio.local", "127.0.0.1"} {
		if err := check(certPEM, name); err != nil {
			t.Errorf("%s: %v %s", name, err, err.(*exec.ExitError).Stderr)
		}
	}
	// A name the leaf isn't for, so the passes above aren't the name being ignored.
	if check(certPEM, "other.local") == nil {
		t.Error("other.local: SecTrust accepted a leaf that isn't for it")
	}
	// Signed with the authority's key, for names it mayn't vouch for.
	ca2, key2 := ca, key
	bad := outside(t, ca2, key2, []string{"example.com"}, nil)
	block, _ := pem.Decode(bad)
	if err := check(pem.EncodeToMemory(block), "example.com"); err == nil {
		t.Error("example.com: SecTrust accepted it")
	}
}

func TestRenewal(t *testing.T) {
	ca, key := authority(t)
	certPEM, keyPEM, _ := Issue(ca, key, "Studio", now)
	otherCA, otherKey := authority(t)
	otherPEM, otherKeyPEM, _ := Issue(otherCA, otherKey, "Studio", now)
	for _, tt := range []struct {
		name      string
		cert, key []byte
		host      string
		when      time.Time
		want      string
	}{
		{"fresh", certPEM, keyPEM, "Studio", now, ""},
		{"a day before renewal", certPEM, keyPEM, "Studio", now.Add(LeafLifetime - RenewBefore - 24*time.Hour), ""},
		{"due", certPEM, keyPEM, "Studio", now.Add(LeafLifetime - RenewBefore + time.Hour), "it expires on"},
		{"expired", certPEM, keyPEM, "Studio", now.Add(LeafLifetime + time.Hour), "it expired on"},
		{"renamed", certPEM, keyPEM, "Mini", now, "it's for localhost, studio.local, not localhost, mini.local"},
		{"another authority's", otherPEM, otherKeyPEM, "Studio", now, "the authority didn't sign it"},
		{"not a pair", certPEM, otherKeyPEM, "Studio", now, "don't load as a pair"},
		{"missing", nil, nil, "Studio", now, "don't load as a pair"},
	} {
		got := Renewal(tt.cert, tt.key, ca, tt.host, tt.when)
		if (tt.want == "") != (got == "") || !strings.Contains(got, tt.want) {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestNames(t *testing.T) {
	dns, ips := Names("Dean-Studio")
	if strings.Join(dns, ",") != "localhost,dean-studio.local" || len(ips) != 2 || !ips[0].Equal(net.IPv4(127, 0, 0, 1)) || !ips[1].Equal(net.IPv6loopback) {
		t.Errorf("got %v %v", dns, ips)
	}
	if dns, _ := Names(""); len(dns) != 1 {
		t.Errorf("without a Bonjour name: %v", dns)
	}
}

func TestStore(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "certificate")}
	if _, _, err := s.Authority(); err != ErrNone {
		t.Errorf("empty: %v", err)
	}
	ca, key := authority(t)
	if err := s.SaveAuthority(ca); err != nil {
		t.Fatal(err)
	}
	certPEM, keyPEM, _ := Issue(ca, key, "Studio", now)
	if err := s.SaveLeaf(certPEM, keyPEM); err != nil {
		t.Fatal(err)
	}
	got, pemData, err := s.Authority()
	if err != nil || !got.Equal(ca) || !strings.HasPrefix(string(pemData), "-----BEGIN CERTIFICATE-----") {
		t.Errorf("authority: %v", err)
	}
	c, k, err := s.Leaf()
	if err != nil || string(c) != string(certPEM) || string(k) != string(keyPEM) {
		t.Errorf("leaf: %v", err)
	}
	for path, want := range map[string]os.FileMode{s.Dir: 0o700 | os.ModeDir, s.KeyPath(): 0o600} {
		if fi, err := os.Stat(path); err != nil || fi.Mode() != want {
			t.Errorf("%s: mode %v, want %v", path, fi.Mode(), want)
		}
	}
	// A new authority takes the old one's leaf with it.
	if err := s.SaveAuthority(ca); err != nil {
		t.Fatal(err)
	}
	if c, k, _ := s.Leaf(); c != nil || k != nil {
		t.Error("the leaf outlived its authority")
	}
}
