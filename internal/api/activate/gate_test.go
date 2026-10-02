package activate

import (
	"bas-supervisor/internal/license"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func unlicensed() *license.LiveState {
	return license.NewLiveState(license.ValidationResult{
		State:  license.StateProvisioning,
		Reason: "license.jwt not found",
	})
}

func licensed() *license.LiveState {
	return license.NewLiveState(license.ValidationResult{
		State:  license.StateLicensed,
		Claims: &license.Claims{InstanceID: "i1", IntegratorID: "integrator-1"},
	})
}

// call runs one request through the gate and reports whether the handler ran.
func call(licState *license.LiveState, method, path string) (bool, *httptest.ResponseRecorder) {
	reached := false
	h := OnlyWhileUnlicensed(licState)(http.HandlerFunc(
		func(http.ResponseWriter, *http.Request) { reached = true },
	))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return reached, rec
}

// Before activation the wizard has to work.
func TestActivationRoutesOpenWhileUnlicensed(t *testing.T) {
	for _, path := range []string{"/activate/instance", "/activate/status", "/activate/login", "/activate/otp"} {
		if reached, _ := call(unlicensed(), http.MethodGet, path); !reached {
			t.Errorf("%s was blocked while unlicensed; the wizard could not run", path)
		}
	}
}

// After activation they must all close — /activate/login in particular is an
// unauthenticated proxy that reports whether cloud credentials are valid.
func TestActivationRoutesClosedOnceLicensed(t *testing.T) {
	for _, path := range []string{"/activate/instance", "/activate/status", "/activate/login", "/activate/otp"} {
		reached, rec := call(licensed(), http.MethodPost, path)
		if reached {
			t.Errorf("%s still reachable after activation", path)
		}
		if rec.Code != http.StatusGone {
			t.Errorf("%s returned %d, want 410", path, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Errorf("%s returned Content-Type %q, want JSON so the wizard can render the message", path, ct)
		}
		if !strings.Contains(rec.Body.String(), "already activated") {
			t.Errorf("%s body did not explain why: %s", path, rec.Body.String())
		}
	}
}

// Activation flips the state mid-flight: the request that provisions the
// supervisor is still unlicensed when the gate runs and must be allowed
// through, while the next one is refused.
func TestGateClosesAfterStateFlips(t *testing.T) {
	licState := unlicensed()

	activating := OnlyWhileUnlicensed(licState)(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			// Stands in for onProvisioned() running inside MakeOTP.
			licState.Set(license.ValidationResult{
				State:  license.StateLicensed,
				Claims: &license.Claims{InstanceID: "i1"},
			})
		},
	))
	rec := httptest.NewRecorder()
	activating.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/activate/otp", nil))
	if rec.Code == http.StatusGone {
		t.Fatal("the activating request was refused by its own gate")
	}

	if reached, after := call(licState, http.MethodPost, "/activate/otp"); reached || after.Code != http.StatusGone {
		t.Error("gate did not close after activation completed")
	}
}
