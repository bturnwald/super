package activate

import (
	"bas-supervisor/internal/license"
	"context"
	"crypto/tls"
	"io/fs"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// Server is the minimal HTTP server that runs during provisioning mode only.
// It serves the activation wizard UI and proxy endpoints to the cloud API.
type Server struct {
	httpSrv *http.Server
}

// NewServer builds the activate router and returns a ready-to-start Server.
// spaFS is the embedded web/dist filesystem served at / for the React SPA.
// tlsCfg enables HTTPS when non-nil — this server carries the integrator's
// cloud password on its way to /activate/login, so plaintext is only for dev.
func NewServer(addr string, state *license.ProvisionState, spaFS fs.FS, tlsCfg *tls.Config) *Server {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)

	client := &http.Client{Timeout: 30 * time.Second}

	// Health — provisioning mode indicator for the React SPA.
	r.Get("/api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok","mode":"provisioning"}`))
	})

	// Activation API endpoints.
	r.Get("/activate/instance", MakeGetInstance(state))
	r.Get("/activate/status", MakeGetStatus(state))
	r.Post("/activate/login", MakeLogin(state, client))
	// nil creator: this standalone server has no local account store, so the
	// wizard's break-glass step is not offered here.
	r.Post("/activate/otp", MakeOTP(state, client, nil, nil))

	// SPA fallback — serve index.html for all unmatched paths.
	r.Get("/*", makeSPAHandler(spaFS))

	return &Server{
		httpSrv: &http.Server{
			Addr:         addr,
			Handler:      r,
			TLSConfig:    tlsCfg,
			ReadTimeout:  15 * time.Second,
			WriteTimeout: 15 * time.Second,
			IdleTimeout:  60 * time.Second,
		},
	}
}

// Start begins serving. Blocks until ctx is cancelled or the server errors.
func (s *Server) Start(ctx context.Context) error {
	errCh := make(chan error, 1)
	go func() {
		// Certificate and key live in TLSConfig, so the paths are empty here.
		if s.httpSrv.TLSConfig != nil {
			errCh <- s.httpSrv.ListenAndServeTLS("", "")
			return
		}
		errCh <- s.httpSrv.ListenAndServe()
	}()
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		return s.httpSrv.Shutdown(context.Background())
	}
}
