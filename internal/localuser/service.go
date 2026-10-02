// Package localuser implements accounts that live on the supervisor itself.
//
// The cloud remains the primary identity provider: integrator staff sign in
// with their Stratum account and the cloud decides, per instance, who gets in
// and with what role. Local accounts exist for the cases that model cannot
// serve — a building's own operators who will never hold a Stratum account,
// commissioning on a site whose WAN is not live yet, air-gapped installations,
// and the outage where the reason someone needs to reach the supervisor and the
// reason they cannot reach the cloud are the same event.
//
// The known failure mode of local BAS accounts is that they rot: the shared
// password that is never rotated, reused across every site. Two things here
// push against that. Every local account and every local sign-in is reported to
// the cloud console on the next heartbeat, so an integrator can see the whole
// fleet's local accounts rather than discovering them during an incident. And
// an instance owner can switch local accounts off from the console, which this
// package enforces — with one deliberate exception, the break-glass account
// created at activation, which stays usable because a policy fetched from the
// cloud must never be the thing that locks an operator out of a building.
package localuser

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"bas-supervisor/internal/api/auth"
	"bas-supervisor/internal/store"

	"github.com/google/uuid"
)

// Errors returned by Service. Callers map these to HTTP status codes.
var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrAccountDisabled    = errors.New("this account has been disabled")
	ErrLocallyDisabled    = errors.New("local accounts are disabled on this instance")
	ErrLockedOut          = errors.New("too many failed attempts — try again shortly")
	ErrLastOwner          = errors.New("this is the last enabled local owner")
	ErrProtectedAccount   = errors.New("the break-glass account cannot be removed or disabled")
	ErrNotFound           = store.ErrUserNotFound
	ErrEmailTaken         = store.ErrEmailTaken
)

// Failed-attempt throttling. A cloud account sits behind the cloud's own rate
// limiting; a supervisor on a building LAN has only this. The window is short
// enough that a locked-out operator is not stranded, and long enough that an
// online guessing attack is not worth running.
const (
	maxFailedAttempts = 5
	lockoutWindow     = 15 * time.Minute
)

// Audit event kinds, written to the auth_events table and forwarded to the
// cloud console.
const (
	EventLogin           = "local_login"
	EventLoginFailed     = "local_login_failed"
	EventBreakGlassLogin = "break_glass_login"
	EventUserCreated     = "local_user_created"
	EventUserUpdated     = "local_user_updated"
	EventUserDeleted     = "local_user_deleted"
	EventPasswordChanged = "local_password_changed"
)

// User is a local account as the API sees it. It never carries the password
// hash — that value leaves the store only inside Authenticate.
type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	Name         string    `json:"name"`
	Role         string    `json:"role"`
	TokenVersion int       `json:"-"`
	Disabled     bool      `json:"disabled"`
	BreakGlass   bool      `json:"break_glass"`
	CreatedAt    time.Time `json:"created_at"`
	LastLoginAt  time.Time `json:"last_login_at,omitempty"`
}

func fromRow(r store.LocalUserRow) User {
	return User{
		ID:           r.ID,
		Email:        r.Email,
		Name:         r.Name,
		Role:         r.Role,
		TokenVersion: r.TokenVersion,
		Disabled:     r.Disabled,
		BreakGlass:   r.BreakGlass,
		CreatedAt:    r.CreatedAt,
		LastLoginAt:  r.LastLoginAt,
	}
}

// Service is the local account authority: it authenticates, issues sessions,
// answers revocation questions for those sessions, and manages the accounts.
type Service struct {
	st     *store.Store
	signer *Signer

	// enabled carries the cloud's local-accounts policy for this instance. It
	// starts true so a supervisor that has never reached the cloud — the exact
	// situation local accounts exist for — does not refuse them.
	mu       sync.RWMutex
	enabled  bool
	failures map[string]*failureState
}

type failureState struct {
	count int
	until time.Time
}

// New returns a Service backed by st, signing sessions with signer.
func New(st *store.Store, signer *Signer) *Service {
	return &Service{
		st:       st,
		signer:   signer,
		enabled:  true,
		failures: make(map[string]*failureState),
	}
}

// Authority describes this Service to the token verifier: the key that signs
// its sessions, and itself as the answer to whether one is still valid.
func (s *Service) Authority() auth.Authority {
	return auth.Authority{Key: s.signer.PublicKey(), Revoked: s, Source: auth.SourceLocal}
}

// SetPolicy applies the cloud's local-accounts policy for this instance.
// Called from the access sync loop; a cloud outage leaves the last known value
// in place rather than reverting to a default.
func (s *Service) SetPolicy(enabled bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.enabled = enabled
}

// PolicyEnabled reports whether the cloud currently permits local accounts here.
func (s *Service) PolicyEnabled() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.enabled
}

// Allow implements auth.Revocations for locally-signed sessions.
//
// Unlike the cloud's cached member list, this is the authoritative table rather
// than a copy of one, so it fails closed: a token whose account is gone,
// disabled, or on an older token version is refused outright. It also enforces
// the cloud's local-accounts policy on every request, so switching local
// accounts off in the console ends sessions already in flight — except for the
// break-glass account, which the policy never touches.
func (s *Service) Allow(userID string, tokenVersion int) bool {
	row, err := s.st.GetLocalUser(userID)
	if err != nil {
		return false
	}
	if row.Disabled || tokenVersion < row.TokenVersion {
		return false
	}
	if !row.BreakGlass && !s.PolicyEnabled() {
		return false
	}
	return true
}

// Authenticate verifies credentials and issues a session token. The returned
// error is deliberately vague to the caller's caller: distinguishing "no such
// account" from "wrong password" tells an attacker which emails are real.
func (s *Service) Authenticate(email, password, remoteAddr string) (string, time.Time, User, error) {
	email = NormaliseEmail(email)

	if locked, until := s.lockedOut(email); locked {
		s.audit(store.AuthEvent{
			Kind: EventLoginFailed, Email: email, RemoteAddr: remoteAddr,
			Detail: fmt.Sprintf("locked out until %s", until.UTC().Format(time.RFC3339)),
		})
		return "", time.Time{}, User{}, ErrLockedOut
	}

	row, err := s.st.GetLocalUserByEmail(email)
	if err != nil {
		// Hash anyway. Returning early on an unknown email makes the response
		// measurably faster than a wrong password, which is a free account
		// enumeration oracle.
		VerifyPassword(dummyHash, password)
		s.recordFailure(email)
		s.audit(store.AuthEvent{Kind: EventLoginFailed, Email: email, RemoteAddr: remoteAddr, Detail: "no such local account"})
		return "", time.Time{}, User{}, ErrInvalidCredentials
	}

	if !VerifyPassword(row.PasswordHash, password) {
		s.recordFailure(email)
		s.audit(store.AuthEvent{
			Kind: EventLoginFailed, UserID: row.ID, Email: email,
			RemoteAddr: remoteAddr, Detail: "wrong password",
		})
		return "", time.Time{}, User{}, ErrInvalidCredentials
	}

	// Password is correct from here on, so failures stop counting and the
	// remaining refusals can be specific.
	s.clearFailures(email)

	if row.Disabled {
		s.audit(store.AuthEvent{Kind: EventLoginFailed, UserID: row.ID, Email: email, RemoteAddr: remoteAddr, Detail: "account disabled"})
		return "", time.Time{}, User{}, ErrAccountDisabled
	}
	if !row.BreakGlass && !s.PolicyEnabled() {
		s.audit(store.AuthEvent{Kind: EventLoginFailed, UserID: row.ID, Email: email, RemoteAddr: remoteAddr, Detail: "local accounts disabled by policy"})
		return "", time.Time{}, User{}, ErrLocallyDisabled
	}

	u := fromRow(row)
	token, expires, err := s.signer.Sign(u)
	if err != nil {
		return "", time.Time{}, User{}, err
	}

	now := time.Now().UTC()
	if err := s.st.TouchLocalUserLogin(row.ID, now); err != nil {
		// Cosmetic field; never fail a sign-in over it.
		s.audit(store.AuthEvent{Kind: EventLogin, UserID: row.ID, Email: email, RemoteAddr: remoteAddr, Detail: "last-login update failed"})
	}

	kind := EventLogin
	detail := "role " + row.Role
	if row.BreakGlass {
		// The break-glass account is the one credential that bypasses cloud
		// policy, so its use is called out by name rather than folded in with
		// ordinary sign-ins.
		kind = EventBreakGlassLogin
		detail = "break-glass owner sign-in"
	}
	s.audit(store.AuthEvent{Kind: kind, UserID: row.ID, Email: email, RemoteAddr: remoteAddr, Detail: detail})

	u.LastLoginAt = now
	return token, expires, u, nil
}

// dummyHash is a real argon2id hash of an unguessable value, used to spend the
// same time on an unknown email as on a wrong password.
var dummyHash = mustHash()

func mustHash() string {
	h, err := HashPassword("dummy-value-that-is-never-a-password-" + uuid.NewString())
	if err != nil {
		// HashPassword only fails if the system CSPRNG does, in which case
		// nothing else here is trustworthy either.
		panic("localuser: " + err.Error())
	}
	return h
}

// ---- Account management ----

// CreateInput describes a new local account.
type CreateInput struct {
	Email      string
	Name       string
	Role       string
	Password   string
	BreakGlass bool
}

// PendingAccount is a validated account whose password has already been
// hashed. It exists for the activation wizard, which collects the break-glass
// account before the supervisor is licensed and must hold it until provisioning
// succeeds — holding a hash rather than a plaintext password for that window.
//
// The hash field is unexported so the only way to obtain one is PrepareAccount,
// which is also where validation happens.
type PendingAccount struct {
	Email        string
	Name         string
	Role         string
	BreakGlass   bool
	passwordHash string
}

// Valid reports whether this account came from PrepareAccount rather than
// being zero-valued or constructed by hand.
func (p PendingAccount) Valid() bool { return p.passwordHash != "" }

// PrepareAccount validates a proposed account and hashes its password.
func PrepareAccount(in CreateInput) (PendingAccount, error) {
	email := NormaliseEmail(in.Email)
	if email == "" || !strings.Contains(email, "@") {
		return PendingAccount{}, errors.New("a valid email address is required")
	}
	role := in.Role
	if in.BreakGlass {
		// The break-glass account exists to get someone in when nothing else
		// will, which is only useful at the highest privilege.
		role = auth.RoleOwner
	}
	if !auth.ValidRole(role) {
		return PendingAccount{}, fmt.Errorf("unknown role %q", in.Role)
	}
	if err := ValidatePassword(in.Password, email); err != nil {
		return PendingAccount{}, err
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		return PendingAccount{}, err
	}
	return PendingAccount{
		Email:        email,
		Name:         strings.TrimSpace(in.Name),
		Role:         role,
		BreakGlass:   in.BreakGlass,
		passwordHash: hash,
	}, nil
}

// Create validates and adds a local account. actor is recorded in the audit
// trail; pass an empty string where no session exists yet.
func (s *Service) Create(in CreateInput, actor string) (User, error) {
	pending, err := PrepareAccount(in)
	if err != nil {
		return User{}, err
	}
	return s.CreatePrepared(pending, actor)
}

// CreatePrepared adds an account already validated by PrepareAccount.
func (s *Service) CreatePrepared(p PendingAccount, actor string) (User, error) {
	if !p.Valid() {
		return User{}, errors.New("account was not prepared")
	}
	if p.BreakGlass {
		has, err := s.HasBreakGlass()
		if err != nil {
			return User{}, err
		}
		if has {
			return User{}, errors.New("this supervisor already has a break-glass account")
		}
	}

	row := store.LocalUserRow{
		ID:           uuid.NewString(),
		Email:        p.Email,
		Name:         p.Name,
		Role:         p.Role,
		PasswordHash: p.passwordHash,
		BreakGlass:   p.BreakGlass,
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.st.CreateLocalUser(row); err != nil {
		return User{}, err
	}

	detail := "role " + row.Role
	if row.BreakGlass {
		detail += ", break-glass"
	}
	s.audit(store.AuthEvent{Kind: EventUserCreated, UserID: row.ID, Email: row.Email, Detail: detail + actorSuffix(actor)})
	return fromRow(row), nil
}

// List returns every local account.
func (s *Service) List() ([]User, error) {
	rows, err := s.st.ListLocalUsers()
	if err != nil {
		return nil, err
	}
	out := make([]User, 0, len(rows))
	for _, r := range rows {
		out = append(out, fromRow(r))
	}
	return out, nil
}

// Get returns one local account.
func (s *Service) Get(id string) (User, error) {
	row, err := s.st.GetLocalUser(id)
	if err != nil {
		return User{}, err
	}
	return fromRow(row), nil
}

// HasBreakGlass reports whether the supervisor has a break-glass owner. The UI
// uses this to nag: an instance without one has no way back in when the WAN is
// down.
func (s *Service) HasBreakGlass() (bool, error) {
	rows, err := s.st.ListLocalUsers()
	if err != nil {
		return false, err
	}
	for _, r := range rows {
		if r.BreakGlass {
			return true, nil
		}
	}
	return false, nil
}

// UpdateInput carries the mutable fields of an account. Nil fields are left
// unchanged.
type UpdateInput struct {
	Name     *string
	Role     *string
	Disabled *bool
}

// Update changes an account's name, role, or enabled state.
func (s *Service) Update(id string, in UpdateInput, actor string) (User, error) {
	row, err := s.st.GetLocalUser(id)
	if err != nil {
		return User{}, err
	}

	name, role := row.Name, row.Role
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
	}
	if in.Role != nil {
		if !auth.ValidRole(*in.Role) {
			return User{}, fmt.Errorf("unknown role %q", *in.Role)
		}
		role = *in.Role
	}

	// The break-glass account is the offline path in. Demoting it below owner
	// leaves it unable to fix whatever went wrong, so it is pinned.
	if row.BreakGlass && role != auth.RoleOwner {
		return User{}, ErrProtectedAccount
	}
	if in.Disabled != nil && *in.Disabled && row.BreakGlass {
		return User{}, ErrProtectedAccount
	}

	// Refuse any change that would leave no enabled local owner. Without one,
	// the only way to administer local accounts is a cloud session — which is
	// precisely what is unavailable during an outage.
	losingOwner := (row.Role == auth.RoleOwner && !row.Disabled) &&
		(role != auth.RoleOwner || (in.Disabled != nil && *in.Disabled))
	if losingOwner {
		if err := s.requireAnotherOwner(id); err != nil {
			return User{}, err
		}
	}

	if name != row.Name || role != row.Role {
		if err := s.st.UpdateLocalUserProfile(id, name, role); err != nil {
			return User{}, err
		}
	}
	if in.Disabled != nil && *in.Disabled != row.Disabled {
		if err := s.st.SetLocalUserDisabled(id, *in.Disabled); err != nil {
			return User{}, err
		}
	}

	updated, err := s.st.GetLocalUser(id)
	if err != nil {
		return User{}, err
	}
	s.audit(store.AuthEvent{
		Kind: EventUserUpdated, UserID: id, Email: updated.Email,
		Detail: fmt.Sprintf("role %s, disabled=%t%s", updated.Role, updated.Disabled, actorSuffix(actor)),
	})
	return fromRow(updated), nil
}

// SetPassword replaces an account's password. current is verified first when
// non-empty — the path a user takes to change their own — and skipped when an
// owner resets someone else's.
//
// Either way the account's token version is bumped, so every session issued
// under the old password stops working.
func (s *Service) SetPassword(id, current, next, actor string) error {
	row, err := s.st.GetLocalUser(id)
	if err != nil {
		return err
	}
	if current != "" && !VerifyPassword(row.PasswordHash, current) {
		return ErrInvalidCredentials
	}
	if err := ValidatePassword(next, row.Email); err != nil {
		return err
	}
	hash, err := HashPassword(next)
	if err != nil {
		return err
	}
	if err := s.st.SetLocalUserPassword(id, hash); err != nil {
		return err
	}
	s.clearFailures(row.Email)

	how := "reset by owner"
	if current != "" {
		how = "changed by account holder"
	}
	s.audit(store.AuthEvent{Kind: EventPasswordChanged, UserID: id, Email: row.Email, Detail: how + actorSuffix(actor)})
	return nil
}

// Delete removes a local account.
func (s *Service) Delete(id, actor string) error {
	row, err := s.st.GetLocalUser(id)
	if err != nil {
		return err
	}
	if row.BreakGlass {
		return ErrProtectedAccount
	}
	if row.Role == auth.RoleOwner && !row.Disabled {
		if err := s.requireAnotherOwner(id); err != nil {
			return err
		}
	}
	if err := s.st.DeleteLocalUser(id); err != nil {
		return err
	}
	s.audit(store.AuthEvent{Kind: EventUserDeleted, UserID: id, Email: row.Email, Detail: "removed" + actorSuffix(actor)})
	return nil
}

// requireAnotherOwner reports an error unless an enabled owner other than id
// exists.
func (s *Service) requireAnotherOwner(id string) error {
	rows, err := s.st.ListLocalUsers()
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.ID != id && r.Role == auth.RoleOwner && !r.Disabled {
			return nil
		}
	}
	return ErrLastOwner
}

// ---- Audit trail ----

// Events returns the most recent audit entries, newest first.
func (s *Service) Events(limit int) ([]store.AuthEvent, error) {
	return s.st.ListAuthEvents(limit)
}

// RecordCloudLogin notes a successful cloud sign-in in the local audit trail,
// so the station's own record of who was in it is complete rather than covering
// local accounts only.
func (s *Service) RecordCloudLogin(email, remoteAddr string) {
	s.audit(store.AuthEvent{
		Kind: "cloud_login", Source: auth.SourceCloud,
		Email: NormaliseEmail(email), RemoteAddr: remoteAddr,
	})
}

func (s *Service) audit(e store.AuthEvent) {
	if e.Source == "" {
		e.Source = auth.SourceLocal
	}
	// The audit trail must never be the reason a login fails, so a write error
	// is swallowed here; the store logs it.
	_ = s.st.RecordAuthEvent(e)
}

func actorSuffix(actor string) string {
	if actor == "" {
		return ""
	}
	return " (by " + actor + ")"
}

// ---- Failed attempt throttling ----

func (s *Service) lockedOut(email string) (bool, time.Time) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	f := s.failures[email]
	if f == nil || f.until.IsZero() || time.Now().After(f.until) {
		return false, time.Time{}
	}
	return true, f.until
}

func (s *Service) recordFailure(email string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.failures[email]
	if f == nil {
		f = &failureState{}
		s.failures[email] = f
	}
	if !f.until.IsZero() && time.Now().After(f.until) {
		f.count, f.until = 0, time.Time{}
	}
	f.count++
	if f.count >= maxFailedAttempts {
		f.until = time.Now().Add(lockoutWindow)
		f.count = 0
	}
}

func (s *Service) clearFailures(email string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.failures, email)
}

// NormaliseEmail lowercases and trims an address so lookups and the UNIQUE
// index agree on what counts as the same account.
func NormaliseEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// ---- Cloud reporting ----
//
// These satisfy license.Reporter without localuser importing that package: the
// heartbeat holds an interface, and the wiring in cmd/supervisor adapts these
// to it. Nothing here exposes a password hash.

// Roster returns every local account for reporting to the cloud console.
func (s *Service) Roster() ([]User, error) { return s.List() }

// PendingEvents returns audit rows not yet delivered to the cloud.
func (s *Service) PendingEvents(limit int) ([]store.AuthEvent, error) {
	return s.st.UnreportedAuthEvents(limit)
}

// MarkEventsReported records that the cloud has accepted these rows.
func (s *Service) MarkEventsReported(ids []int64) error {
	return s.st.MarkAuthEventsReported(ids)
}
