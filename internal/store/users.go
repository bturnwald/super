package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrUserNotFound is returned when no local account matches the lookup.
var ErrUserNotFound = errors.New("store: local user not found")

// ErrEmailTaken is returned when a create or email change collides with an
// existing local account.
var ErrEmailTaken = errors.New("store: a local account with that email already exists")

// LocalUserRow is a local account as persisted. Email is always stored
// lowercased; callers normalise before calling, so a plain UNIQUE index behaves
// as a case-insensitive one.
//
// TokenVersion is what makes a locally-signed session revocable: it is stamped
// into every token this account is issued and bumped whenever the password
// changes or the account is disabled, which invalidates every session already
// out in the world without waiting for it to expire.
//
// BreakGlass marks the account created during activation. It is the last way
// into a supervisor whose uplink is down, so it cannot be deleted or disabled
// and it is exempt from the cloud's local-accounts policy — see
// localuser.Service.
type LocalUserRow struct {
	ID           string
	Email        string
	Name         string
	Role         string
	PasswordHash string
	TokenVersion int
	Disabled     bool
	BreakGlass   bool
	CreatedAt    time.Time
	LastLoginAt  time.Time
}

const localUserCols = `id, email, name, role, password_hash, token_version, disabled, break_glass, created_at, last_login_at`

type scanner interface{ Scan(...any) error }

func scanLocalUser(sc scanner) (LocalUserRow, error) {
	var (
		u                    LocalUserRow
		disabled, breakGlass int
		created, lastLogin   int64
	)
	err := sc.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.PasswordHash,
		&u.TokenVersion, &disabled, &breakGlass, &created, &lastLogin)
	if err != nil {
		return LocalUserRow{}, err
	}
	u.Disabled = disabled != 0
	u.BreakGlass = breakGlass != 0
	if created > 0 {
		u.CreatedAt = time.Unix(created, 0).UTC()
	}
	if lastLogin > 0 {
		u.LastLoginAt = time.Unix(lastLogin, 0).UTC()
	}
	return u, nil
}

// CreateLocalUser inserts a new local account. Email must already be normalised.
func (s *Store) CreateLocalUser(u LocalUserRow) error {
	created := u.CreatedAt
	if created.IsZero() {
		created = time.Now().UTC()
	}
	_, err := s.config.ExecContext(context.Background(),
		`INSERT INTO local_users(`+localUserCols+`) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		u.ID, u.Email, u.Name, u.Role, u.PasswordHash, u.TokenVersion,
		boolToInt(u.Disabled), boolToInt(u.BreakGlass), created.Unix(), int64(0),
	)
	if isUniqueViolation(err) {
		return ErrEmailTaken
	}
	return err
}

// GetLocalUserByEmail looks up an account by its normalised email.
func (s *Store) GetLocalUserByEmail(email string) (LocalUserRow, error) {
	row := s.config.QueryRowContext(context.Background(),
		`SELECT `+localUserCols+` FROM local_users WHERE email=?`, email)
	u, err := scanLocalUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return LocalUserRow{}, ErrUserNotFound
	}
	return u, err
}

// GetLocalUser looks up an account by ID.
func (s *Store) GetLocalUser(id string) (LocalUserRow, error) {
	row := s.config.QueryRowContext(context.Background(),
		`SELECT `+localUserCols+` FROM local_users WHERE id=?`, id)
	u, err := scanLocalUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return LocalUserRow{}, ErrUserNotFound
	}
	return u, err
}

// ListLocalUsers returns every local account, oldest first so the break-glass
// account created during activation leads the list.
func (s *Store) ListLocalUsers() ([]LocalUserRow, error) {
	rows, err := s.config.QueryContext(context.Background(),
		`SELECT `+localUserCols+` FROM local_users ORDER BY created_at, email`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []LocalUserRow
	for rows.Next() {
		u, err := scanLocalUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// UpdateLocalUserProfile changes the display name and role of an account.
func (s *Store) UpdateLocalUserProfile(id, name, role string) error {
	return s.affectOne(`UPDATE local_users SET name=?, role=? WHERE id=?`, name, role, id)
}

// SetLocalUserDisabled enables or disables an account, bumping the token
// version so any session it already holds stops working immediately.
func (s *Store) SetLocalUserDisabled(id string, disabled bool) error {
	return s.affectOne(
		`UPDATE local_users SET disabled=?, token_version=token_version+1 WHERE id=?`,
		boolToInt(disabled), id)
}

// SetLocalUserPassword replaces the stored hash and bumps the token version,
// which ends every session issued under the old password.
func (s *Store) SetLocalUserPassword(id, hash string) error {
	return s.affectOne(
		`UPDATE local_users SET password_hash=?, token_version=token_version+1 WHERE id=?`,
		hash, id)
}

// TouchLocalUserLogin records a successful sign-in time. Best-effort: a failure
// here must not fail the login itself.
func (s *Store) TouchLocalUserLogin(id string, at time.Time) error {
	_, err := s.config.ExecContext(context.Background(),
		`UPDATE local_users SET last_login_at=? WHERE id=?`, at.Unix(), id)
	return err
}

// DeleteLocalUser removes an account permanently.
func (s *Store) DeleteLocalUser(id string) error {
	return s.affectOne(`DELETE FROM local_users WHERE id=?`, id)
}

// CountEnabledLocalOwners reports how many enabled owner accounts exist, so
// callers can refuse a change that would leave the station with none.
func (s *Store) CountEnabledLocalOwners() (int, error) {
	var n int
	err := s.config.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM local_users WHERE role='owner' AND disabled=0`).Scan(&n)
	return n, err
}

func (s *Store) affectOne(query string, args ...any) error {
	res, err := s.config.ExecContext(context.Background(), query, args...)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrEmailTaken
		}
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrUserNotFound
	}
	return nil
}

// ---- Auth events ----

// AuthEvent is one entry in the sign-in audit trail.
type AuthEvent struct {
	ID         int64     `json:"id"`
	Timestamp  time.Time `json:"timestamp"`
	Kind       string    `json:"kind"`
	Source     string    `json:"source"`
	UserID     string    `json:"user_id,omitempty"`
	Email      string    `json:"email,omitempty"`
	RemoteAddr string    `json:"remote_addr,omitempty"`
	Detail     string    `json:"detail,omitempty"`
}

// RecordAuthEvent appends to the audit trail.
func (s *Store) RecordAuthEvent(e AuthEvent) error {
	ts := e.Timestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	source := e.Source
	if source == "" {
		source = "local"
	}
	_, err := s.config.ExecContext(context.Background(),
		`INSERT INTO auth_events(ts, kind, source, user_id, email, remote_addr, detail, reported)
		 VALUES(?,?,?,?,?,?,?,0)`,
		ts.Unix(), e.Kind, source, e.UserID, e.Email, e.RemoteAddr, e.Detail)
	return err
}

// ListAuthEvents returns the most recent events, newest first.
func (s *Store) ListAuthEvents(limit int) ([]AuthEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	return s.queryAuthEvents(
		`SELECT id, ts, kind, source, user_id, email, remote_addr, detail
		 FROM auth_events ORDER BY id DESC LIMIT ?`, limit)
}

// UnreportedAuthEvents returns the oldest events not yet shipped to the cloud,
// so the heartbeat forwards them in order.
func (s *Store) UnreportedAuthEvents(limit int) ([]AuthEvent, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	return s.queryAuthEvents(
		`SELECT id, ts, kind, source, user_id, email, remote_addr, detail
		 FROM auth_events WHERE reported=0 ORDER BY id LIMIT ?`, limit)
}

// MarkAuthEventsReported flags events as delivered to the cloud. Called only
// after the cloud acknowledges them, so a failed heartbeat retries rather than
// dropping the audit trail.
func (s *Store) MarkAuthEventsReported(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	q := `UPDATE auth_events SET reported=1 WHERE id IN (?` +
		strings.Repeat(",?", len(ids)-1) + `)`
	_, err := s.config.ExecContext(context.Background(), q, args...)
	return err
}

// TrimAuthEvents deletes reported events older than the cutoff. Unreported
// events are kept regardless of age — an instance that has been offline for a
// year should still deliver its audit trail when it comes back.
func (s *Store) TrimAuthEvents(before time.Time) error {
	_, err := s.config.ExecContext(context.Background(),
		`DELETE FROM auth_events WHERE reported=1 AND ts < ?`, before.Unix())
	if err != nil {
		return fmt.Errorf("store: trim auth events: %w", err)
	}
	return nil
}

func (s *Store) queryAuthEvents(query string, args ...any) ([]AuthEvent, error) {
	rows, err := s.config.QueryContext(context.Background(), query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []AuthEvent
	for rows.Next() {
		var (
			e  AuthEvent
			ts int64
		)
		if err := rows.Scan(&e.ID, &ts, &e.Kind, &e.Source, &e.UserID, &e.Email, &e.RemoteAddr, &e.Detail); err != nil {
			return nil, err
		}
		e.Timestamp = time.Unix(ts, 0).UTC()
		out = append(out, e)
	}
	return out, rows.Err()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// isUniqueViolation reports whether err is a UNIQUE constraint failure. The
// modernc driver surfaces these as a plain error string, so matching the
// message is the available option.
func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}
