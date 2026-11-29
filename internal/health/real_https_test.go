package health

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A real llama-swap serving HTTPS with a certificate for another name, as a
// wildcard for the network is (TODO item 35): a monitor trusting exactly
// that certificate follows it at 127.0.0.1; one with ordinary trust can't.
func TestRealLlamaSwapHTTPS(t *testing.T) {
	bin := os.Getenv("LLAMA_SWAP_BIN")
	if bin == "" {
		t.Skip("set LLAMA_SWAP_BIN to run against a real llama-swap")
	}
	dir := t.TempDir()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "*.home.example.com"},
		DNSNames: []string{"*.home.example.com"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, _ := x509.MarshalPKCS8PrivateKey(key)
	certFile, keyFile := filepath.Join(dir, "a.crt"), filepath.Join(dir, "a.key")
	os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
	os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0o600)
	config := filepath.Join(dir, "config.yaml")
	os.WriteFile(config, []byte("models:\n  m:\n    cmd: /bin/sleep 600 ${PORT}\n"), 0o600)

	addr := freeAddr(t)
	swap := exec.Command(bin, "-config", config, "-listen", addr, "-tls-cert-file", certFile, "-tls-key-file", keyFile)
	if err := swap.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		swap.Process.Signal(syscall.SIGTERM)
		swap.Wait()
	})

	run := func(trust bool) *Monitor {
		m := New("https://" + addr)
		m.HealthEvery = 200 * time.Millisecond
		if trust {
			m.TrustOnly(der)
		}
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go m.Run(ctx)
		return m
	}
	trusting := run(true)
	waitFor(t, "the monitor trusting the certificate to see llama-swap", func() bool {
		return trusting.Snapshot().Healthy && modelState(trusting, "m") == "stopped"
	})
	ordinary := run(false)
	time.Sleep(time.Second) // long enough to connect, could it
	if s := ordinary.Snapshot(); s.Healthy || len(s.Models) > 0 {
		t.Errorf("a monitor with ordinary trust followed it: %+v", s)
	}
}
