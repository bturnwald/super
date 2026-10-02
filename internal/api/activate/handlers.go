package activate

import (
	"bas-supervisor/internal/api/auth"
	"bas-supervisor/internal/license"
	"bas-supervisor/internal/localuser"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"net/http"
	"strings"
)

// cloudBaseURL is the Stratum cloud API base for activation calls.
// Injected at build time via build.ps1 — do not hardcode here.
// See build.ps1 at repo root for usage.
var cloudBaseURL = "https://api.stratum.ecologik.io"

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// MakeGetInstance returns the local instance_id for display in the wizard.
// GET /activate/instance → {"instance_id":"..."}
func MakeGetInstance(state *license.ProvisionState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"instance_id": state.InstanceID})
	}
}

// MakeGetStatus returns the current provisioning step and detail for UI polling.
// GET /activate/status → {"step":"...","detail":"..."}
func MakeGetStatus(state *license.ProvisionState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"step":   string(state.Step()),
			"detail": state.Detail(),
		})
	}
}

// MakeLogin proxies integrator credentials to the cloud auth endpoint.
// Stores the returned session token in memory on success.
// POST /activate/login {"email":"...","password":"..."}
func MakeLogin(state *license.ProvisionState, client *http.Client) http.HandlerFunc {
	type req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var body req
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Email == "" {
			writeError(w, http.StatusBadRequest, "email and password required")
			return
		}

		state.SetStep(license.StepLoggingIn, "Contacting Stratum cloud...")

		payload, _ := json.Marshal(body)
		resp, err := client.Post(cloudBaseURL+"/v1/auth/login", "application/json", bytes.NewReader(payload))
		if err != nil {
			state.SetStep(license.StepError, err.Error())
			writeError(w, http.StatusBadGateway, "cloud unreachable: "+err.Error())
			return
		}
		defer resp.Body.Close()

		respBody, _ := io.ReadAll(resp.Body)

		if resp.StatusCode != http.StatusOK {
			state.SetStep(license.StepError, "login failed")
			var errResp map[string]string
			json.Unmarshal(respBody, &errResp)
			msg := errResp["message"]
			if msg == "" {
				msg = errResp["error"]
			}
			if msg == "" {
				msg = "invalid credentials"
			}
			writeError(w, http.StatusUnauthorized, msg)
			return
		}

		var result map[string]any
		json.Unmarshal(respBody, &result)
		token, _ := result["token"].(string)
		if token == "" {
			state.SetStep(license.StepError, "no token in response")
			writeError(w, http.StatusBadGateway, "unexpected cloud response")
			return
		}

		if jwtAccountType(token) != "integrator" {
			state.SetStep(license.StepError, "integrator account required")
			writeError(w, http.StatusForbidden, "Only integrator accounts can provision instances")
			return
		}

		state.SetSessionToken(token)
		state.SetStep(license.StepIdle, "")
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "account_type": "integrator"})
	}
}

// MakeLocalOwner records the break-glass account the wizard collected.
//
// Nothing is written to the database here — the account is held in memory and
// created by MakeOTP once the instance is licensed. That ordering is
// deliberate: an endpoint that created an owner account outright would have to
// stay unauthenticated, and anything reachable on the building LAN that mints
// an owner is a worse problem than the one this solves.
//
// POST /activate/local-owner {"email","name","password"}
func MakeLocalOwner(state *license.ProvisionState) http.HandlerFunc {
	type req struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var body req
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		account, err := localuser.PrepareAccount(localuser.CreateInput{
			Email:      body.Email,
			Name:       body.Name,
			Role:       auth.RoleOwner,
			Password:   body.Password,
			BreakGlass: true,
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		state.SetPendingOwner(account)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "email": account.Email})
	}
}

// LocalOwnerCreator writes the break-glass account once provisioning succeeds.
// Nil on a build without a local account store, in which case the wizard's
// local-owner step is simply not offered.
type LocalOwnerCreator func(localuser.PendingAccount) error

// MakeOTP validates an OTP provisioning code with the cloud.
// On success it saves license.jwt, creates the break-glass account collected
// earlier in the wizard, calls onProvisioned (to update live license state),
// then responds. onProvisioned runs synchronously so the caller sees licensed
// mode on the very next health check.
// POST /activate/otp {"code":"..."}
func MakeOTP(state *license.ProvisionState, client *http.Client, onProvisioned func(), createOwner LocalOwnerCreator) http.HandlerFunc {
	type req struct {
		Code string `json:"code"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var body req
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Code == "" {
			writeError(w, http.StatusBadRequest, "code required")
			return
		}

		state.SetStep(license.StepProvisioning, "Validating provisioning code...")

		payload, _ := json.Marshal(map[string]string{
			"otp_code":    body.Code,
			"instance_id": state.InstanceID,
		})
		resp, err := client.Post(cloudBaseURL+"/v1/instances/provision", "application/json", bytes.NewReader(payload))
		if err != nil {
			state.SetStep(license.StepError, err.Error())
			writeError(w, http.StatusBadGateway, "cloud unreachable: "+err.Error())
			return
		}
		defer resp.Body.Close()

		if err := handleProvisionResponse(resp, state); err != nil {
			writeError(w, http.StatusUnauthorized, err.Error())
			return
		}

		// The license is saved, so the supervisor is licensed from here on
		// whatever else happens. A failure to write the break-glass account is
		// therefore reported but not fatal — the operator can create one from
		// the Users page, and undoing a successful provision to punish a
		// secondary failure would be worse.
		localOwnerCreated := false
		if account, ok := state.PendingOwner().(localuser.PendingAccount); ok && createOwner != nil {
			if err := createOwner(account); err != nil {
				log.Printf("activate: create break-glass account: %v", err)
			} else {
				localOwnerCreated = true
				state.ClearPendingOwner()
			}
		}

		if onProvisioned != nil {
			onProvisioned()
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":                  true,
			"local_owner_created": localOwnerCreated,
		})
	}
}

// jwtAccountType extracts the account_type claim from a JWT payload without verifying the signature.
// Safe when the token was received directly from the cloud over HTTPS.
func jwtAccountType(token string) string {
	parts := strings.SplitN(token, ".", 3)
	if len(parts) < 2 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		return ""
	}
	t, _ := claims["account_type"].(string)
	return t
}

// handleProvisionResponse reads the license JWT from a cloud provision response,
// saves it to disk, and signals provisioning complete.
func handleProvisionResponse(resp *http.Response, state *license.ProvisionState) error {
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		state.SetStep(license.StepError, "provisioning failed")
		var errResp map[string]string
		json.Unmarshal(body, &errResp)
		msg := errResp["message"]
		if msg == "" {
			msg = errResp["error"]
		}
		if msg == "" {
			msg = "provisioning failed"
		}
		return &httpError{msg}
	}

	var result map[string]any
	json.Unmarshal(body, &result)
	rawToken, _ := result["license_token"].(string)
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		state.SetStep(license.StepError, "no license token in response")
		return &httpError{"unexpected cloud response: missing license_token"}
	}

	if err := license.SaveLicense(state.ConfigDir, rawToken); err != nil {
		state.SetStep(license.StepError, "failed to save license")
		return &httpError{"save license: " + err.Error()}
	}

	state.SetStep(license.StepComplete, "Licensed!")
	state.SignalDone()
	return nil
}

// makeSPAHandler returns a handler that serves the React SPA from the embedded FS,
// falling back to index.html for any path not found (React Router support).
func makeSPAHandler(spaFS fs.FS) http.HandlerFunc {
	fileServer := http.FileServer(http.FS(spaFS))
	return func(w http.ResponseWriter, r *http.Request) {
		// Try the file as-is first.
		_, err := spaFS.Open(strings.TrimPrefix(r.URL.Path, "/"))
		if err != nil {
			// Not found — serve index.html so React Router handles the route.
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/"
			fileServer.ServeHTTP(w, r2)
			return
		}
		fileServer.ServeHTTP(w, r)
	}
}

type httpError struct{ msg string }

func (e *httpError) Error() string { return e.msg }
