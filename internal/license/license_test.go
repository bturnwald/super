package license

import (
	"crypto/rand"
	"crypto/rsa"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testInstance = "11111111-1111-4111-8111-111111111111"

// writeLicense signs claims and drops them in a temp config dir, returning it.
func writeLicense(t *testing.T, key *rsa.PrivateKey, claims jwt.MapClaims) string {
	t.Helper()
	raw, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "license.jwt"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func testKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// Licenses are perpetual by design: a supervisor in a building with no internet
// must keep running indefinitely. A license with no exp claim must validate.
func TestPerpetualLicenseIsAccepted(t *testing.T) {
	key := testKey(t)
	dir := writeLicense(t, key, jwt.MapClaims{
		"sub":           testInstance,
		"instance_id":   testInstance,
		"integrator_id": "integrator-1",
		"scope":         "license",
		"iat":           time.Now().Add(-5 * 365 * 24 * time.Hour).Unix(), // issued 5 years ago
	})

	result := ValidateLicense(dir, &key.PublicKey, testInstance)
	if result.State != StateLicensed {
		t.Fatalf("perpetual license rejected: %s", result.Reason)
	}
	if result.Claims.IntegratorID != "integrator-1" {
		t.Errorf("IntegratorID = %q, want %q", result.Claims.IntegratorID, "integrator-1")
	}
}

// The scope claim is what stops a session token from being used as a license.
func TestNonLicenseTokensAreRejected(t *testing.T) {
	key := testKey(t)

	cases := map[string]jwt.MapClaims{
		"console session": {
			"sub": "user-1", "integrator_id": "user-1", "scope": "console",
			"exp": time.Now().Add(time.Hour).Unix(),
		},
		"runtime session for this instance": {
			"sub": "user-1", "instance_id": testInstance, "role": "owner",
			"scope": "runtime", "exp": time.Now().Add(time.Hour).Unix(),
		},
		"no scope claim (pre-fix license)": {
			"sub": testInstance, "instance_id": testInstance,
			"integrator_id": "integrator-1",
		},
		"license for a different instance": {
			"sub": "other", "instance_id": "22222222-2222-4222-8222-222222222222",
			"integrator_id": "integrator-1", "scope": "license",
		},
	}

	for name, claims := range cases {
		t.Run(name, func(t *testing.T) {
			dir := writeLicense(t, key, claims)
			if got := ValidateLicense(dir, &key.PublicKey, testInstance); got.State != StateProvisioning {
				t.Fatalf("token was accepted as a license but must be rejected")
			}
		})
	}
}

func TestLicenseSignedByAnotherKeyIsRejected(t *testing.T) {
	key, other := testKey(t), testKey(t)
	dir := writeLicense(t, other, jwt.MapClaims{
		"sub": testInstance, "instance_id": testInstance,
		"integrator_id": "integrator-1", "scope": "license",
	})

	if got := ValidateLicense(dir, &key.PublicKey, testInstance); got.State != StateProvisioning {
		t.Fatal("license signed by an unrelated key was accepted")
	}
}

func TestMissingLicenseFile(t *testing.T) {
	key := testKey(t)
	if got := ValidateLicense(t.TempDir(), &key.PublicKey, testInstance); got.State != StateProvisioning {
		t.Fatal("missing license.jwt should leave the supervisor unlicensed")
	}
}
