package health

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The app's client for a llama-swap serving HTTPS trusts exactly its
// certificate, whatever names it has, and refuses any other (TODO item 35).
func TestNewClientTrusting(t *testing.T) {
	ok := func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("OK")) }
	srv := httptest.NewTLSServer(http.HandlerFunc(ok))
	defer srv.Close()
	// Every httptest server has the same built-in certificate, so another
	// one is its bytes with one changed.
	other := append([]byte{}, srv.Certificate().Raw...)
	other[len(other)-1] ^= 0xff

	resp, err := NewClientTrusting(srv.Certificate().Raw).Get(srv.URL + "/health")
	if err != nil {
		t.Fatalf("its own certificate: %v", err)
	}
	resp.Body.Close()
	if _, err := NewClientTrusting(other).Get(srv.URL + "/health"); err == nil ||
		!strings.Contains(err.Error(), "isn't the one in Settings") {
		t.Errorf("another certificate: %v", err)
	}
	if _, err := NewClient().Get(srv.URL + "/health"); err == nil {
		t.Error("the plain client trusted a test certificate")
	}
}

// A monitor told to trust the certificate follows a llama-swap over HTTPS.
func TestMonitorOverHTTPS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("OK")) }))
	defer srv.Close()
	m := New(srv.URL)
	m.TrustOnly(srv.Certificate().Raw)
	req, err := m.request(t.Context(), http.MethodGet, "/health")
	if err != nil {
		t.Fatal(err)
	}
	resp, err := m.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}
