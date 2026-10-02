package localuser

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"bas-supervisor/internal/api/auth"

	"github.com/golang-jwt/jwt/v5"
)

// sessionKeyFile holds the RSA private key this supervisor uses to sign local
// sessions. It never leaves the machine — unlike the cloud's key, which signs
// for the whole fleet, this one is authoritative for exactly one station.
const sessionKeyFile = "session-key.pem"

// SessionTTL matches the cloud's session lifetime so a locally-signed session
// and a cloud one expire on the same schedule and the UI needs no special case.
const SessionTTL = 24 * time.Hour

// Signer mints session tokens for local accounts.
//
// Local tokens are deliberately shaped exactly like cloud tokens — same scope,
// same instance_id, same role vocabulary — so every authorisation check
// downstream works unchanged. What separates them is the issuer claim and the
// key behind it: a token signed by this supervisor can never be presented to
// another one, and a compromised supervisor cannot mint a token that the cloud
// or a sibling station would honour.
type Signer struct {
	key        *rsa.PrivateKey
	instanceID string
}

// LoadOrCreateSigner returns the supervisor's session signer, generating and
// persisting a key on first use.
//
// Regenerating the key would invalidate every outstanding local session, so it
// is written once and reused — the same reasoning that keeps the TLS
// certificate stable across restarts.
func LoadOrCreateSigner(configDir, instanceID string) (*Signer, error) {
	path := filepath.Join(configDir, sessionKeyFile)

	if raw, err := os.ReadFile(path); err == nil {
		if key, err := parseKey(raw); err == nil {
			return &Signer{key: key, instanceID: instanceID}, nil
		}
		// A key we cannot parse is worse than none: every local login would
		// fail with no way back in. Move it aside and mint a fresh one, which
		// costs outstanding sessions but restores the ability to sign in.
		_ = os.Rename(path, path+".corrupt")
	}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("localuser: generate session key: %w", err)
	}
	der := x509.MarshalPKCS1PrivateKey(key)
	encoded := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: der})

	if err := os.MkdirAll(configDir, 0o700); err != nil {
		return nil, fmt.Errorf("localuser: create config dir: %w", err)
	}
	// 0600: the signing key is the one secret on this box that mints owner
	// sessions outright.
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		return nil, fmt.Errorf("localuser: write session key: %w", err)
	}
	return &Signer{key: key, instanceID: instanceID}, nil
}

func parseKey(raw []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, fmt.Errorf("localuser: session key is not PEM")
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("localuser: parse session key: %w", err)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("localuser: session key is not RSA")
	}
	return key, nil
}

// PublicKey returns the verification key for tokens this signer mints.
func (s *Signer) PublicKey() *rsa.PublicKey { return &s.key.PublicKey }

// Sign issues a session token for a local account.
func (s *Signer) Sign(u User) (string, time.Time, error) {
	now := time.Now()
	expires := now.Add(SessionTTL)

	claims := auth.UserClaims{
		Email:        u.Email,
		InstanceID:   s.instanceID,
		Role:         u.Role,
		Scope:        auth.ScopeRuntime,
		TokenVersion: u.TokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   u.ID,
			Issuer:    auth.IssuerLocal,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expires),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(s.key)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("localuser: sign session: %w", err)
	}
	return token, expires, nil
}
