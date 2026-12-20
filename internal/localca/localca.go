// Package localca makes the certificates for llama-swap's HTTPS that the
// app makes itself (TODO item 95): a certificate authority, whose private
// key the caller keeps (the app's is in the Secure Enclave, behind a
// crypto.Signer, so it never reaches this process), and the short-lived
// leaf certificates it signs for llama-swap.
//
// The authority is limited, in its own certificate, to this Mac's local
// names: name constraints, marked critical, permitting localhost, local
// (and every name under it), 127.0.0.0/8 and ::1/128, and only server
// authentication. A client that trusts it trusts it for those alone, so
// even its key couldn't vouch for any other site. Checked on 2026-12-12:
// macOS's trust evaluation and Go's crypto/x509 both enforce them.
package localca

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	// AuthorityYears is how long the authority lasts. Its key never
	// leaves the Mac, and a new authority means every client trusting it
	// again.
	AuthorityYears = 10
	// LeafLifetime is how long a leaf lasts, and RenewBefore how long
	// before it ends the app makes the next (the maintainer, 2026-12-19):
	// llama-swap reads its certificate only when it starts, so each new
	// one costs a restart, about every two months.
	LeafLifetime = 90 * 24 * time.Hour
	RenewBefore  = 30 * 24 * time.Hour
	// backdate starts a certificate a little before it's made, for a
	// client whose clock is slightly behind.
	backdate = time.Hour
)

// The names the authority may vouch for: its name constraints.
var (
	permittedDomains = []string{"localhost", "local"}
	permittedRanges  = []*net.IPNet{
		{IP: net.IPv4(127, 0, 0, 0).To4(), Mask: net.CIDRMask(8, 32)},
		{IP: net.IPv6loopback, Mask: net.CIDRMask(128, 128)},
	}
)

// NewAuthority makes the authority's certificate, self-signed by signer's
// key (ECDSA P-256), valid from now for AuthorityYears. name says whose it
// is, for people looking at it in a keychain or a browser's list: the
// Mac's name when it was made.
func NewAuthority(signer crypto.Signer, name string, now time.Time) (*x509.Certificate, error) {
	serial, err := serialNumber()
	if err != nil {
		return nil, err
	}
	cn := "Llama Swap Launcher local authority"
	if name != "" {
		cn += " (" + name + ")"
	}
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             now.Add(-backdate),
		NotAfter:              now.AddDate(AuthorityYears, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLenZero:        true, // it signs leaves, never another authority
		// Critical: a client that doesn't understand them refuses the
		// authority rather than ignoring them (decided, the maintainer).
		PermittedDNSDomainsCritical: true,
		PermittedDNSDomains:         permittedDomains,
		PermittedIPRanges:           permittedRanges,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, signer.Public(), signer)
	if err != nil {
		return nil, fmt.Errorf("making the authority's certificate: %w", err)
	}
	return x509.ParseCertificate(der)
}

// Names are the names a leaf is for: localhost, 127.0.0.1 and ::1, and
// localHostName.local, this Mac's Bonjour name, if it has one.
func Names(localHostName string) (dns []string, ips []net.IP) {
	dns = []string{"localhost"}
	if localHostName != "" {
		dns = append(dns, strings.ToLower(localHostName)+".local")
	}
	return dns, []net.IP{net.IPv4(127, 0, 0, 1).To4(), net.IPv6loopback}
}

// Issue makes a leaf for llama-swap, for Names(localHostName), signed by
// the authority ca with its key in signer, with a new key of its own:
// both in PEM, the key as PKCS #8, as llama-swap reads them. It lasts
// LeafLifetime from now.
func Issue(ca *x509.Certificate, signer crypto.Signer, localHostName string, now time.Time) (certPEM, keyPEM []byte, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serial, err := serialNumber()
	if err != nil {
		return nil, nil, err
	}
	dns, ips := Names(localHostName)
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: dns[len(dns)-1]},
		NotBefore:             now.Add(-backdate),
		NotAfter:              now.Add(LeafLifetime),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              dns,
		IPAddresses:           ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca, &key.PublicKey, signer)
	if err != nil {
		return nil, nil, fmt.Errorf("making llama-swap's certificate: %w", err)
	}
	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8}), nil
}

// Renewal says why the leaf in certPEM and keyPEM needs replacing, or ""
// if it doesn't: they don't make a pair, the authority ca didn't sign it,
// it isn't for Names(localHostName) (the Mac was renamed), or it ends
// within RenewBefore of now.
func Renewal(certPEM, keyPEM []byte, ca *x509.Certificate, localHostName string, now time.Time) string {
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return "its certificate and key don't load as a pair"
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return "its certificate doesn't parse"
	}
	if leaf.CheckSignatureFrom(ca) != nil {
		return "the authority didn't sign it"
	}
	dns, ips := Names(localHostName)
	if !slices.Equal(leaf.DNSNames, dns) || !slices.EqualFunc(leaf.IPAddresses, ips, net.IP.Equal) {
		return fmt.Sprintf("it's for %s, not %s", strings.Join(leaf.DNSNames, ", "), strings.Join(dns, ", "))
	}
	if left := leaf.NotAfter.Sub(now); left < RenewBefore {
		if left <= 0 {
			return "it expired on " + leaf.NotAfter.Local().Format("2 January 2006")
		}
		return "it expires on " + leaf.NotAfter.Local().Format("2 January 2006")
	}
	return ""
}

// SameKey reports whether ca's public key is signer's: an authority whose
// key is gone (the Secure Enclave's don't move to another Mac) is useless.
func SameKey(ca *x509.Certificate, signer crypto.Signer) bool {
	pub, ok := signer.Public().(interface{ Equal(crypto.PublicKey) bool })
	return ok && pub.Equal(ca.PublicKey)
}

func serialNumber() (*big.Int, error) {
	return rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
}

// Store keeps the certificates in a folder of the app's: the authority's
// certificate (public: clients are given it), and the leaf's certificate
// and key, which llama-swap reads. The folder and the key are the user's
// alone (0700, 0600).
type Store struct{ Dir string }

func (s Store) AuthorityPath() string   { return filepath.Join(s.Dir, "authority.pem") }
func (s Store) CertificatePath() string { return filepath.Join(s.Dir, "certificate.pem") }
func (s Store) KeyPath() string         { return filepath.Join(s.Dir, "certificate-key.pem") }

// ErrNone means the store has no authority yet.
var ErrNone = errors.New("no authority yet")

// Authority returns the authority's certificate, and its PEM.
func (s Store) Authority() (*x509.Certificate, []byte, error) {
	data, err := os.ReadFile(s.AuthorityPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, ErrNone
	}
	if err != nil {
		return nil, nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, nil, fmt.Errorf("%s isn't a PEM certificate", s.AuthorityPath())
	}
	ca, err := x509.ParseCertificate(block.Bytes)
	return ca, data, err
}

// Leaf returns the leaf's certificate and key, in PEM; nil for either
// that isn't there.
func (s Store) Leaf() (certPEM, keyPEM []byte, err error) {
	certPEM, err = readIfThere(s.CertificatePath())
	if err == nil {
		keyPEM, err = readIfThere(s.KeyPath())
	}
	return certPEM, keyPEM, err
}

func readIfThere(path string) ([]byte, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- the app's own folder
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

// SaveAuthority writes the authority's certificate, and removes a leaf it
// didn't sign.
func (s Store) SaveAuthority(ca *x509.Certificate) error {
	if err := s.create(); err != nil {
		return err
	}
	if err := writeFile(s.AuthorityPath(), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.Raw}), 0o644); err != nil {
		return err
	}
	for _, p := range []string{s.CertificatePath(), s.KeyPath()} {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// SaveLeaf writes the leaf's key, then its certificate, each replacing the
// last whole: a reader finds the old pair, or the new, or (between the
// two) a pair that doesn't match, which Renewal replaces.
func (s Store) SaveLeaf(certPEM, keyPEM []byte) error {
	if err := s.create(); err != nil {
		return err
	}
	if err := writeFile(s.KeyPath(), keyPEM, 0o600); err != nil {
		return err
	}
	return writeFile(s.CertificatePath(), certPEM, 0o644)
}

func (s Store) create() error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	return os.Chmod(s.Dir, 0o700) // #nosec G302 -- a folder: 0700 lets its owner, and only its owner, open it
}

// writeFile replaces path with data, through a file beside it renamed
// into place.
func writeFile(path string, data []byte, mode os.FileMode) error {
	tmp := path + ".tmp"
	_ = os.Remove(tmp)                                                  // a leftover from a crash; it's recreated below
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode) // #nosec G304 -- the app's own folder
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LeafDER returns the leaf certificate's DER from its PEM, or nil.
func LeafDER(certPEM []byte) []byte {
	block, _ := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil
	}
	return bytes.Clone(block.Bytes)
}
