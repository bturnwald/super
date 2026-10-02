package activate

import (
	"bas-supervisor/internal/license"
	"net/http"
)

// OnlyWhileUnlicensed rejects activation requests once the supervisor holds a
// valid license.
//
// These routes are mounted on the main API server, which runs for the life of
// the process, so without this gate they stay open forever. That matters most
// for /activate/login: it forwards arbitrary credentials to the cloud and
// reports whether they worked, which turns a commissioned building controller
// into an unauthenticated credential-testing oracle. /activate/otp and
// /activate/instance are closed for the same reason.
//
// The check is per-request rather than at mount time because activation happens
// while the server is running — the request that provisions the supervisor is
// still unlicensed when the gate runs, and every request after it is not.
//
// 410 Gone is deliberate: an operator who lands here after activation gets a
// clear answer, and it discloses nothing new, since the unauthenticated
// /api/v1/health and /api/v1/license endpoints already report licensed state.
func OnlyWhileUnlicensed(licState *license.LiveState) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if licState.Licensed() {
				writeError(w, http.StatusGone, "this supervisor is already activated")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
