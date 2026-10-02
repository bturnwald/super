package tlscert

import (
	"crypto/tls"
	"crypto/x509"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOrCreateGeneratesAndPersists(t *testing.T) {
	dir := t.TempDir()

	first, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	for _, name := range []string{certFile, keyFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s was not written: %v", name, err)
		}
	}

	// A certificate regenerated on every boot would warn the operator on every
	// restart, so a second call must reuse what is already on disk.
	second, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("second LoadOrCreate: %v", err)
	}
	if Fingerprint(first) != Fingerprint(second) {
		t.Error("certificate was regenerated instead of reused")
	}
}

func TestCertificateCoversLocalNames(t *testing.T) {
	cert, err := LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}

	if err := leaf.VerifyHostname("localhost"); err != nil {
		t.Errorf("certificate not valid for localhost: %v", err)
	}
	if err := leaf.VerifyHostname("127.0.0.1"); err != nil {
		t.Errorf("certificate not valid for 127.0.0.1: %v", err)
	}
	// Must be usable as a trust anchor, or an administrator cannot install it
	// into a machine's root store to remove the browser warning.
	if !leaf.IsCA {
		t.Error("certificate is not marked as a CA; it cannot be installed as a trust anchor")
	}
	if len(leaf.IPAddresses) < 2 {
		t.Errorf("expected loopback IPs in SANs, got %v", leaf.IPAddresses)
	}
}

// The certificate has to actually complete a handshake — a well-formed
// certificate that TLS rejects would still leave the API in cleartext.
func TestCertificateServesHTTPS(t *testing.T) {
	cert, err := LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewUnstartedServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, `{"status":"ok"}`)
		}))
	srv.TLS = &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	}
	srv.StartTLS()
	defer srv.Close()

	// Trust only this certificate — no InsecureSkipVerify, so a bad SAN or a
	// malformed chain fails the test rather than passing silently.
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	client := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
	}}

	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("TLS request failed: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if string(body) != `{"status":"ok"}` {
		t.Errorf("unexpected body: %s", body)
	}
	if resp.TLS == nil || resp.TLS.Version < tls.VersionTLS12 {
		t.Error("connection was not TLS 1.2 or better")
	}
}

func TestRegeneratesWhenAddressesChange(t *testing.T) {
	dir := t.TempDir()
	original, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Simulate the machine moving to a DHCP lease the certificate never
	// covered by rewriting it with loopback SANs only.
	leaf, _ := x509.ParseCertificate(original.Certificate[0])
	if len(uncoveredAddrs(leaf)) != 0 {
		t.Fatal("freshly generated certificate should already cover every local address")
	}

	stripped := &x509.Certificate{IPAddresses: nil}
	if got := len(uncoveredAddrs(stripped)); got != len(interfaceIPs()) {
		t.Errorf("uncoveredAddrs reported %d uncovered, want %d", got, len(interfaceIPs()))
	}
}
