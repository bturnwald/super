package api

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"

	"bas-supervisor/internal/api/auth"
	"bas-supervisor/internal/localuser"

	"github.com/go-chi/chi/v5"
)

// ---- Local user management ----
//
// These routes administer accounts that live on this supervisor. They are owner
// only, and they never touch cloud accounts: a Stratum user's role on this
// instance is granted in the console and arrives with their token.

type localUsersResponse struct {
	Users []localuser.User `json:"users"`
	// LocalAccountsEnabled mirrors the instance policy set in the cloud
	// console. When false the UI keeps the page readable but explains why
	// sign-in is refused, rather than silently failing at the login form.
	LocalAccountsEnabled bool `json:"local_accounts_enabled"`
	// HasBreakGlass is false on any supervisor upgraded from a build that
	// predates local accounts. The UI prompts for one — without it there is no
	// way into this station while the cloud is unreachable.
	HasBreakGlass bool `json:"has_break_glass"`
}

// makeListLocalUsers returns every local account plus the instance's policy.
// GET /api/v1/users
func makeListLocalUsers(svc *localuser.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		users, err := svc.List()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		hasBG, err := svc.HasBreakGlass()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if users == nil {
			users = []localuser.User{}
		}
		writeJSON(w, http.StatusOK, localUsersResponse{
			Users:                users,
			LocalAccountsEnabled: svc.PolicyEnabled(),
			HasBreakGlass:        hasBG,
		})
	}
}

// makeCreateLocalUser adds a local account.
// POST /api/v1/users {"email","name","role","password","break_glass"}
func makeCreateLocalUser(svc *localuser.Service) http.HandlerFunc {
	type req struct {
		Email      string `json:"email"`
		Name       string `json:"name"`
		Role       string `json:"role"`
		Password   string `json:"password"`
		BreakGlass bool   `json:"break_glass"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var body req
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		user, err := svc.Create(localuser.CreateInput{
			Email:      body.Email,
			Name:       body.Name,
			Role:       body.Role,
			Password:   body.Password,
			BreakGlass: body.BreakGlass,
		}, actorFrom(r))
		if err != nil {
			writeUserError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, user)
	}
}

// makeUpdateLocalUser changes a local account's name, role, or enabled state.
// PATCH /api/v1/users/{id} {"name"?,"role"?,"disabled"?}
func makeUpdateLocalUser(svc *localuser.Service) http.HandlerFunc {
	type req struct {
		Name     *string `json:"name"`
		Role     *string `json:"role"`
		Disabled *bool   `json:"disabled"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		var body req
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		// Disabling yourself succeeds and then locks you out of the page you
		// did it from. Refuse it rather than let an owner do it by accident.
		if body.Disabled != nil && *body.Disabled && isSelf(r, id) {
			writeError(w, http.StatusConflict, "you cannot disable your own account")
			return
		}

		user, err := svc.Update(id, localuser.UpdateInput{
			Name:     body.Name,
			Role:     body.Role,
			Disabled: body.Disabled,
		}, actorFrom(r))
		if err != nil {
			writeUserError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, user)
	}
}

// makeResetLocalUserPassword sets another account's password without knowing
// the old one. Owner only, and every use lands in the audit trail.
// POST /api/v1/users/{id}/password {"password"}
func makeResetLocalUserPassword(svc *localuser.Service) http.HandlerFunc {
	type req struct {
		Password string `json:"password"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var body req
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if err := svc.SetPassword(chi.URLParam(r, "id"), "", body.Password, actorFrom(r)); err != nil {
			writeUserError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// makeDeleteLocalUser removes a local account.
// DELETE /api/v1/users/{id}
func makeDeleteLocalUser(svc *localuser.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if isSelf(r, id) {
			writeError(w, http.StatusConflict, "you cannot delete your own account")
			return
		}
		if err := svc.Delete(id, actorFrom(r)); err != nil {
			writeUserError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// makeListAuthEvents returns the sign-in audit trail held on this supervisor.
// The same rows are forwarded to the cloud console on each heartbeat; this is
// the copy an operator can read during an outage.
// GET /api/v1/users/events?limit=N
func makeListAuthEvents(svc *localuser.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit := 100
		if v := r.URL.Query().Get("limit"); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				limit = n
			}
		}
		events, err := svc.Events(limit)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"events": events})
	}
}

// makeChangeOwnPassword lets a local user change their own password by proving
// they know the current one. Cloud users are refused: their password lives in
// the cloud and is changed in the console.
// POST /api/v1/auth/password {"current_password","new_password"}
func makeChangeOwnPassword(svc *localuser.Service) http.HandlerFunc {
	type req struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := auth.ClaimsFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if !claims.IsLocal() {
			writeError(w, http.StatusConflict,
				"this is a Stratum cloud account — change its password in the cloud console")
			return
		}

		var body req
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if body.Current == "" {
			writeError(w, http.StatusBadRequest, "current password is required")
			return
		}
		if err := svc.SetPassword(claims.UserID(), body.Current, body.New, claims.Email); err != nil {
			writeUserError(w, err)
			return
		}
		// The token version just moved, so the caller's own session is now
		// stale. Saying so lets the UI send them back to the login form instead
		// of letting the next request fail as an unexplained 401.
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "session_ended": true})
	}
}

// writeUserError maps a localuser error to the status code that describes it.
func writeUserError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, localuser.ErrNotFound):
		writeError(w, http.StatusNotFound, "no such local account")
	case errors.Is(err, localuser.ErrEmailTaken):
		writeError(w, http.StatusConflict, "a local account with that email already exists")
	case errors.Is(err, localuser.ErrLastOwner):
		writeError(w, http.StatusConflict,
			"this is the last enabled local owner — promote another account first")
	case errors.Is(err, localuser.ErrProtectedAccount):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, localuser.ErrInvalidCredentials):
		writeError(w, http.StatusBadRequest, "current password is incorrect")
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

// actorFrom names the session making a change, for the audit trail.
func actorFrom(r *http.Request) string {
	if claims, ok := auth.ClaimsFromContext(r.Context()); ok {
		if claims.Email != "" {
			return claims.Email
		}
		return claims.UserID()
	}
	return ""
}

func isSelf(r *http.Request, id string) bool {
	claims, ok := auth.ClaimsFromContext(r.Context())
	return ok && claims.IsLocal() && claims.UserID() == id
}

// clientAddr is the address recorded in the audit trail. RealIP middleware has
// already applied any trusted proxy headers by the time this runs.
func clientAddr(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
