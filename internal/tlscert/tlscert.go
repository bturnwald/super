// Package tlscert manages the supervisor's self-signed TLS certificate.
//
// A supervisor is reached at a bare LAN address (https://192.168.1.50), so no
// public CA will issue for it. Until cloud-issued certificates exist (see
// docs/backlog.md), the supervisor generates and persists its own certificate
// on first boot. That stops passive interception on the building network — it
// does not prove identity, and browsers will warn on first connect.
//
// The certificate is written once and reused, so its fingerprint stays stable
// across restarts. A certificate regenerated on every boot would warn the
// operator every time and teach them to click through, which is worse than
// warning them once.
package tlscert

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"log"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	certFile = "tls-cert.pem"
	keyFile  = "tls-key.pem"

	// Self-signed certificates have no renewal path — an expiry would strand a
	// supervisor in a mechanical room with no operator present.
	validity = 10 * 365 * 24 * time.Hour
)

// LoadOrCreate returns the supervisor's TLS certificate, generating and
// persisting one if none exists yet. An existing certificate is regenerated
// when it no longer covers the machine's current addresses — a supervisor that
// moves to a new DHCP lease would otherwise serve a certificate for an address
// it no longer answers on.
func LoadOrCreate(configDir string) (tls.Certificate, error) {
	certPath := filepath.Join(configDir, certFile)
	keyPath := filepath.Join(configDir, keyFile)

	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err == nil {
		leaf, parseErr := x509.ParseCertificate(cert.Certificate[0])
		if parseErr == nil {
			if missing := uncoveredAddrs(leaf); len(missing) > 0 {
				log.Printf("tls: certificate does not cover %v — regenerating", missing)
			} else {
				cert.Leaf = leaf
				return cert, nil
			}
		}
	}

	return generate(configDir, certPath, keyPath)
}

// Fingerprint returns a human-comparable SHA-256 fingerprint of the certificate,
// so an operator can confirm the certificate their browser warned about is the
// one the supervisor actually presented.
func Fingerprint(cert tls.Certificate) string {
	if len(cert.Certificate) == 0 {
		return ""
	}
	sum := sha256.Sum256(cert.Certificate[0])
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = strings.ToUpper(hex.EncodeToString([]byte{b}))
	}
	return strings.Join(parts, ":")
}

func generate(configDir, certPath, keyPath string) (tls.Certificate, error) {
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return tls.Certificate{}, err
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("tls: generate key: %w", err)
	}

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("tls: serial: %w", err)
	}

	host, _ := os.Hostname()
	if host == "" {
		host = "bas-supervisor"
	}
	dnsNames, ips := subjectAltNames(host)

	now := time.Now()
	tmpl := x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   host,
			Organization: []string{"Stratum BAS Supervisor"},
		},
		NotBefore: now.Add(-1 * time.Hour), // tolerate modest clock skew
		NotAfter:  now.Add(validity),

		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},

		// Self-signed and marked as a CA so an administrator can install it as
		// a trust anchor — browsers reject a non-CA certificate placed in the
		// root store, which would block the "distribute it by GPO" path.
		BasicConstraintsValid: true,
		IsCA:                  true,

		DNSNames:    dnsNames,
		IPAddresses: ips,
	}

	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("tls: create certificate: %w", err)
	}

	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("tls: marshal key: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return tls.Certificate{}, err
	}
	// The private key is readable only by the service account.
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return tls.Certificate{}, err
	}

	log.Printf("tls: generated self-signed certificate for %v %v", dnsNames, ips)

	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return tls.Certificate{}, err
	}
	cert.Leaf, _ = x509.ParseCertificate(der)
	return cert, nil
}

// subjectAltNames collects every name and address this machine may be reached
// by: loopback, its hostname, and each non-loopback interface address.
func subjectAltNames(host string) ([]string, []net.IP) {
	dnsNames := []string{"localhost"}
	if host != "localhost" {
		dnsNames = append(dnsNames, host)
	}

	ips := []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")}
	for _, ip := range interfaceIPs() {
		ips = append(ips, ip)
	}
	return dnsNames, ips
}

// interfaceIPs returns the machine's current non-loopback unicast addresses.
func interfaceIPs() []net.IP {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []net.IP
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || ipNet.IP.IsLoopback() || ipNet.IP.IsLinkLocalUnicast() {
			continue
		}
		out = append(out, ipNet.IP)
	}
	return out
}

// uncoveredAddrs returns the machine's current addresses that leaf does not
// list, i.e. addresses it would serve an invalid certificate on.
func uncoveredAddrs(leaf *x509.Certificate) []net.IP {
	var missing []net.IP
	for _, ip := range interfaceIPs() {
		found := false
		for _, covered := range leaf.IPAddresses {
			if covered.Equal(ip) {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, ip)
		}
	}
	return missing
}
