package localuser

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2id parameters. These are the RFC 9106 "second recommended" settings
// (64 MiB, 3 passes), which a supervisor — even a small industrial PC — can
// afford at the rate humans log in, and which make an offline attack against a
// stolen config.db expensive. The cost is encoded in every hash, so raising
// these later re-hashes on next sign-in rather than invalidating stored hashes.
const (
	argonTime    = 3
	argonMemory  = 64 * 1024 // KiB
	argonThreads = 2
	argonKeyLen  = 32
	argonSaltLen = 16
)

// MinPasswordLength is the floor for a local account.
//
// It is longer than the cloud's 8 deliberately. A cloud account sits behind
// rate limiting, lockout, and (eventually) MFA that a supervisor in a
// mechanical room does not have, and local accounts are the credentials that
// historically rot on BAS installations — the Niagara station whose password
// has been "admin" since 2014. Length is the one control available here.
const MinPasswordLength = 12

// ErrWeakPassword is returned by ValidatePassword.
var ErrWeakPassword = errors.New("password does not meet the minimum requirements")

// commonWeak are the strings that show up on real building controllers. This is
// not a serious dictionary check — it is a guard against the specific passwords
// an integrator types when they are standing in a boiler room and in a hurry.
var commonWeak = []string{
	"password", "stratum", "supervisor", "administrator", "building",
	"12345678", "changeme", "letmein", "qwerty", "niagara", "bacnet",
}

// ValidatePassword reports whether a proposed password is acceptable. email may
// be empty; when given, a password derived from it is rejected.
func ValidatePassword(password, email string) error {
	if len(password) < MinPasswordLength {
		return fmt.Errorf("%w: use at least %d characters", ErrWeakPassword, MinPasswordLength)
	}
	if len(password) > 256 {
		// Bounded so a huge input cannot turn one login into a memory-hard DoS.
		return fmt.Errorf("%w: must be 256 characters or fewer", ErrWeakPassword)
	}
	lower := strings.ToLower(password)
	for _, weak := range commonWeak {
		if strings.Contains(lower, weak) {
			return fmt.Errorf("%w: it contains %q, which is among the first things an attacker tries", ErrWeakPassword, weak)
		}
	}
	if email != "" {
		local, _, _ := strings.Cut(strings.ToLower(email), "@")
		if local != "" && strings.Contains(lower, local) {
			return fmt.Errorf("%w: it must not contain your email address", ErrWeakPassword)
		}
	}
	return nil
}

// HashPassword returns an argon2id hash in the standard encoded form, which
// carries the parameters and salt alongside the digest.
func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("localuser: read salt: %w", err)
	}
	sum := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(sum),
	), nil
}

// VerifyPassword reports whether password matches the encoded hash. It returns
// false for any malformed hash rather than an error, so a corrupted row denies
// access instead of granting it.
func VerifyPassword(encoded, password string) bool {
	params, salt, want, err := decodeHash(encoded)
	if err != nil {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, params.time, params.memory, params.threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

type argonParams struct {
	memory  uint32
	time    uint32
	threads uint8
}

func decodeHash(encoded string) (argonParams, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	// ["", "argon2id", "v=19", "m=...,t=...,p=...", salt, hash]
	if len(parts) != 6 || parts[1] != "argon2id" {
		return argonParams{}, nil, nil, errors.New("localuser: unrecognised password hash")
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return argonParams{}, nil, nil, errors.New("localuser: unsupported argon2 version")
	}

	var p argonParams
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.time, &p.threads); err != nil {
		return argonParams{}, nil, nil, errors.New("localuser: unreadable argon2 parameters")
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return argonParams{}, nil, nil, errors.New("localuser: unreadable salt")
	}
	sum, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(sum) == 0 {
		return argonParams{}, nil, nil, errors.New("localuser: unreadable digest")
	}
	return p, salt, sum, nil
}
