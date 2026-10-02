package auth

import (
	"bas-supervisor/internal/access"
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const thisInstance = "11111111-1111-4111-8111-111111111111"

func testKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// sign mints a token the way the cloud would.
func sign(t *testing.T, key *rsa.PrivateKey, claims jwt.MapClaims) string {
	t.Helper()
	if _, ok := claims["exp"]; !ok {
		claims["exp"] = time.Now().Add(time.Hour).Unix()
	}
	s, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// serve runs one request through Middleware and reports whether it reached the
// handler, along with the claims the handler saw.
func serve(t *testing.T, key *rsa.PrivateKey, token string, inner http.Handler) (bool, int, *UserClaims) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/points", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()

	reached := false
	var seen *UserClaims
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		seen, _ = ClaimsFromContext(r.Context())
		if inner != nil {
			inner.ServeHTTP(w, r)
		}
	})
	// nil revocations: these tests cover signature, scope, instance and role.
	// Revocation is covered separately in TestRevokedAccessIsRefused.
	NewVerifier(thisInstance, &key.PublicKey, nil).Middleware()(h).ServeHTTP(rec, req)
	return reached, rec.Code, seen
}

// The cloud signs console sessions, runtime sessions, and license files with one
// RSA key. Only a runtime token issued for this instance may drive this API.
func TestMiddlewareRejectsOtherTokenScopes(t *testing.T) {
	key := testKey(t)

	rejected := map[string]jwt.MapClaims{
		"console session (any registered user)": {
			"sub": "attacker", "email": "attacker@evil.test",
			"integrator_id": "attacker", "account_type": "integrator",
			"scope": "console",
		},
		"license file from a supervisor's disk": {
			"sub": thisInstance, "instance_id": thisInstance,
			"integrator_id": "victim-integrator", "scope": "license",
		},
		"runtime token for a different instance": {
			"sub": "user-b", "email": "b@test.example",
			"instance_id": "22222222-2222-4222-8222-222222222222",
			"role":        "owner", "scope": "runtime",
		},
		"runtime token with no scope claim (pre-fix token)": {
			"sub": "user-c", "instance_id": thisInstance, "role": "owner",
		},
		"expired runtime token": {
			"sub": "user-d", "instance_id": thisInstance, "role": "owner",
			"scope": "runtime", "exp": time.Now().Add(-time.Minute).Unix(),
		},
	}

	for name, claims := range rejected {
		t.Run(name, func(t *testing.T) {
			reached, code, _ := serve(t, key, sign(t, key, claims), nil)
			if reached {
				t.Fatalf("token was accepted but must be rejected")
			}
			if code != http.StatusUnauthorized {
				t.Fatalf("got status %d, want 401", code)
			}
		})
	}
}

func TestMiddlewareRejectsForeignSigningKey(t *testing.T) {
	key, other := testKey(t), testKey(t)
	token := sign(t, other, jwt.MapClaims{
		"sub": "user-a", "instance_id": thisInstance, "role": "owner", "scope": "runtime",
	})
	if reached, _, _ := serve(t, key, token, nil); reached {
		t.Fatal("token signed by an unrelated key was accepted")
	}
}

func TestMiddlewareAcceptsRuntimeTokenForThisInstance(t *testing.T) {
	key := testKey(t)
	token := sign(t, key, jwt.MapClaims{
		"sub": "user-a", "email": "a@test.example",
		"instance_id": thisInstance, "role": "technician", "scope": "runtime",
	})

	reached, code, claims := serve(t, key, token, nil)
	if !reached {
		t.Fatalf("valid runtime token rejected with status %d", code)
	}
	// UserID reads the standard "sub" claim; it was previously tagged
	// "user_id" and so was always empty.
	if got := claims.UserID(); got != "user-a" {
		t.Errorf("UserID() = %q, want %q", got, "user-a")
	}
	if claims.Role != "technician" {
		t.Errorf("Role = %q, want %q", claims.Role, "technician")
	}
}

func TestMiddlewareRejectsMissingToken(t *testing.T) {
	key := testKey(t)
	if reached, _, _ := serve(t, key, "", nil); reached {
		t.Fatal("request with no token was accepted")
	}
}

// A token must not be usable as a credential in the URL on ordinary routes —
// only the /ws handler promotes ?token= into the header.
func TestQueryParamTokenIsNotAccepted(t *testing.T) {
	key := testKey(t)
	token := sign(t, key, jwt.MapClaims{
		"sub": "user-a", "instance_id": thisInstance, "role": "owner", "scope": "runtime",
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/points?token="+token, nil)
	rec := httptest.NewRecorder()
	reached := false
	NewVerifier(thisInstance, &key.PublicKey, nil).Middleware()(http.HandlerFunc(
		func(http.ResponseWriter, *http.Request) { reached = true },
	)).ServeHTTP(rec, req)

	if reached {
		t.Fatal("token in query string was accepted on a non-WebSocket route")
	}
}

// A validly-signed, unexpired token must still be refused once the cloud says
// the user's access was revoked or their password changed.
func TestRevokedAccessIsRefused(t *testing.T) {
	key := testKey(t)

	mint := func(sub string, tv int) string {
		return sign(t, key, jwt.MapClaims{
			"sub": sub, "instance_id": thisInstance,
			"role": "owner", "scope": "runtime", "tv": tv,
		})
	}

	allowed := access.NewList()
	allowed.Set(map[string]int{"alice": 2})

	cases := []struct {
		name  string
		token string
		want  bool
	}{
		{"current token for a listed user", mint("alice", 2), true},
		{"token from before her password change", mint("alice", 1), false},
		{"user removed from the instance", mint("bob", 0), false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/points", nil)
			req.Header.Set("Authorization", "Bearer "+tc.token)
			rec := httptest.NewRecorder()

			reached := false
			NewVerifier(thisInstance, &key.PublicKey, allowed).Middleware()(http.HandlerFunc(
				func(http.ResponseWriter, *http.Request) { reached = true },
			)).ServeHTTP(rec, req)

			if reached != tc.want {
				t.Errorf("reached handler = %v, want %v (status %d)", reached, tc.want, rec.Code)
			}
			if !tc.want && rec.Code != http.StatusUnauthorized {
				t.Errorf("got status %d, want 401", rec.Code)
			}
		})
	}
}

func TestRequireRole(t *testing.T) {
	key := testKey(t)

	cases := []struct {
		role, need string
		want       bool
	}{
		{RoleViewer, RoleViewer, true},
		{RoleViewer, RoleTechnician, false},
		{RoleViewer, RoleOwner, false},
		{RoleTechnician, RoleTechnician, true},
		{RoleTechnician, RoleOwner, false},
		{RoleOwner, RoleOwner, true},
		{RoleOwner, RoleTechnician, true},
		// Tokens issued before roles existed, or with a role we don't know,
		// must fail closed rather than inherit privilege.
		{"", RoleViewer, false},
		{"superuser", RoleViewer, false},
	}

	for _, tc := range cases {
		token := sign(t, key, jwt.MapClaims{
			"sub": "user-a", "instance_id": thisInstance,
			"role": tc.role, "scope": "runtime",
		})

		allowed := false
		guarded := RequireRole(tc.need)(http.HandlerFunc(
			func(http.ResponseWriter, *http.Request) { allowed = true },
		))
		serve(t, key, token, guarded)

		if allowed != tc.want {
			t.Errorf("role %q against RequireRole(%q): allowed=%v, want %v",
				tc.role, tc.need, allowed, tc.want)
		}
	}
}

// The cloud and this supervisor sign with different keys, and the "iss" claim
// picks which one verifies a token. A token cannot name an issuer it was not
// signed by, so it cannot borrow another authority's revocation rules.
func TestIssuerSelectsTheVerificationKey(t *testing.T) {
	cloudKey, localKey := testKey(t), testKey(t)

	base := func(iss string) jwt.MapClaims {
		return jwt.MapClaims{
			"sub": "user-a", "instance_id": thisInstance,
			"role": "owner", "scope": "runtime", "iss": iss,
		}
	}

	v := NewVerifier(thisInstance, &cloudKey.PublicKey, nil)
	v.RegisterLocal(&localKey.PublicKey, nil)

	run := func(token string) (bool, *UserClaims) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/points", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		reached := false
		var seen *UserClaims
		v.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reached = true
			seen, _ = ClaimsFromContext(r.Context())
		})).ServeHTTP(rec, req)
		return reached, seen
	}

	t.Run("cloud token, no issuer claim", func(t *testing.T) {
		ok, claims := run(sign(t, cloudKey, base(IssuerCloud)))
		if !ok {
			t.Fatal("cloud-signed token was refused")
		}
		if claims.Source != SourceCloud {
			t.Errorf("Source = %q, want %q", claims.Source, SourceCloud)
		}
		if claims.IsLocal() {
			t.Error("cloud session reported itself as local")
		}
	})

	t.Run("locally signed token", func(t *testing.T) {
		ok, claims := run(sign(t, localKey, base(IssuerLocal)))
		if !ok {
			t.Fatal("locally signed token was refused")
		}
		if claims.Source != SourceLocal {
			t.Errorf("Source = %q, want %q", claims.Source, SourceLocal)
		}
		if !claims.IsLocal() {
			t.Error("local session did not report itself as local")
		}
	})

	t.Run("local key cannot mint a cloud session", func(t *testing.T) {
		if ok, _ := run(sign(t, localKey, base(IssuerCloud))); ok {
			t.Fatal("a token signed by the local key was accepted as a cloud session")
		}
	})

	t.Run("cloud key cannot mint a local session", func(t *testing.T) {
		if ok, _ := run(sign(t, cloudKey, base(IssuerLocal))); ok {
			t.Fatal("a token signed by the cloud key was accepted as a local session")
		}
	})

	t.Run("unknown issuer", func(t *testing.T) {
		if ok, _ := run(sign(t, cloudKey, base("some-other-supervisor"))); ok {
			t.Fatal("a token naming an unknown issuer was accepted")
		}
	})
}

// A supervisor with no local account store must still verify cloud sessions,
// and must refuse anything claiming to be locally issued.
func TestLocalTokensRefusedWhenNoLocalAuthority(t *testing.T) {
	cloudKey, localKey := testKey(t), testKey(t)
	v := NewVerifier(thisInstance, &cloudKey.PublicKey, nil)

	token := sign(t, localKey, jwt.MapClaims{
		"sub": "user-a", "instance_id": thisInstance,
		"role": "owner", "scope": "runtime", "iss": IssuerLocal,
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/points", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()

	reached := false
	v.Middleware()(http.HandlerFunc(
		func(http.ResponseWriter, *http.Request) { reached = true },
	)).ServeHTTP(rec, req)

	if reached {
		t.Fatal("a local token was accepted by a verifier with no local authority")
	}
}
