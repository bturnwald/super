package auth

import (
	"context"
	"crypto/rsa"
	"fmt"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

type contextKey struct{}

// ScopeRuntime is the only token scope this API accepts. The cloud signs
// console sessions and license files with the same RS256 key, so verifying the
// signature alone would let either one drive this supervisor.
const ScopeRuntime = "runtime"

// Token issuers. Two parties may mint a session for this supervisor, and the
// "iss" claim says which one — it selects the verification key, so the issuer a
// token names is the issuer that actually signed it.
//
// The cloud predates this split and stamps no issuer, so its tokens are
// identified by the absence of the claim. Do not give the cloud an issuer
// string without a migration: it would reject every session already in a
// browser's localStorage.
const (
	IssuerCloud = ""
	IssuerLocal = "stratum-local"
)

// Session sources, as reported to the UI so an operator can tell which
// authority let them in.
const (
	SourceCloud = "cloud"
	SourceLocal = "local"
)

// Role names, lowest privilege first.
const (
	RoleViewer     = "viewer"
	RoleTechnician = "technician"
	RoleOwner      = "owner"
)

// roleRank orders the roles for comparison. An unknown or absent role ranks 0
// and is denied by every RequireRole check.
var roleRank = map[string]int{
	RoleViewer:     1,
	RoleTechnician: 2,
	RoleOwner:      3,
}

// ValidRole reports whether s names a role this API understands.
func ValidRole(s string) bool { return roleRank[s] > 0 }

// UserClaims is the JWT payload for a runtime session token, issued either by
// the cloud or by this supervisor. The user ID is read from the standard "sub"
// claim via RegisteredClaims.
type UserClaims struct {
	Email        string `json:"email"`
	IntegratorID string `json:"integrator_id,omitempty"`
	InstanceID   string `json:"instance_id"`
	Role         string `json:"role"`  // "owner" | "technician" | "viewer"
	Scope        string `json:"scope"` // must be "runtime"
	TokenVersion int    `json:"tv"`    // bumped by the issuer to end old sessions

	// Source is filled in after verification from the authority that signed the
	// token, never from the token itself. It is not serialised.
	Source string `json:"-"`

	jwt.RegisteredClaims
}

// UserID returns the authenticated user's ID (the "sub" claim).
func (c *UserClaims) UserID() string { return c.Subject }

// IsLocal reports whether this session was issued by the supervisor itself
// rather than by the cloud.
func (c *UserClaims) IsLocal() bool { return c.Source == SourceLocal }

// Revocations reports whether a session is still good beyond its signature.
//
// A valid signature cannot express revocation: a token stays cryptographically
// intact until it expires, long after the account behind it was removed or its
// password changed. Each authority supplies its own answer — the cloud from a
// cached member list, the supervisor from its own user table.
type Revocations interface {
	Allow(userID string, tokenVersion int) bool
}

// Authority is one party permitted to mint sessions for this supervisor.
type Authority struct {
	Key     *rsa.PublicKey
	Revoked Revocations // nil skips the revocation check
	Source  string      // SourceCloud or SourceLocal
}

// Verifier accepts session tokens from a fixed set of issuers.
type Verifier struct {
	instanceID  string
	authorities map[string]Authority
}

// NewVerifier returns a Verifier that trusts the cloud. Local accounts are
// added separately with RegisterLocal, so a supervisor with no local user store
// (tests, a stripped build) still verifies cloud sessions normally.
func NewVerifier(instanceID string, cloudKey *rsa.PublicKey, cloudRevoked Revocations) *Verifier {
	return &Verifier{
		instanceID: instanceID,
		authorities: map[string]Authority{
			IssuerCloud: {Key: cloudKey, Revoked: cloudRevoked, Source: SourceCloud},
		},
	}
}

// RegisterLocal trusts sessions signed by this supervisor's own key.
func (v *Verifier) RegisterLocal(key *rsa.PublicKey, revoked Revocations) {
	v.authorities[IssuerLocal] = Authority{Key: key, Revoked: revoked, Source: SourceLocal}
}

// Middleware returns a Chi-compatible middleware that validates the Bearer JWT
// on every request. A token is accepted only when its issuer is one this
// supervisor trusts, its signature verifies against that issuer's key, its
// scope is "runtime", and its instance_id matches this supervisor.
//
// The instance check is what makes an access grant binding: an issuer only
// hands out a token naming this instance to someone entitled to drive it.
//
// Unauthenticated or invalid requests receive 401.
func (v *Verifier) Middleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, authority, err := v.extractClaims(r)
			if err != nil {
				writeErr(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			if authority.Revoked != nil && !authority.Revoked.Allow(claims.Subject, claims.TokenVersion) {
				writeErr(w, http.StatusUnauthorized, "session ended — please log in again")
				return
			}
			ctx := context.WithValue(r.Context(), contextKey{}, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireRole returns middleware that rejects any request whose token carries a
// role ranked below min. It must be mounted underneath Verifier.Middleware.
func RequireRole(min string) func(http.Handler) http.Handler {
	need := roleRank[min]
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := ClaimsFromContext(r.Context())
			if !ok || roleRank[claims.Role] < need {
				writeErr(w, http.StatusForbidden, "forbidden")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	fmt.Fprintf(w, `{"error":%q}`, msg)
}

// ClaimsFromContext returns the *UserClaims stored in ctx by the middleware.
func ClaimsFromContext(ctx context.Context) (*UserClaims, bool) {
	c, ok := ctx.Value(contextKey{}).(*UserClaims)
	return c, ok && c != nil
}

func (v *Verifier) extractClaims(r *http.Request) (*UserClaims, Authority, error) {
	raw := bearerToken(r)
	if raw == "" {
		return nil, Authority{}, fmt.Errorf("missing token")
	}

	var authority Authority
	tok, err := jwt.ParseWithClaims(raw, &UserClaims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		claims, ok := t.Claims.(*UserClaims)
		if !ok {
			return nil, fmt.Errorf("invalid claims")
		}
		// The issuer names a key, and only that key can produce a signature
		// that verifies — so a token cannot borrow another issuer's identity to
		// be checked against a laxer revocation list.
		a, known := v.authorities[claims.Issuer]
		if !known || a.Key == nil {
			return nil, fmt.Errorf("untrusted token issuer: %q", claims.Issuer)
		}
		authority = a
		return a.Key, nil
	})
	if err != nil {
		return nil, Authority{}, err
	}
	claims, ok := tok.Claims.(*UserClaims)
	if !ok || !tok.Valid {
		return nil, Authority{}, fmt.Errorf("invalid claims")
	}
	if claims.Scope != ScopeRuntime {
		return nil, Authority{}, fmt.Errorf("wrong token scope: %q", claims.Scope)
	}
	if claims.InstanceID != v.instanceID {
		return nil, Authority{}, fmt.Errorf("token issued for another instance")
	}
	claims.Source = authority.Source
	return claims, authority, nil
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer ")
	}
	return ""
}
