package api

import (
	"bas-supervisor/internal/api/auth"
	"bas-supervisor/internal/bus"
	"bas-supervisor/internal/diag"
	"bas-supervisor/internal/engine"
	"bas-supervisor/internal/localuser"
	"bas-supervisor/internal/store"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testPassword = "a-perfectly-fine-passphrase"

// newLocalAuthRouter builds the real router with a working local account
// service, so these tests run the full path a browser takes: POST the
// credentials, get a token back, and use it on a protected route.
func newLocalAuthRouter(t *testing.T) (http.Handler, *localuser.Service) {
	t.Helper()

	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	configDir := t.TempDir()
	signer, err := localuser.LoadOrCreateSigner(configDir, "test-instance")
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	svc := localuser.New(st, signer)

	// A cloud key that signs nothing here. Its presence is the point: these
	// tests prove a local session works while the cloud is entirely absent.
	cloudKey, err := rsa.GenerateKey(rand.Reader, 2048)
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
		CloudKey:   &cloudKey.PublicKey,
		License:    licensedState(),
		ConfigDir:  configDir,
		InstanceID: "test-instance",
		LocalUsers: svc,
	})
	return srv.http.Handler, svc
}

func do(t *testing.T, h http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func login(t *testing.T, h http.Handler, email, password string) (string, string) {
	t.Helper()
	rec := do(t, h, http.MethodPost, "/api/v1/auth/login", "",
		`{"email":"`+email+`","password":"`+password+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login returned %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Token  string `json:"token"`
		Source string `json:"source"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	return out.Token, out.Source
}

// The whole point of local accounts: sign in and drive the station with the
// cloud completely out of the picture.
func TestLocalLoginEndToEnd(t *testing.T) {
	h, svc := newLocalAuthRouter(t)
	if _, err := svc.Create(localuser.CreateInput{
		Email: "onsite@example.com", Name: "On-site owner",
		Role: auth.RoleOwner, Password: testPassword, BreakGlass: true,
	}, "test"); err != nil {
		t.Fatalf("create: %v", err)
	}

	token, source := login(t, h, "onsite@example.com", testPassword)
	if token == "" {
		t.Fatal("no token returned")
	}
	if source != auth.SourceLocal {
		t.Errorf("source = %q, want %q", source, auth.SourceLocal)
	}

	rec := do(t, h, http.MethodGet, "/api/v1/auth/me", token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("/auth/me returned %d: %s", rec.Code, rec.Body.String())
	}
	var me map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}
	if me["source"] != auth.SourceLocal {
		t.Errorf("/auth/me source = %v, want %q", me["source"], auth.SourceLocal)
	}
	if me["role"] != auth.RoleOwner {
		t.Errorf("/auth/me role = %v, want %q", me["role"], auth.RoleOwner)
	}

	// An ordinary protected route, to prove the session is a real one and not
	// just accepted by /auth/me.
	if rec := do(t, h, http.MethodGet, "/api/v1/networks", token, ""); rec.Code != http.StatusOK {
		t.Errorf("/networks with a local session returned %d, want 200", rec.Code)
	}
}

// Roles must apply identically whichever authority issued the session.
func TestLocalSessionRolesAreEnforced(t *testing.T) {
	h, svc := newLocalAuthRouter(t)
	if _, err := svc.Create(localuser.CreateInput{
		Email: "viewer@example.com", Role: auth.RoleViewer, Password: testPassword,
	}, "test"); err != nil {
		t.Fatalf("create: %v", err)
	}

	token, _ := login(t, h, "viewer@example.com", testPassword)

	if rec := do(t, h, http.MethodGet, "/api/v1/points", token, ""); rec.Code != http.StatusOK {
		t.Errorf("viewer GET /points returned %d, want 200", rec.Code)
	}
	// Owner-only.
	if rec := do(t, h, http.MethodGet, "/api/v1/users", token, ""); rec.Code != http.StatusForbidden {
		t.Errorf("viewer GET /users returned %d, want 403", rec.Code)
	}
	// Technician-and-up.
	if rec := do(t, h, http.MethodPost, "/api/v1/sheets", token, `{"id":"s1","name":"x"}`); rec.Code != http.StatusForbidden {
		t.Errorf("viewer POST /sheets returned %d, want 403", rec.Code)
	}
}

// The management routes have to work over a local session, since administering
// local accounts during a cloud outage is the case they exist for.
func TestLocalUserManagementOverALocalSession(t *testing.T) {
	h, svc := newLocalAuthRouter(t)
	if _, err := svc.Create(localuser.CreateInput{
		Email: "onsite@example.com", Role: auth.RoleOwner,
		Password: testPassword, BreakGlass: true,
	}, "test"); err != nil {
		t.Fatalf("create: %v", err)
	}
	token, _ := login(t, h, "onsite@example.com", testPassword)

	rec := do(t, h, http.MethodPost, "/api/v1/users", token,
		`{"email":"night@example.com","name":"Night shift","role":"viewer","password":"`+testPassword+`"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create user returned %d: %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/users", token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list users returned %d", rec.Code)
	}
	var list localUsersResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Users) != 2 {
		t.Errorf("listed %d users, want 2", len(list.Users))
	}
	if !list.HasBreakGlass {
		t.Error("has_break_glass is false with a break-glass account present")
	}
	if !list.LocalAccountsEnabled {
		t.Error("local_accounts_enabled is false by default")
	}

	// The new account can sign in.
	if _, source := login(t, h, "night@example.com", testPassword); source != auth.SourceLocal {
		t.Errorf("new account source = %q", source)
	}

	// Disabling it ends that immediately.
	if rec := do(t, h, http.MethodPatch, "/api/v1/users/"+created.ID, token, `{"disabled":true}`); rec.Code != http.StatusOK {
		t.Fatalf("disable returned %d: %s", rec.Code, rec.Body.String())
	}
	if rec := do(t, h, http.MethodPost, "/api/v1/auth/login", "",
		`{"email":"night@example.com","password":"`+testPassword+`"}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("disabled account login returned %d, want 401", rec.Code)
	}

	// The break-glass account resists removal even from an owner session.
	var bgID string
	for _, u := range list.Users {
		if u.BreakGlass {
			bgID = u.ID
		}
	}
	if rec := do(t, h, http.MethodDelete, "/api/v1/users/"+bgID, token, ""); rec.Code != http.StatusConflict {
		t.Errorf("deleting the break-glass account returned %d, want 409", rec.Code)
	}
}

// Changing your own password must end the session that changed it, or the old
// token would outlive the credential it was issued against.
func TestChangingOwnPasswordEndsTheSession(t *testing.T) {
	h, svc := newLocalAuthRouter(t)
	if _, err := svc.Create(localuser.CreateInput{
		Email: "tech@example.com", Role: auth.RoleTechnician, Password: testPassword,
	}, "test"); err != nil {
		t.Fatalf("create: %v", err)
	}
	token, _ := login(t, h, "tech@example.com", testPassword)

	rec := do(t, h, http.MethodPost, "/api/v1/auth/password", token,
		`{"current_password":"`+testPassword+`","new_password":"an-entirely-different-phrase"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("change password returned %d: %s", rec.Code, rec.Body.String())
	}

	if rec := do(t, h, http.MethodGet, "/api/v1/auth/me", token, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("the old token still worked after a password change (got %d)", rec.Code)
	}
	if _, source := login(t, h, "tech@example.com", "an-entirely-different-phrase"); source != auth.SourceLocal {
		t.Errorf("could not sign in with the new password")
	}
}

// A supervisor with no local account store must not grow the routes, and must
// not answer a local login — there is no local authority to answer it.
func TestUserRoutesAbsentWithoutALocalService(t *testing.T) {
	h := newTestRouter(t, licensedState())
	for _, path := range []string{"/api/v1/users", "/api/v1/users/events"} {
		// 404, not 401: the route is not mounted at all.
		if code := get(t, h, http.MethodGet, path).Code; code != http.StatusNotFound {
			t.Errorf("%s returned %d without a local service, want 404", path, code)
		}
	}
}

// /health is unauthenticated, so it may report whether local sign-in is
// possible but must never leak who could do it.
func TestHealthReportsLocalLoginWithoutLeakingTheRoster(t *testing.T) {
	h, svc := newLocalAuthRouter(t)

	rec := do(t, h, http.MethodGet, "/api/v1/health", "", "")
	var before healthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &before); err != nil {
		t.Fatal(err)
	}
	if before.LocalLogin {
		t.Error("local_login_available is true with no local accounts")
	}
	if !before.Cloud.Reachable {
		t.Error("cloud reported unreachable before any call was attempted")
	}

	if _, err := svc.Create(localuser.CreateInput{
		Email: "onsite@example.com", Role: auth.RoleOwner,
		Password: testPassword, BreakGlass: true,
	}, "test"); err != nil {
		t.Fatalf("create: %v", err)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/health", "", "")
	var after healthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &after); err != nil {
		t.Fatal(err)
	}
	if !after.LocalLogin {
		t.Error("local_login_available is false with an enabled local account")
	}
	if strings.Contains(rec.Body.String(), "onsite@example.com") {
		t.Errorf("unauthenticated /health leaked an account address: %s", rec.Body.String())
	}
}
