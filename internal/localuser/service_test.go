package localuser

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"bas-supervisor/internal/api/auth"
	"bas-supervisor/internal/store"
)

const goodPassword = "a-perfectly-fine-passphrase"

func newService(t *testing.T) *Service {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	signer, err := LoadOrCreateSigner(t.TempDir(), "instance-under-test")
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	return New(st, signer)
}

func mustCreate(t *testing.T, s *Service, email, role string, breakGlass bool) User {
	t.Helper()
	u, err := s.Create(CreateInput{
		Email: email, Name: "Test User", Role: role,
		Password: goodPassword, BreakGlass: breakGlass,
	}, "test")
	if err != nil {
		t.Fatalf("create %s: %v", email, err)
	}
	return u
}

func TestAuthenticateIssuesAUsableSession(t *testing.T) {
	s := newService(t)
	created := mustCreate(t, s, "Tech@Example.COM", auth.RoleTechnician, false)

	// Email is normalised on the way in, so the address as typed at the login
	// form does not have to match the case it was created with.
	if created.Email != "tech@example.com" {
		t.Fatalf("email not normalised: %q", created.Email)
	}

	token, expires, user, err := s.Authenticate("TECH@example.com", goodPassword, "10.0.0.5")
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if token == "" || expires.IsZero() {
		t.Fatal("no token issued")
	}
	if user.Role != auth.RoleTechnician {
		t.Errorf("role = %q, want %q", user.Role, auth.RoleTechnician)
	}
	if !s.Allow(user.ID, user.TokenVersion) {
		t.Error("the session just issued was refused by Allow")
	}
}

func TestAuthenticateRejectsBadCredentials(t *testing.T) {
	s := newService(t)
	mustCreate(t, s, "tech@example.com", auth.RoleTechnician, false)

	if _, _, _, err := s.Authenticate("tech@example.com", "wrong-password-entirely", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("wrong password gave %v, want ErrInvalidCredentials", err)
	}
	if _, _, _, err := s.Authenticate("nobody@example.com", goodPassword, ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("unknown email gave %v, want ErrInvalidCredentials", err)
	}
}

// Repeated wrong guesses must stop being answered — a supervisor on a building
// LAN has no other rate limiting in front of it.
func TestLockoutAfterRepeatedFailures(t *testing.T) {
	s := newService(t)
	mustCreate(t, s, "tech@example.com", auth.RoleTechnician, false)

	for i := 0; i < maxFailedAttempts; i++ {
		if _, _, _, err := s.Authenticate("tech@example.com", "nope-not-this-one", ""); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("attempt %d: got %v, want ErrInvalidCredentials", i+1, err)
		}
	}

	// The correct password is now refused too: the lockout is on the account,
	// not on the guess.
	if _, _, _, err := s.Authenticate("tech@example.com", goodPassword, ""); !errors.Is(err, ErrLockedOut) {
		t.Fatalf("after %d failures got %v, want ErrLockedOut", maxFailedAttempts, err)
	}
}

// Changing a password must end sessions issued under the old one.
func TestPasswordChangeRevokesExistingSessions(t *testing.T) {
	s := newService(t)
	u := mustCreate(t, s, "tech@example.com", auth.RoleTechnician, false)

	_, _, session, err := s.Authenticate("tech@example.com", goodPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	if !s.Allow(session.ID, session.TokenVersion) {
		t.Fatal("fresh session was refused")
	}

	if err := s.SetPassword(u.ID, goodPassword, "an-entirely-different-phrase", "test"); err != nil {
		t.Fatalf("set password: %v", err)
	}
	if s.Allow(session.ID, session.TokenVersion) {
		t.Error("a session from before the password change is still accepted")
	}
}

func TestSetPasswordRequiresTheCurrentOneWhenGiven(t *testing.T) {
	s := newService(t)
	u := mustCreate(t, s, "tech@example.com", auth.RoleTechnician, false)

	if err := s.SetPassword(u.ID, "not-the-current-one", "a-brand-new-passphrase", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("got %v, want ErrInvalidCredentials", err)
	}
	// An owner reset passes no current password and must be allowed through.
	if err := s.SetPassword(u.ID, "", "a-brand-new-passphrase", "owner@example.com"); err != nil {
		t.Errorf("owner reset failed: %v", err)
	}
}

func TestDisabledAccountCannotSignIn(t *testing.T) {
	s := newService(t)
	mustCreate(t, s, "owner@example.com", auth.RoleOwner, false)
	tech := mustCreate(t, s, "tech@example.com", auth.RoleTechnician, false)

	disabled := true
	if _, err := s.Update(tech.ID, UpdateInput{Disabled: &disabled}, "owner@example.com"); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if _, _, _, err := s.Authenticate("tech@example.com", goodPassword, ""); !errors.Is(err, ErrAccountDisabled) {
		t.Errorf("got %v, want ErrAccountDisabled", err)
	}
	if s.Allow(tech.ID, 0) {
		t.Error("a disabled account still passes Allow")
	}
}

// The break-glass account is the last way into a supervisor whose uplink is
// down, so nothing may remove it, disable it, or demote it.
func TestBreakGlassAccountIsProtected(t *testing.T) {
	s := newService(t)
	bg := mustCreate(t, s, "onsite@example.com", auth.RoleOwner, true)

	if !bg.BreakGlass {
		t.Fatal("account was not marked break-glass")
	}
	if err := s.Delete(bg.ID, "test"); !errors.Is(err, ErrProtectedAccount) {
		t.Errorf("delete gave %v, want ErrProtectedAccount", err)
	}

	disabled := true
	if _, err := s.Update(bg.ID, UpdateInput{Disabled: &disabled}, "test"); !errors.Is(err, ErrProtectedAccount) {
		t.Errorf("disable gave %v, want ErrProtectedAccount", err)
	}

	viewer := auth.RoleViewer
	if _, err := s.Update(bg.ID, UpdateInput{Role: &viewer}, "test"); !errors.Is(err, ErrProtectedAccount) {
		t.Errorf("demote gave %v, want ErrProtectedAccount", err)
	}

	// A second break-glass account would defeat the point of the first being
	// the one auditable exception.
	_, err := s.Create(CreateInput{
		Email: "another@example.com", Role: auth.RoleOwner,
		Password: goodPassword, BreakGlass: true,
	}, "test")
	if err == nil {
		t.Error("a second break-glass account was created")
	}
}

// Switching local accounts off from the cloud console must not be able to strand
// an operator: the break-glass account keeps working, everything else stops.
func TestCloudPolicyDisablesOrdinaryAccountsOnly(t *testing.T) {
	s := newService(t)
	bg := mustCreate(t, s, "onsite@example.com", auth.RoleOwner, true)
	tech := mustCreate(t, s, "tech@example.com", auth.RoleTechnician, false)

	s.SetPolicy(false)

	if _, _, _, err := s.Authenticate("tech@example.com", goodPassword, ""); !errors.Is(err, ErrLocallyDisabled) {
		t.Errorf("ordinary account gave %v, want ErrLocallyDisabled", err)
	}
	if s.Allow(tech.ID, 0) {
		t.Error("an ordinary account still passes Allow under a disabling policy")
	}

	if _, _, _, err := s.Authenticate("onsite@example.com", goodPassword, ""); err != nil {
		t.Errorf("break-glass account was refused under policy: %v", err)
	}
	if !s.Allow(bg.ID, 0) {
		t.Error("break-glass account was refused by Allow under policy")
	}
}

// A supervisor that has never reached the cloud must not refuse local accounts,
// since that is precisely the situation they exist for.
func TestPolicyDefaultsToEnabled(t *testing.T) {
	if s := newService(t); !s.PolicyEnabled() {
		t.Fatal("local accounts start disabled before the cloud has ever been asked")
	}
}

func TestCannotRemoveTheLastEnabledOwner(t *testing.T) {
	s := newService(t)
	owner := mustCreate(t, s, "owner@example.com", auth.RoleOwner, false)
	mustCreate(t, s, "tech@example.com", auth.RoleTechnician, false)

	if err := s.Delete(owner.ID, "test"); !errors.Is(err, ErrLastOwner) {
		t.Errorf("delete gave %v, want ErrLastOwner", err)
	}
	viewer := auth.RoleViewer
	if _, err := s.Update(owner.ID, UpdateInput{Role: &viewer}, "test"); !errors.Is(err, ErrLastOwner) {
		t.Errorf("demote gave %v, want ErrLastOwner", err)
	}

	// With a second owner in place, the first may go.
	mustCreate(t, s, "owner2@example.com", auth.RoleOwner, false)
	if err := s.Delete(owner.ID, "test"); err != nil {
		t.Errorf("delete with a second owner present failed: %v", err)
	}
}

func TestDuplicateEmailIsRefused(t *testing.T) {
	s := newService(t)
	mustCreate(t, s, "tech@example.com", auth.RoleTechnician, false)

	_, err := s.Create(CreateInput{
		Email: "TECH@example.com", Role: auth.RoleViewer, Password: goodPassword,
	}, "test")
	if !errors.Is(err, ErrEmailTaken) {
		t.Errorf("got %v, want ErrEmailTaken", err)
	}
}

func TestCreateRejectsBadInput(t *testing.T) {
	s := newService(t)

	cases := map[string]CreateInput{
		"no email":      {Email: "", Role: auth.RoleViewer, Password: goodPassword},
		"not an email":  {Email: "nope", Role: auth.RoleViewer, Password: goodPassword},
		"unknown role":  {Email: "a@example.com", Role: "superuser", Password: goodPassword},
		"weak password": {Email: "a@example.com", Role: auth.RoleViewer, Password: "short"},
	}
	for name, in := range cases {
		if _, err := s.Create(in, "test"); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Every local sign-in has to land in the audit trail, and the break-glass one
// has to be distinguishable from an ordinary one.
func TestSignInsAreAudited(t *testing.T) {
	s := newService(t)
	mustCreate(t, s, "onsite@example.com", auth.RoleOwner, true)
	mustCreate(t, s, "tech@example.com", auth.RoleTechnician, false)

	if _, _, _, err := s.Authenticate("tech@example.com", goodPassword, "10.0.0.9"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.Authenticate("onsite@example.com", goodPassword, "10.0.0.9"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.Authenticate("tech@example.com", "wrong-password-here", "10.0.0.9"); err == nil {
		t.Fatal("expected the wrong password to fail")
	}

	events, err := s.Events(50)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, e := range events {
		kinds[e.Kind]++
	}
	for _, want := range []string{EventLogin, EventBreakGlassLogin, EventLoginFailed, EventUserCreated} {
		if kinds[want] == 0 {
			t.Errorf("no %s event recorded (saw %v)", want, kinds)
		}
	}
}

// The heartbeat only marks events reported once the cloud accepts them, so an
// undelivered backlog has to survive being read.
func TestPendingEventsStayPendingUntilMarked(t *testing.T) {
	s := newService(t)
	mustCreate(t, s, "tech@example.com", auth.RoleTechnician, false)

	first, err := s.PendingEvents(50)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) == 0 {
		t.Fatal("creating an account recorded nothing to report")
	}

	again, err := s.PendingEvents(50)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != len(first) {
		t.Fatalf("reading pending events consumed them: %d then %d", len(first), len(again))
	}

	ids := make([]int64, len(first))
	for i, e := range first {
		ids[i] = e.ID
	}
	if err := s.MarkEventsReported(ids); err != nil {
		t.Fatal(err)
	}
	left, err := s.PendingEvents(50)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("%d events still pending after being marked reported", len(left))
	}
}

// The roster is serialised and sent to the cloud console on every heartbeat, so
// it must never carry a password hash. This checks the wire form rather than
// the struct, because that is what actually leaves the building.
func TestRosterCarriesNoSecrets(t *testing.T) {
	s := newService(t)
	mustCreate(t, s, "tech@example.com", auth.RoleTechnician, false)

	roster, err := s.Roster()
	if err != nil {
		t.Fatal(err)
	}
	if len(roster) != 1 {
		t.Fatalf("roster has %d entries, want 1", len(roster))
	}

	encoded, err := json.Marshal(roster)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"argon2", "password", "hash"} {
		if strings.Contains(strings.ToLower(string(encoded)), forbidden) {
			t.Errorf("serialised roster contains %q: %s", forbidden, encoded)
		}
	}
	if !strings.Contains(string(encoded), "tech@example.com") {
		t.Errorf("serialised roster is missing the account it should report: %s", encoded)
	}
}

// A signer must reuse its key across restarts, or every restart would log
// everyone out.
func TestSignerKeyIsStable(t *testing.T) {
	dir := t.TempDir()

	first, err := LoadOrCreateSigner(dir, "instance-under-test")
	if err != nil {
		t.Fatal(err)
	}
	second, err := LoadOrCreateSigner(dir, "instance-under-test")
	if err != nil {
		t.Fatal(err)
	}
	if first.PublicKey().N.Cmp(second.PublicKey().N) != 0 {
		t.Fatal("the session key changed between loads")
	}
}
