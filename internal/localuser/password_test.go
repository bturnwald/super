package localuser

import (
	"strings"
	"testing"
)

func TestHashRoundTrip(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("hash is not argon2id encoded: %q", hash)
	}
	if !VerifyPassword(hash, "correct horse battery staple") {
		t.Error("the correct password did not verify")
	}
	if VerifyPassword(hash, "correct horse battery stapl") {
		t.Error("a wrong password verified")
	}
}

// Two hashes of the same password must differ, or the salt is not doing its job
// and one cracked hash cracks every account that shares the password.
func TestHashesAreSalted(t *testing.T) {
	a, err := HashPassword("a repeated passphrase")
	if err != nil {
		t.Fatal(err)
	}
	b, err := HashPassword("a repeated passphrase")
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("two hashes of the same password are identical — salt is missing")
	}
}

// A hash we cannot parse must deny access, never grant it.
func TestMalformedHashDeniesAccess(t *testing.T) {
	for _, encoded := range []string{
		"",
		"not-a-hash",
		"$argon2id$v=19$m=65536,t=3,p=2$onlyoneparthere",
		"$bcrypt$v=19$m=65536,t=3,p=2$c2FsdA$aGFzaA",
		"$argon2id$v=99$m=65536,t=3,p=2$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$",
	} {
		if VerifyPassword(encoded, "anything") {
			t.Errorf("malformed hash %q granted access", encoded)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	cases := []struct {
		name     string
		password string
		email    string
		ok       bool
	}{
		{"long enough", "a-perfectly-fine-passphrase", "tech@example.com", true},
		{"exactly the minimum", strings.Repeat("x", MinPasswordLength), "", true},
		{"one short of the minimum", strings.Repeat("x", MinPasswordLength-1), "", false},
		{"the classic", "Password1234", "", false},
		{"names the product", "stratum-supervisor-2026", "", false},
		{"contains the email local part", "tech-is-here-now", "tech@example.com", false},
		{"absurdly long", strings.Repeat("y", 300), "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidatePassword(tc.password, tc.email)
			if tc.ok && err != nil {
				t.Fatalf("rejected a valid password: %v", err)
			}
			if !tc.ok && err == nil {
				t.Fatal("accepted a password that should have been refused")
			}
		})
	}
}
