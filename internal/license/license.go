package license

import (
	"crypto/rsa"
	"crypto/x509"
	_ "embed"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

//go:embed keys/dev-public.pem
var embeddedPublicKeyPEM []byte

// State represents the operating mode determined at startup.
type State int

const (
	StateProvisioning State = iota // no valid license — show activation wizard
	StateLicensed                  // valid license — start full engine
)

// scopeLicense is the token scope this package accepts. Console and runtime
// session tokens are signed with the same key, so the scope claim is what stops
// a user's session token from being dropped in as a license file.
const scopeLicense = "license"

// Claims holds the JWT payload. Licenses are perpetual — no exp — so a
// supervisor keeps running indefinitely without reaching the cloud.
type Claims struct {
	IntegratorID string `json:"integrator_id"`
	InstanceID   string `json:"instance_id"`
	Scope        string `json:"scope"`
	jwt.RegisteredClaims
}

// ValidationResult is returned by ValidateLicense.
type ValidationResult struct {
	State  State
	Claims *Claims
	Reason string
}

// LoadPublicKey parses the embedded PEM-encoded RSA public key.
func LoadPublicKey() (*rsa.PublicKey, error) {
	block, _ := pem.Decode(embeddedPublicKeyPEM)
	if block == nil {
		return nil, errors.New("license: no PEM block in embedded public key")
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("license: parse public key: %w", err)
	}
	rsaPub, ok := pub.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("license: embedded key is not RSA")
	}
	return rsaPub, nil
}

// ValidateLicense reads and validates configDir/license.jwt. Returns StateProvisioning
// for any failure so the caller does not need to distinguish error types.
func ValidateLicense(configDir string, pub *rsa.PublicKey, instanceID string) ValidationResult {
	fail := func(reason string) ValidationResult {
		return ValidationResult{State: StateProvisioning, Reason: reason}
	}

	raw, err := os.ReadFile(filepath.Join(configDir, "license.jwt"))
	if err != nil {
		return fail("license.jwt not found")
	}

	token, err := jwt.ParseWithClaims(strings.TrimSpace(string(raw)), &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return pub, nil
	})
	if err != nil {
		return fail("JWT parse/verify: " + err.Error())
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return fail("invalid JWT claims")
	}
	if claims.Scope != scopeLicense {
		return fail(fmt.Sprintf("wrong token scope: %q", claims.Scope))
	}
	if claims.InstanceID != instanceID {
		return fail(fmt.Sprintf("instance ID mismatch: token=%s local=%s", claims.InstanceID, instanceID))
	}

	return ValidationResult{State: StateLicensed, Claims: claims}
}

// SaveLicense writes rawToken to configDir/license.jwt atomically.
func SaveLicense(configDir string, rawToken string) error {
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return err
	}
	return atomicWrite(filepath.Join(configDir, "license.jwt"), []byte(rawToken))
}
