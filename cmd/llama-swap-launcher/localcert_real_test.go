package main

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/alron/llama-swap-mac-launcher/internal/health"
	"github.com/alron/llama-swap-mac-launcher/internal/macos"
)

// The certificate the app makes (TODO item 95), served by a real
// llama-swap as the app gives it: its PKCS #8 P-256 key loads, and a
// client trusting only the app's authority reaches it at each name the
// certificate has, where one trusting only the system's authorities is
// refused. The authority's key is a software one here; the Secure
// Enclave's is checked in the signed app.
func TestLocalCertificateReal(t *testing.T) {
	bin := os.Getenv("LLAMA_SWAP_BIN")
	if bin == "" {
		t.Skip("set LLAMA_SWAP_BIN to run against a real llama-swap")
	}
	dir := t.TempDir()
	host := macos.LocalHostName()
	store, ca, leaf := madeCertificate(t, filepath.Join(dir, "certificate"), host)
	config := filepath.Join(dir, "config.yaml")
	os.WriteFile(config, []byte("models:\n  m:\n    cmd: /bin/sleep 600 ${PORT}\n"), 0o600)

	roots := x509.NewCertPool()
	roots.AddCert(ca)
	trusting := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}}
	get := func(c *http.Client, url string) error {
		resp, err := c.Get(url)
		if err != nil {
			return err
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return &url2Error{url, resp.StatusCode}
		}
		return nil
	}
	serve := func(listenHost string) (port string, stop func()) { // stop runs at cleanup too
		t.Helper()
		l, _ := net.Listen("tcp", net.JoinHostPort(listenHost, "0"))
		_, port, _ = net.SplitHostPort(l.Addr().String())
		l.Close()
		swap := exec.Command(bin, "-config", config, "-listen", net.JoinHostPort(listenHost, port),
			"-tls-cert-file", store.CertificatePath(), "-tls-key-file", store.KeyPath())
		if err := swap.Start(); err != nil {
			t.Fatal(err)
		}
		stop = func() {
			trusting.CloseIdleConnections()
			swap.Process.Signal(syscall.SIGTERM)
			swap.Wait()
		}
		t.Cleanup(stop)
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
			if get(trusting, "https://localhost:"+port+"/health") == nil {
				return port, stop
			}
		}
		t.Fatal("llama-swap didn't start with the made certificate")
		return "", nil
	}

	port, _ := serve("127.0.0.1")
	for _, name := range []string{"localhost", "127.0.0.1"} {
		if err := get(trusting, "https://"+net.JoinHostPort(name, port)+"/health"); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	// The app's own requests pin the leaf it started llama-swap with.
	if err := get(health.NewClientTrusting(leaf), "https://127.0.0.1:"+port+"/health"); err != nil {
		t.Errorf("the app's client: %v", err)
	}
	// Without the authority, as a client that hasn't been told to trust it.
	if get(&http.Client{Timeout: 10 * time.Second}, "https://localhost:"+port+"/health") == nil {
		t.Error("a client trusting only the system's authorities accepted it")
	}
	// Not tried: this Mac's name.local, which goes by its network address,
	// where the firewall and others may ask about the test's connection;
	// that's checked hands-on with the app.
}

type url2Error struct {
	url  string
	code int
}

func (e *url2Error) Error() string { return e.url + ": HTTP " + http.StatusText(e.code) }
