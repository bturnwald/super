package api

import (
	"bas-supervisor/internal/bus"
	"bas-supervisor/internal/diag"
	"bas-supervisor/internal/engine"
	"bas-supervisor/internal/license"
	"bas-supervisor/internal/store"
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"testing"
)

// newTestRouter builds the real router via NewServer so these tests exercise the
// actual route wiring, not a stand-in.
func newTestRouter(t *testing.T, licState *license.LiveState) http.Handler {
	t.Helper()

	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	b := bus.New()
	srv := NewServer(Deps{
		Engine:     engine.New(b),
		Bus:        b,
		Store:      st,
		Diag:       diag.NewRingBuffer(10),
		Addr:       ":0",
		CloudKey:   &key.PublicKey,
		License:    licState,
		ConfigDir:  t.TempDir(),
		InstanceID: "test-instance",
	})
	return srv.http.Handler
}

func licensedState() *license.LiveState {
	return license.NewLiveState(license.ValidationResult{
		State:  license.StateLicensed,
		Claims: &license.Claims{InstanceID: "test-instance", IntegratorID: "integrator-1"},
	})
}

func unlicensedState() *license.LiveState {
	return license.NewLiveState(license.ValidationResult{
		State:  license.StateProvisioning,
		Reason: "license.jwt not found",
	})
}

func get(t *testing.T, h http.Handler, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

// The activation gate has to be mounted on the real routes. While unlicensed a
// passing gate and a missing gate look identical, so the licensed case is what
// actually proves the wiring.
func TestActivationRoutesGatedOnLicenseState(t *testing.T) {
	routes := []struct {
		method, path string
	}{
		{http.MethodGet, "/activate/instance"},
		{http.MethodGet, "/activate/status"},
		{http.MethodPost, "/activate/login"},
		{http.MethodPost, "/activate/otp"},
	}

	licensed := newTestRouter(t, licensedState())
	for _, rt := range routes {
		if code := get(t, licensed, rt.method, rt.path).Code; code != http.StatusGone {
			t.Errorf("licensed: %s %s returned %d, want 410 — gate not mounted?", rt.method, rt.path, code)
		}
	}

	unlicensed := newTestRouter(t, unlicensedState())
	for _, rt := range routes {
		if code := get(t, unlicensed, rt.method, rt.path).Code; code == http.StatusGone {
			t.Errorf("unlicensed: %s %s returned 410; the activation wizard cannot run", rt.method, rt.path)
		}
	}
}

// Public routes stay public in both states — the gate must not overreach.
func TestPublicRoutesUnaffectedByGate(t *testing.T) {
	h := newTestRouter(t, licensedState())
	for _, path := range []string{"/api/v1/health", "/api/v1/license"} {
		if code := get(t, h, http.MethodGet, path).Code; code != http.StatusOK {
			t.Errorf("%s returned %d, want 200", path, code)
		}
	}
}

// Everything behind the session middleware still requires a token.
func TestProtectedRoutesRequireAuth(t *testing.T) {
	h := newTestRouter(t, licensedState())
	for _, path := range []string{"/api/v1/points", "/api/v1/networks", "/api/v1/project", "/api/v1/auth/me"} {
		if code := get(t, h, http.MethodGet, path).Code; code != http.StatusUnauthorized {
			t.Errorf("%s returned %d without a token, want 401", path, code)
		}
	}
}
