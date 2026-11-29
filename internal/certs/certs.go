// Package certs reads the certificate and private key llama-swap serves
// HTTPS with (TODO item 35): whether they make a pair, what the certificate
// names, which name links should use, and what's worth a warning.
package certs

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// Info is a certificate and key that make a pair.
type Info struct {
	// Leaf is the certificate itself, the first in its file.
	Leaf *x509.Certificate
	// Chain is how many certificates the file holds, the leaf included:
	// 1 for the certificate alone, more with the authority's intermediates.
	Chain int
	// KeyMode is the private key file's permissions.
	KeyMode os.FileMode
}

// maxFile bounds what's read from either file: a certificate chain is a few
// kilobytes.
const maxFile = 1 << 20

// Load reads certPath and keyPath, both PEM, and checks that they make a
// pair, as llama-swap will when it starts, and that the certificate is valid
// now. Its errors say which file, and what's wrong, in words for Settings.
func Load(certPath, keyPath string, now time.Time) (Info, error) {
	certPEM, err := readFile(certPath)
	if err != nil {
		return Info{}, fmt.Errorf("can't read the certificate: %w", err)
	}
	keyPEM, err := readFile(keyPath)
	if err != nil {
		return Info{}, fmt.Errorf("can't read the private key: %w", err)
	}
	chain := countCertificates(certPEM)
	if chain == 0 {
		return Info{}, errors.New("the certificate file has no certificate in it (PEM, starting -----BEGIN CERTIFICATE-----)")
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return Info{}, pairError(err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return Info{}, fmt.Errorf("the certificate can't be read: %w", err)
	}
	switch {
	case now.After(leaf.NotAfter):
		return Info{}, fmt.Errorf("the certificate expired on %s", leaf.NotAfter.Local().Format("2 January 2006"))
	case now.Before(leaf.NotBefore):
		return Info{}, fmt.Errorf("the certificate isn't valid until %s", leaf.NotBefore.Local().Format("2 January 2006"))
	}
	info := Info{Leaf: leaf, Chain: chain}
	if fi, err := os.Stat(keyPath); err == nil {
		info.KeyMode = fi.Mode().Perm()
	}
	return info, nil
}

func readFile(path string) ([]byte, error) {
	f, err := os.Open(path) // #nosec G304 -- a file the user chose in Settings
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxFile))
}

func countCertificates(data []byte) int {
	n := 0
	for {
		var block *pem.Block
		block, data = pem.Decode(data)
		if block == nil {
			return n
		}
		if block.Type == "CERTIFICATE" {
			n++
		}
	}
}

// pairError puts crypto/tls's errors into words for Settings.
func pairError(err error) error {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "private key does not match public key"):
		return errors.New("the private key isn't the certificate's: choose the key it was issued for")
	case strings.Contains(msg, "failed to find any PEM data in key input"),
		strings.Contains(msg, "failed to find \"PRIVATE KEY\""),
		strings.Contains(msg, "found a certificate rather than a key"):
		return errors.New("the private key file has no private key in it (PEM, starting -----BEGIN … PRIVATE KEY-----)")
	case strings.Contains(msg, "failed to parse private key"):
		return errors.New("the private key can't be read; if it's encrypted, llama-swap can't use it")
	}
	return fmt.Errorf("the certificate and key don't make a pair: %w", err)
}

// Names are what the certificate is for: its DNS names, then its IP
// addresses.
func (i Info) Names() []string {
	names := append([]string{}, i.Leaf.DNSNames...)
	for _, ip := range i.Leaf.IPAddresses {
		names = append(names, ip.String())
	}
	if len(names) == 0 && i.Leaf.Subject.CommonName != "" {
		names = append(names, i.Leaf.Subject.CommonName)
	}
	return names
}

// Covers reports whether the certificate is valid for host, as a browser
// checks it.
func (i Info) Covers(host string) bool {
	return host != "" && i.Leaf.VerifyHostname(host) == nil
}

// SelfSigned reports whether the certificate signed itself: its own key
// made its signature. (CheckSignatureFrom would also want it to be a CA,
// which a self-signed server certificate usually isn't.)
func (i Info) SelfSigned() bool {
	return bytes.Equal(i.Leaf.RawIssuer, i.Leaf.RawSubject) &&
		i.Leaf.CheckSignature(i.Leaf.SignatureAlgorithm, i.Leaf.RawTBSCertificate, i.Leaf.Signature) == nil
}

// Issuer names who issued the certificate: its organisation, or else its
// common name.
func (i Info) Issuer() string {
	if len(i.Leaf.Issuer.Organization) > 0 {
		return i.Leaf.Issuer.Organization[0]
	}
	return i.Leaf.Issuer.CommonName
}

// LinkHost picks the name for links to llama-swap, such as Open llama-swap
// UI's, given this Mac's hostname (os.Hostname): that, when the certificate
// covers it; this Mac's short name under one of the certificate's wildcard
// domains ("studio" and *.home.example.com make studio.home.example.com);
// or the certificate's first name that isn't a wildcard. It returns "" when
// none fits.
func (i Info) LinkHost(hostname string) string {
	hostname = strings.TrimSuffix(hostname, ".")
	if i.Covers(hostname) {
		return hostname
	}
	short, _, _ := strings.Cut(hostname, ".")
	for _, name := range i.Leaf.DNSNames {
		if domain, ok := strings.CutPrefix(name, "*."); ok && short != "" {
			if candidate := short + "." + domain; i.Covers(candidate) {
				return candidate
			}
		}
	}
	for _, name := range i.Names() {
		if !strings.Contains(name, "*") {
			return name
		}
	}
	return ""
}

// Warnings are what's worth a second look in a pair that works: a file
// with the certificate alone, without the authority's intermediates, which
// clients that lack them refuse; a private key others can read; and a link
// name the certificate doesn't cover.
func (i Info) Warnings(linkHost string) []string {
	var w []string
	if i.Chain == 1 && !i.SelfSigned() {
		w = append(w, "The file has the certificate alone, without "+i.Issuer()+"'s intermediate certificates, "+
			"so clients that don't already have them refuse it. Choose the bundle, with the whole chain, if there is one.")
	}
	if i.KeyMode&0o077 != 0 {
		w = append(w, fmt.Sprintf("Other users of this Mac can read the private key (permissions %o): chmod 600 it.", i.KeyMode))
	}
	if linkHost != "" && !i.Covers(linkHost) {
		w = append(w, "The certificate doesn't name "+linkHost+", so browsers will warn there.")
	}
	return w
}
