package api

import (
	"bas-supervisor/internal/access"
	"bas-supervisor/internal/api/activate"
	"bas-supervisor/internal/api/auth"
	"bas-supervisor/internal/api/ws"
	"bas-supervisor/internal/bus"
	"bas-supervisor/internal/cloudlink"
	"bas-supervisor/internal/diag"
	"bas-supervisor/internal/engine"
	"bas-supervisor/internal/license"
	"bas-supervisor/internal/localuser"
	"bas-supervisor/internal/store"
	"context"
	"crypto/rsa"
	"crypto/tls"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// Server is the HTTP + WebSocket API server.
type Server struct {
	http *http.Server
	hub  *ws.Hub
}

// Deps is everything the API server needs. It is a struct rather than a
// parameter list because the list had outgrown the point where the call site
// was readable.
type Deps struct {
	Engine  *engine.Engine
	Bus     *bus.Bus
	Store   *store.Store
	Diag    *diag.RingBuffer
	Addr    string
	License *license.LiveState

	// CloudKey verifies session tokens and license files signed by the Stratum
	// cloud. LocalUsers, when set, brings its own key for the sessions this
	// supervisor signs itself.
	CloudKey *rsa.PublicKey

	// ConfigDir and InstanceID let the activate handler save and re-validate
	// the license.
	ConfigDir  string
	InstanceID string

	// SPA serves the React app; nil in dev mode, where Vite serves it instead.
	SPA fs.FS

	// TLS enables HTTPS when non-nil. Pass nil to serve plaintext HTTP (dev, or
	// behind a TLS-terminating reverse proxy).
	TLS *tls.Config

	// Access is the cached cloud member list, which carries revocations to
	// cloud-issued sessions.
	Access *access.List

	// LocalUsers authenticates accounts held on this supervisor. Nil disables
	// local sign-in entirely and unmounts the user-management routes, leaving
	// the cloud as the only way in.
	LocalUsers *localuser.Service

	// CloudLink reports whether the cloud is currently reachable, so the UI can
	// tell an operator they are on the offline path.
	CloudLink *cloudlink.Status
}

// NewServer wires up all routes and returns a ready-to-start Server.
func NewServer(d Deps) *Server {
	eng, b, st, licState := d.Engine, d.Bus, d.Store, d.License
	instanceID := d.InstanceID

	hub := ws.NewHub(eng, b)
	eng.SetSlotPusher(hub.PushSheetSlots)

	httpClient := &http.Client{Timeout: 30 * time.Second}

	// Two authorities may sign a session for this supervisor: the cloud, and —
	// when local accounts are enabled — the supervisor itself. The issuer claim
	// selects which key verifies a token and which revocation list applies to
	// it, so neither can stand in for the other.
	verifier := auth.NewVerifier(instanceID, d.CloudKey, d.Access)
	if d.LocalUsers != nil {
		a := d.LocalUsers.Authority()
		verifier.RegisterLocal(a.Key, a.Revoked)
	}
	authenticated := verifier.Middleware()

	// Activation wizard state — holds in-memory session token during provisioning.
	provState := license.NewProvisionState(d.ConfigDir, instanceID)

	// Called synchronously inside MakeOTP after license.jwt is saved, so the
	// health endpoint returns "licensed" before the browser fires its refetch.
	onProvisioned := func() {
		result := license.ValidateLicense(d.ConfigDir, d.CloudKey, instanceID)
		licState.Set(result)
		if result.State == license.StateLicensed {
			log.Printf("license activated — integrator: %s", result.Claims.IntegratorID)
		} else {
			log.Printf("license validation failed after OTP: %s", result.Reason)
		}
	}

	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(middleware.RealIP)
	r.Use(corsHeaders)
	r.Use(maxBodySize(1 << 20)) // 1 MiB limit on all request bodies

	// Activation wizard API — outside /api/v1 to match the frontend's /activate/* calls.
	// Closed once the supervisor is licensed; see activate.OnlyWhileUnlicensed.
	r.Group(func(r chi.Router) {
		r.Use(activate.OnlyWhileUnlicensed(licState))

		r.Get("/activate/instance", activate.MakeGetInstance(provState))
		r.Get("/activate/status", activate.MakeGetStatus(provState))
		r.Post("/activate/login", activate.MakeLogin(provState, httpClient))
		r.Post("/activate/otp", activate.MakeOTP(provState, httpClient, onProvisioned, createBreakGlass(d.LocalUsers)))
		if d.LocalUsers != nil {
			r.Post("/activate/local-owner", activate.MakeLocalOwner(provState))
		}
	})

	r.Route("/api/v1", func(r chi.Router) {
		// Public routes — no auth required.
		r.Get("/health", makeHealth(licState, d.CloudLink, d.LocalUsers))
		r.Get("/license", makeLicense(licState))
		r.Post("/auth/login", makeLogin(httpClient, instanceID, d.LocalUsers, d.CloudLink))
		r.Post("/auth/logout", makeLogout())

		// All other routes require a valid session JWT scoped to this instance.
		r.Group(func(r chi.Router) {
			r.Use(authenticated)

			// ---- Read-only: any role, including viewer ----
			r.Group(func(r chi.Router) {
				r.Get("/auth/me", makeMe())

				// Changing your own password is a write, but only to your own
				// credential, so it belongs to every role rather than to the
				// owner-only block below.
				if d.LocalUsers != nil {
					r.Post("/auth/password", makeChangeOwnPassword(d.LocalUsers))
				}

				r.Get("/project", makeGetProject(eng))
				r.Get("/settings/auto-restart", makeGetAutoRestart(st))

				r.Get("/diagnostics/logs", makeGetDiagLogs(d.Diag))
				r.Get("/diagnostics/status", makeGetDiagStatus(d.Diag, st))

				r.Get("/networks", makeListNetworks(eng))
				r.Get("/networks/*", makeGetNetwork(eng))

				// Exact routes before wildcard so chi prefers them
				r.Get("/devices", makeListDevices(eng))
				r.Get("/devices/objects", makeBrowseObjects(eng)) // ?path=/net/dev
				r.Get("/devices/*", makeGetDevice(eng))

				r.Get("/points", makeListPoints(eng))
				r.Get("/points/priority", makeReadPriorityArray(eng)) // ?path=/net/dev/pt
				r.Get("/points/*", makeGetPoint(eng))

				r.Get("/sheets/folders", makeListSheetFolders(st))
				r.Get("/sheets", makeListSheets(eng))
				r.Get("/sheets/{id}", makeGetSheet(eng))

				// History: ?point=/path&start=RFC3339&end=RFC3339&limit=N
				r.Get("/history", makeGetHistory(st))
			})

			// ---- Operate: technician and owner ----
			// Changes live values and sheet logic, but not the station's shape.
			r.Group(func(r chi.Router) {
				r.Use(auth.RequireRole(auth.RoleTechnician))

				r.Post("/points/override", makeOverridePoint(eng))  // ?path=/net/dev/pt body:{value,priority}
				r.Delete("/points/override", makeReleasePoint(eng)) // ?path=/net/dev/pt&priority=N
				r.Post("/points/poll", makeForcePoll(eng))          // ?path=/net/dev/pt — immediate out-of-band read
				r.Put("/points/*", makeWritePoint(eng, st))
				r.Patch("/points/*", makeUpdatePoint(eng, st))

				r.Post("/devices/points", makeAddPoint(eng, st)) // ?path=/net/dev

				r.Post("/sheets/folders", makeAddSheetFolder(st))
				r.Put("/sheets/folders/{id}", makeUpdateSheetFolder(st))
				r.Post("/sheets", makeAddSheet(eng, st))
				r.Put("/sheets/{id}", makeUpdateSheet(eng, st))
				r.Put("/sheets/{id}/folder", makeMoveSheet(eng, st))

				// Broadcasts Who-Is onto the field bus — an active operation.
				// ?network=/net/path (defaults to first bacnet-ip network)
				r.Get("/discover", makeDiscover(eng))
			})

			// ---- Configure: owner only ----
			// Adds, removes, or resets the station's structure.
			r.Group(func(r chi.Router) {
				r.Use(auth.RequireRole(auth.RoleOwner))

				r.Put("/project", makeUpdateProject(eng, st))
				r.Post("/project/reset", makeResetProject(eng, st))
				r.Put("/settings/auto-restart", makeSetAutoRestart(st))

				r.Post("/networks", makeAddNetwork(eng, st, licState))
				r.Put("/networks/*", makeUpdateNetwork(eng, st))
				r.Delete("/networks/*", makeRemoveNetwork(eng, st))

				r.Post("/devices", makeAddDevice(eng, st))
				r.Delete("/devices/*", makeRemoveDevice(eng, st))

				r.Delete("/points/*", makeRemovePoint(eng, st))

				r.Delete("/sheets/folders/{id}", makeDeleteSheetFolder(eng, st))
				r.Delete("/sheets/{id}", makeRemoveSheet(eng, st))

				// Local accounts are administered here rather than in the
				// cloud console, because the whole point of them is to work
				// when the console cannot be reached.
				if d.LocalUsers != nil {
					r.Get("/users", makeListLocalUsers(d.LocalUsers))
					r.Get("/users/events", makeListAuthEvents(d.LocalUsers))
					r.Post("/users", makeCreateLocalUser(d.LocalUsers))
					r.Patch("/users/{id}", makeUpdateLocalUser(d.LocalUsers))
					r.Post("/users/{id}/password", makeResetLocalUserPassword(d.LocalUsers))
					r.Delete("/users/{id}", makeDeleteLocalUser(d.LocalUsers))
				}
			})
		})
	})

	// WebSocket — auth validated via Bearer token in query param (?token=...).
	r.Get("/ws", makeAuthenticatedWS(authenticated, hub.ServeHTTP))

	// SPA fallback — serve the React app for all paths not matched above.
	// Skipped in dev mode (Vite serves the frontend instead).
	if d.SPA != nil {
		r.Get("/*", makeSPAHandler(d.SPA))
	}

	return &Server{
		http: &http.Server{
			Addr:         d.Addr,
			Handler:      r,
			TLSConfig:    d.TLS,
			ReadTimeout:  15 * time.Second,
			WriteTimeout: 15 * time.Second,
			IdleTimeout:  60 * time.Second,
		},
		hub: hub,
	}
}

// createBreakGlass adapts the local account service to the activation wizard's
// hook for writing the break-glass owner. Returns nil when there is no local
// account store, which leaves the wizard step unmounted.
func createBreakGlass(svc *localuser.Service) activate.LocalOwnerCreator {
	if svc == nil {
		return nil
	}
	return func(account localuser.PendingAccount) error {
		_, err := svc.CreatePrepared(account, "activation wizard")
		return err
	}
}

// makeAuthenticatedWS wraps the WebSocket handler with JWT validation.
// The browser passes the token as ?token=<jwt> since WS upgrades can't set
// Authorization headers from JavaScript. This is the only route that accepts a
// token outside the Authorization header.
func makeAuthenticatedWS(mw func(http.Handler) http.Handler, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Promote ?token= to Authorization header so the middleware finds it.
		if tok := r.URL.Query().Get("token"); tok != "" {
			r.Header.Set("Authorization", "Bearer "+tok)
		}
		mw(next).ServeHTTP(w, r)
	}
}

// Start launches the WebSocket hub and begins serving HTTP.
// Returns when the server shuts down (ctx cancelled or fatal error).
func (s *Server) Start(ctx context.Context) error {
	go s.hub.Run(ctx)

	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.http.Shutdown(shutCtx)
	}()

	// Certificate and key are already loaded into TLSConfig, so the paths here
	// are intentionally empty.
	var err error
	if s.http.TLSConfig != nil {
		err = s.http.ListenAndServeTLS("", "")
	} else {
		err = s.http.ListenAndServe()
	}
	if err != http.ErrServerClosed {
		return err
	}
	return nil
}

// corsHeaders adds CORS headers only for origins listed in the ALLOWED_ORIGINS
// environment variable (comma-separated). In production the SPA is served from
// the same origin so no CORS header is needed. For local development set:
//
//	ALLOWED_ORIGINS=http://localhost:5173
func corsHeaders(next http.Handler) http.Handler {
	allowed := make(map[string]bool)
	for _, o := range strings.Split(os.Getenv("ALLOWED_ORIGINS"), ",") {
		o = strings.TrimSpace(o)
		if o != "" {
			allowed[o] = true
		}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && allowed[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, PUT, PATCH, POST, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// maxBodySize returns middleware that limits request body size to limit bytes.
// Returns 413 Request Entity Too Large if the client sends more.
func maxBodySize(limit int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}
			next.ServeHTTP(w, r)
		})
	}
}
