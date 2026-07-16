package api

import (
	"bas-supervisor/internal/api/ws"
	"bas-supervisor/internal/bus"
	"bas-supervisor/internal/diag"
	"bas-supervisor/internal/engine"
	"bas-supervisor/internal/store"
	"context"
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

// NewServer wires up all routes and returns a ready-to-start Server.
func NewServer(eng *engine.Engine, b *bus.Bus, st *store.Store, diagBuf *diag.RingBuffer, addr string) *Server {
	hub := ws.NewHub(eng, b)
	eng.SetSlotPusher(hub.PushSheetSlots)

	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(middleware.RealIP)
	r.Use(corsHeaders)
	r.Use(maxBodySize(1 << 20)) // 1 MiB limit on all request bodies

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/health", makeHealth())
		r.Get("/project", makeGetProject(eng))
		r.Put("/project", makeUpdateProject(eng, st))
		r.Post("/project/reset", makeResetProject(eng, st))
		r.Get("/settings/auto-restart", makeGetAutoRestart(st))
		r.Put("/settings/auto-restart", makeSetAutoRestart(st))

		// Diagnostics / admin
		r.Get("/diagnostics/logs", makeGetDiagLogs(diagBuf))
		r.Get("/diagnostics/status", makeGetDiagStatus(diagBuf))

		// Networks
		r.Get("/networks", makeListNetworks(eng))
		r.Post("/networks", makeAddNetwork(eng, st))
		r.Get("/networks/*", makeGetNetwork(eng))
		r.Put("/networks/*", makeUpdateNetwork(eng, st))
		r.Delete("/networks/*", makeRemoveNetwork(eng, st))

		// Devices — exact routes before wildcard so chi prefers them
		r.Get("/devices", makeListDevices(eng))
		r.Post("/devices", makeAddDevice(eng, st))
		r.Get("/devices/objects", makeBrowseObjects(eng)) // ?path=/net/dev
		r.Post("/devices/points", makeAddPoint(eng, st))  // ?path=/net/dev
		r.Get("/devices/*", makeGetDevice(eng))
		r.Delete("/devices/*", makeRemoveDevice(eng, st))

		// Points — exact routes before wildcard
		r.Get("/points", makeListPoints(eng))
		r.Get("/points/priority", makeReadPriorityArray(eng)) // ?path=/net/dev/pt
		r.Post("/points/override", makeOverridePoint(eng))    // ?path=/net/dev/pt body:{value,priority}
		r.Delete("/points/override", makeReleasePoint(eng))   // ?path=/net/dev/pt&priority=N
		r.Post("/points/poll", makeForcePoll(eng))            // ?path=/net/dev/pt — immediate out-of-band read
		r.Get("/points/*", makeGetPoint(eng))
		r.Put("/points/*", makeWritePoint(eng, st))
		r.Patch("/points/*", makeUpdatePoint(eng, st))
		r.Delete("/points/*", makeRemovePoint(eng, st))

		// Sheets — exact routes before wildcard/param routes so chi prefers them
		r.Get("/sheets/folders", makeListSheetFolders(st))
		r.Post("/sheets/folders", makeAddSheetFolder(st))
		r.Put("/sheets/folders/{id}", makeUpdateSheetFolder(st))
		r.Delete("/sheets/folders/{id}", makeDeleteSheetFolder(eng, st))
		r.Get("/sheets", makeListSheets(eng))
		r.Post("/sheets", makeAddSheet(eng, st))
		r.Get("/sheets/{id}", makeGetSheet(eng))
		r.Put("/sheets/{id}", makeUpdateSheet(eng, st))
		r.Put("/sheets/{id}/folder", makeMoveSheet(eng, st))
		r.Delete("/sheets/{id}", makeRemoveSheet(eng, st))

		// Discovery: ?network=/net/path (defaults to first bacnet-ip network)
		r.Get("/discover", makeDiscover(eng))

		// History: ?point=/path&start=RFC3339&end=RFC3339&limit=N
		r.Get("/history", makeGetHistory(st))
	})

	r.Get("/ws", hub.ServeHTTP)

	return &Server{
		http: &http.Server{
			Addr:         addr,
			Handler:      r,
			ReadTimeout:  15 * time.Second,
			WriteTimeout: 15 * time.Second,
			IdleTimeout:  60 * time.Second,
		},
		hub: hub,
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

	if err := s.http.ListenAndServe(); err != http.ErrServerClosed {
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
