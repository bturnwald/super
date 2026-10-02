package api

import (
	"bas-supervisor/internal/api/auth"
	"bas-supervisor/internal/cloudlink"
	"bas-supervisor/internal/dataflow"
	"bas-supervisor/internal/diag"
	"bas-supervisor/internal/engine"
	"bas-supervisor/internal/license"
	"bas-supervisor/internal/localuser"
	"bas-supervisor/internal/model"
	"bas-supervisor/internal/safeguard"
	"bas-supervisor/internal/store"
	"bas-supervisor/internal/sysrestart"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

// netPrefix is the fixed path prefix for all network paths.
const netPrefix = "/net"

// ---- JSON helpers ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// pathParam reconstructs the full slash-prefixed path from a chi wildcard.
func pathParam(r *http.Request) string {
	return "/" + chi.URLParam(r, "*")
}

// ---- Response types ----

type networkResponse struct {
	ID          string         `json:"id"`
	Path        string         `json:"path"`
	Name        string         `json:"name"`
	Desc        string         `json:"desc,omitempty"`
	Protocol    string         `json:"protocol"`
	Props       map[string]any `json:"props,omitempty"`
	DeviceCount int            `json:"device_count"`
}

type deviceResponse struct {
	ID          string          `json:"id"`
	Path        string          `json:"path"`
	Name        string          `json:"name"`
	Desc        string          `json:"desc,omitempty"`
	NetworkPath string          `json:"network_path"`
	Host        string          `json:"host,omitempty"` // convenience, extracted from Props
	Props       map[string]any  `json:"props,omitempty"`
	PointCount  int             `json:"point_count"`
	Points      []pointResponse `json:"points,omitempty"`
}

type pointResponse struct {
	ID         string         `json:"id"`
	Path       string         `json:"path"`
	Name       string         `json:"name"`
	Desc       string         `json:"desc,omitempty"`
	DevicePath string         `json:"device_path"`
	ValueType  string         `json:"value_type"`
	Direction  string         `json:"direction"`
	Units      string         `json:"units,omitempty"`
	ScanRateMs int64          `json:"scan_rate_ms"`
	Props      map[string]any `json:"props,omitempty"`
	Enabled    bool           `json:"enabled"`
	Value      any            `json:"value"`
	Status     uint8          `json:"status"`
	Detail     string         `json:"detail,omitempty"`
	Timestamp  time.Time      `json:"timestamp"`
}

type projectResponse struct {
	Name         string `json:"name"`
	NetworkCount int    `json:"network_count"`
	DeviceCount  int    `json:"device_count"`
	PointCount   int    `json:"point_count"`
}

// ---- Health ----

type healthResponse struct {
	Status string `json:"status"`
	Mode   string `json:"mode"`
	// Version of the running binary, injected at build time. Reported here so
	// the local UI and a tester's bug report name the same build the cloud
	// console sees on the heartbeat.
	Version string `json:"version"`
	// Cloud lets the UI tell an operator they are on the degraded offline path
	// rather than leaving them to discover it when a cloud sign-in fails.
	Cloud cloudlink.Snapshot `json:"cloud"`
	// LocalLogin reports whether this supervisor can authenticate anyone
	// without the cloud. False means a WAN outage locks everybody out, which
	// the login page says out loud.
	LocalLogin bool `json:"local_login_available"`
}

func makeHealth(licState *license.LiveState, link *cloudlink.Status, svc *localuser.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mode := "licensed"
		if !licState.Licensed() {
			mode = "provisioning"
		}

		// Deliberately a bare yes/no, never the roster: /health is unauthenticated.
		localLogin := false
		if svc != nil {
			if users, err := svc.List(); err == nil {
				for _, u := range users {
					if !u.Disabled && (u.BreakGlass || svc.PolicyEnabled()) {
						localLogin = true
						break
					}
				}
			}
		}

		writeJSON(w, http.StatusOK, healthResponse{
			Status:     "ok",
			Mode:       mode,
			Version:    license.PlatformVersion(),
			Cloud:      link.Get(),
			LocalLogin: localLogin,
		})
	}
}

type licenseResponse struct {
	Licensed     bool   `json:"licensed"`
	InstanceID   string `json:"instance_id,omitempty"`
	IntegratorID string `json:"integrator_id,omitempty"`
	Reason       string `json:"reason,omitempty"`
}

func makeLicense(licState *license.LiveState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		result := licState.Get()
		if result.State == license.StateLicensed && result.Claims != nil {
			writeJSON(w, http.StatusOK, licenseResponse{
				Licensed:     true,
				InstanceID:   result.Claims.InstanceID,
				IntegratorID: result.Claims.IntegratorID,
			})
			return
		}
		writeJSON(w, http.StatusOK, licenseResponse{
			Licensed: false,
			Reason:   result.Reason,
		})
	}
}

// makeSPAHandler serves the React SPA from spaFS, falling back to index.html
// for paths not found in the filesystem (React Router support).
func makeSPAHandler(spaFS fs.FS) http.HandlerFunc {
	fileServer := http.FileServer(http.FS(spaFS))
	return func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		if _, err := spaFS.Open(path); err != nil {
			// File not found — let React Router handle it.
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/"
			fileServer.ServeHTTP(w, r2)
			return
		}
		fileServer.ServeHTTP(w, r)
	}
}

// ---- Project ----

func makeGetProject(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, buildProjectResponse(eng))
	}
}

func makeUpdateProject(eng *engine.Engine, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if body.Name == "" {
			writeError(w, http.StatusBadRequest, "name is required")
			return
		}
		eng.SetProjectName(body.Name)
		if st != nil {
			_ = st.SetMeta("project_name", body.Name)
		}
		writeJSON(w, http.StatusOK, buildProjectResponse(eng))
	}
}

func makeResetProject(eng *engine.Engine, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := eng.ProjectName()
		eng.Reset(name)
		if st != nil {
			_ = st.ClearAll()
			_ = st.ClearHistory()
		}
		writeJSON(w, http.StatusOK, buildProjectResponse(eng))
	}
}

// ---- Settings ----

type autoRestartResponse struct {
	Enabled bool `json:"enabled"`
}

func makeGetAutoRestart(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, autoRestartResponse{Enabled: sysrestart.Enabled(st)})
	}
}

// makeSetAutoRestart persists the toggle and applies it to the OS service
// recovery config immediately (best-effort — it's reconciled again on every
// supervisor startup, so a failure here, e.g. running interactively during
// development, isn't fatal to the request).
func makeSetAutoRestart(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if err := sysrestart.SetEnabled(st, body.Enabled); err != nil {
			writeError(w, http.StatusInternalServerError, "save setting: "+err.Error())
			return
		}
		if err := sysrestart.SetRecoveryEnabled(sysrestart.ServiceName, body.Enabled); err != nil {
			log.Printf("sysrestart: %v", err)
		}
		writeJSON(w, http.StatusOK, autoRestartResponse{Enabled: body.Enabled})
	}
}

// ---- Diagnostics ----

const defaultDiagLogLimit = 500

func makeGetDiagLogs(diagBuf *diag.RingBuffer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit := defaultDiagLogLimit
		if v := r.URL.Query().Get("limit"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				limit = n
			}
		}
		writeJSON(w, http.StatusOK, diagBuf.Snapshot(limit))
	}
}

type diagStatusResponse struct {
	UptimeSeconds   float64   `json:"uptime_seconds"`
	StartTime       time.Time `json:"start_time"`
	RecoveredPanics int64     `json:"recovered_panics"`
	Goroutines      int       `json:"goroutines"`
	Version         string    `json:"version"`
	SchemaVersion   int       `json:"schema_version"`
}

func makeGetDiagStatus(diagBuf *diag.RingBuffer, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := diagBuf.StartTime()
		writeJSON(w, http.StatusOK, diagStatusResponse{
			UptimeSeconds:   time.Since(start).Seconds(),
			StartTime:       start,
			RecoveredPanics: safeguard.RecoveredCount(),
			Goroutines:      runtime.NumGoroutine(),
			Version:         license.PlatformVersion(),
			SchemaVersion:   st.SchemaVersion(),
		})
	}
}

func buildProjectResponse(eng *engine.Engine) projectResponse {
	reg := eng.Registry()
	var networkCount, deviceCount, pointCount int
	for _, n := range reg.AllNetworks() {
		if engine.IsInternalPath(n.Path) {
			continue
		}
		networkCount++
	}
	for _, dev := range reg.AllDevices() {
		if engine.IsInternalPath(dev.Path) {
			continue
		}
		deviceCount++
		pointCount += reg.PointCount(dev.Path)
	}
	return projectResponse{
		Name:         eng.ProjectName(),
		NetworkCount: networkCount,
		DeviceCount:  deviceCount,
		PointCount:   pointCount,
	}
}

// ---- Network handlers ----

func makeListNetworks(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		networks := eng.Registry().AllNetworks()
		resp := make([]networkResponse, 0, len(networks))
		for _, n := range networks {
			if engine.IsInternalPath(n.Path) {
				continue
			}
			resp = append(resp, toNetworkResponse(n, eng.Registry()))
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func makeGetNetwork(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := pathParam(r)
		n, ok := eng.Registry().Network(path)
		if !ok || engine.IsInternalPath(path) {
			writeError(w, http.StatusNotFound, "network not found: "+path)
			return
		}
		writeJSON(w, http.StatusOK, toNetworkResponse(n, eng.Registry()))
	}
}

func makeAddNetwork(eng *engine.Engine, st *store.Store, licState *license.LiveState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !licState.Licensed() {
			writeError(w, http.StatusForbidden, "runtime is not activated — enter an OTP code in Settings")
			return
		}
		var body struct {
			Name     string         `json:"name"`
			Desc     string         `json:"desc"`
			Protocol string         `json:"protocol"`
			Props    map[string]any `json:"props"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if body.Protocol == "" {
			writeError(w, http.StatusBadRequest, "protocol is required")
			return
		}
		id := model.NewID()
		n := &model.Network{
			Node:     model.Node{ID: id, Path: netPrefix + "/" + id, Name: body.Name, Desc: body.Desc, Props: body.Props},
			Protocol: body.Protocol,
		}
		if n.Props == nil {
			n.Props = make(map[string]any)
		}
		if err := eng.AddNetwork(n); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if st != nil {
			if err := st.SaveNetwork(n); err != nil {
				log.Printf("store: SaveNetwork %q: %v", n.Path, err)
				writeError(w, http.StatusInternalServerError, "network created but failed to persist: "+err.Error())
				return
			}
		}
		writeJSON(w, http.StatusCreated, toNetworkResponse(n, eng.Registry()))
	}
}

func makeUpdateNetwork(eng *engine.Engine, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := pathParam(r)
		n, ok := eng.Registry().Network(path)
		if !ok {
			writeError(w, http.StatusNotFound, "network not found: "+path)
			return
		}
		var body struct {
			Name  string         `json:"name"`
			Desc  string         `json:"desc"`
			Props map[string]any `json:"props"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		updated := &model.Network{
			Node:     model.Node{Path: n.Path, Name: body.Name, Desc: body.Desc, Props: body.Props},
			Protocol: n.Protocol,
		}
		if updated.Props == nil {
			updated.Props = make(map[string]any)
		}
		if err := eng.UpdateNetwork(updated); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if st != nil {
			if err := st.SaveNetwork(updated); err != nil {
				log.Printf("store: SaveNetwork %q: %v", updated.Path, err)
				writeError(w, http.StatusInternalServerError, "network updated but failed to persist: "+err.Error())
				return
			}
		}
		writeJSON(w, http.StatusOK, toNetworkResponse(updated, eng.Registry()))
	}
}

func makeRemoveNetwork(eng *engine.Engine, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := pathParam(r)
		if err := eng.RemoveNetwork(path); err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		if st != nil {
			if err := st.DeleteNetwork(path); err != nil {
				log.Printf("store: DeleteNetwork %q: %v", path, err)
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// ---- Device handlers ----

func makeListDevices(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		devices := eng.Registry().AllDevices()
		resp := make([]deviceResponse, 0, len(devices))
		for _, d := range devices {
			if engine.IsInternalPath(d.Path) {
				continue
			}
			resp = append(resp, toDeviceResponse(d, eng.Registry(), false))
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func makeGetDevice(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := pathParam(r)
		dev, ok := eng.Registry().Device(path)
		if !ok || engine.IsInternalPath(path) {
			writeError(w, http.StatusNotFound, "device not found: "+path)
			return
		}
		writeJSON(w, http.StatusOK, toDeviceResponse(dev, eng.Registry(), true))
	}
}

func makeAddDevice(eng *engine.Engine, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name        string         `json:"name"`
			Desc        string         `json:"desc"`
			NetworkPath string         `json:"network_path"`
			Props       map[string]any `json:"props"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if body.NetworkPath == "" {
			writeError(w, http.StatusBadRequest, "network_path is required")
			return
		}
		id := model.NewID()
		dev := &model.Device{
			Node:        model.Node{ID: id, Path: body.NetworkPath + "/" + id, Name: body.Name, Desc: body.Desc, Props: body.Props},
			NetworkPath: body.NetworkPath,
		}
		if dev.Props == nil {
			dev.Props = make(map[string]any)
		}
		if err := eng.AddDevice(dev); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if st != nil {
			if err := st.SaveDevice(dev); err != nil {
				log.Printf("store: SaveDevice %q: %v", dev.Path, err)
				writeError(w, http.StatusInternalServerError, "device created but failed to persist: "+err.Error())
				return
			}
		}
		writeJSON(w, http.StatusCreated, toDeviceResponse(dev, eng.Registry(), false))
	}
}

func makeRemoveDevice(eng *engine.Engine, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := pathParam(r)
		if err := eng.RemoveDevice(path); err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		if st != nil {
			if err := st.DeleteDevice(path); err != nil {
				log.Printf("store: DeleteDevice %q: %v", path, err)
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// ---- Point handlers ----

func makeListPoints(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		points := eng.Registry().AllPoints()
		resp := make([]pointResponse, 0, len(points))
		for _, p := range points {
			if engine.IsInternalPath(p.DevicePath) {
				continue
			}
			resp = append(resp, toPointResponse(p))
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func makeGetPoint(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := pathParam(r)
		pt, ok := eng.Registry().Point(path)
		if !ok {
			writeError(w, http.StatusNotFound, "point not found: "+path)
			return
		}
		writeJSON(w, http.StatusOK, toPointResponse(pt))
	}
}

func makeReadPriorityArray(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pointPath := r.URL.Query().Get("path")
		if pointPath == "" {
			writeError(w, http.StatusBadRequest, "path query param required")
			return
		}
		result, err := eng.ReadPriorityArray(r.Context(), pointPath)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func makeOverridePoint(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pointPath := r.URL.Query().Get("path")
		if pointPath == "" {
			writeError(w, http.StatusBadRequest, "path query param required")
			return
		}
		var body struct {
			Value    any   `json:"value"`
			Priority uint8 `json:"priority"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if body.Value == nil {
			writeError(w, http.StatusBadRequest, "value is required")
			return
		}
		if body.Priority < 1 || body.Priority > 16 {
			writeError(w, http.StatusBadRequest, "priority must be 1–16")
			return
		}
		if err := eng.WritePointAtPriority(r.Context(), pointPath, model.NewValue(body.Value), body.Priority); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func makeReleasePoint(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pointPath := r.URL.Query().Get("path")
		if pointPath == "" {
			writeError(w, http.StatusBadRequest, "path query param required")
			return
		}
		p, err := strconv.Atoi(r.URL.Query().Get("priority"))
		if err != nil || p < 1 || p > 16 {
			writeError(w, http.StatusBadRequest, "priority must be 1–16")
			return
		}
		if err := eng.ReleasePoint(r.Context(), pointPath, uint8(p)); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// makeForcePoll triggers one immediate, out-of-band read of a single point,
// independent of its scan-rate schedule and Enabled state.
func makeForcePoll(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pointPath := r.URL.Query().Get("path")
		if pointPath == "" {
			writeError(w, http.StatusBadRequest, "path query param required")
			return
		}
		if _, err := eng.PollPointNow(r.Context(), pointPath); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		pt, ok := eng.Registry().Point(pointPath)
		if !ok {
			writeError(w, http.StatusNotFound, "point not found: "+pointPath)
			return
		}
		writeJSON(w, http.StatusOK, toPointResponse(pt))
	}
}

func makeWritePoint(eng *engine.Engine, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := pathParam(r)
		var body struct {
			Value any `json:"value"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if body.Value == nil {
			writeError(w, http.StatusBadRequest, "value is required")
			return
		}
		if err := eng.WritePoint(r.Context(), path, model.NewValue(body.Value)); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if st != nil {
			_ = st.SavePointValue(path, body.Value)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func makeBrowseObjects(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		devicePath := r.URL.Query().Get("path")
		if devicePath == "" {
			writeError(w, http.StatusBadRequest, "path query param required")
			return
		}
		objects, err := eng.BrowseObjects(r.Context(), devicePath)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, objects)
	}
}

func makeAddPoint(eng *engine.Engine, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		devicePath := r.URL.Query().Get("path")
		if devicePath == "" {
			writeError(w, http.StatusBadRequest, "path query param required")
			return
		}
		var body struct {
			Name       string         `json:"name"`
			Desc       string         `json:"desc"`
			ValueType  string         `json:"value_type"`
			Direction  string         `json:"direction"`
			Units      string         `json:"units"`
			EnumSet    []string       `json:"enum_set"`
			ScanRateMs int64          `json:"scan_rate_ms"`
			Props      map[string]any `json:"props"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		id := model.NewID()
		pt := &model.Point{
			Node:       model.Node{ID: id, Path: devicePath + "/" + id, Name: body.Name, Desc: body.Desc, Props: body.Props},
			DevicePath: devicePath,
			ValueType:  model.ValueType(body.ValueType),
			Direction:  model.Direction(body.Direction),
			Units:      body.Units,
			EnumSet:    body.EnumSet,
			ScanRate:   time.Duration(body.ScanRateMs) * time.Millisecond,
			// New points always start enabled — "enabled" is intentionally
			// not part of the create payload at all (see makeUpdatePoint),
			// avoiding the Go zero-value trap where an omitted JSON bool
			// would otherwise silently create a disabled point.
			Enabled: true,
		}
		if pt.Props == nil {
			pt.Props = make(map[string]any)
		}
		if err := eng.AddPoint(pt); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		// If no name was supplied, try to read ObjectName from the device so
		// operators don't have to name every point manually. Non-fatal: if the
		// device is offline or doesn't support it, the point keeps the empty name.
		if pt.Name == "" {
			nameCtx, nameCancel := context.WithTimeout(r.Context(), 5*time.Second)
			if name, err := eng.FetchObjectName(nameCtx, pt); err == nil && name != "" {
				pt.Name = name
			}
			nameCancel()
		}
		if st != nil {
			if err := st.SavePoint(pt); err != nil {
				log.Printf("store: SavePoint %q: %v", pt.Path, err)
				writeError(w, http.StatusInternalServerError, "point created but failed to persist: "+err.Error())
				return
			}
		}
		writeJSON(w, http.StatusCreated, toPointResponse(pt))
	}
}

// makeUpdatePoint edits an existing point's definition (name/desc/units/
// value_type/direction/props/scan_rate — everything except its live value,
// which PUT /points/* handles). Protocol-agnostic: any driver's points can
// use this, though today only the HTTP network's edit-point UI calls it.
func makeUpdatePoint(eng *engine.Engine, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := pathParam(r)
		pt, ok := eng.Registry().Point(path)
		if !ok {
			writeError(w, http.StatusNotFound, "point not found: "+path)
			return
		}
		var body struct {
			Name       string         `json:"name"`
			Desc       string         `json:"desc"`
			ValueType  string         `json:"value_type"`
			Direction  string         `json:"direction"`
			Units      string         `json:"units"`
			EnumSet    []string       `json:"enum_set"`
			ScanRateMs int64          `json:"scan_rate_ms"`
			Props      map[string]any `json:"props"`
			Enabled    bool           `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		newScanRate := time.Duration(body.ScanRateMs) * time.Millisecond
		scanRateChanged := newScanRate != pt.ScanRate

		pt.Name = body.Name
		pt.Desc = body.Desc
		pt.ValueType = model.ValueType(body.ValueType)
		pt.Direction = model.Direction(body.Direction)
		pt.Units = body.Units
		pt.EnumSet = body.EnumSet
		pt.ScanRate = newScanRate
		pt.Props = body.Props
		pt.Enabled = body.Enabled
		if pt.Props == nil {
			pt.Props = make(map[string]any)
		}

		if scanRateChanged {
			if err := eng.RestartDevicePoller(pt.DevicePath); err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
		if st != nil {
			if err := st.SavePoint(pt); err != nil {
				log.Printf("store: SavePoint %q: %v", pt.Path, err)
				writeError(w, http.StatusInternalServerError, "point updated but failed to persist: "+err.Error())
				return
			}
		}
		writeJSON(w, http.StatusOK, toPointResponse(pt))
	}
}

func makeRemovePoint(eng *engine.Engine, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pointPath := pathParam(r)
		if err := eng.RemovePoint(pointPath); err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		if st != nil {
			if err := st.DeletePoint(pointPath); err != nil {
				log.Printf("store: DeletePoint %q: %v", pointPath, err)
			}
			_ = st.DeletePointValue(pointPath) // fire-and-forget; async flush
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// ---- Discover ----

func makeDiscover(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		networkPath := r.URL.Query().Get("network")
		if networkPath == "" {
			// Default to first BACnet-IP network if none specified.
			for _, n := range eng.Registry().AllNetworks() {
				if n.Protocol == "bacnet-ip" {
					networkPath = n.Path
					break
				}
			}
		}
		if networkPath == "" {
			writeError(w, http.StatusBadRequest, "network query param required")
			return
		}
		devices, err := eng.Discover(r.Context(), networkPath)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		// Return discovery results in a frontend-friendly shape.
		type discoveredResp struct {
			DeviceInstance any    `json:"device_instance"`
			VendorID       any    `json:"vendor_id"`
			MaxAPDU        any    `json:"max_apdu"`
			Host           string `json:"host"`
			Port           int    `json:"port"`
		}
		resp := make([]discoveredResp, 0, len(devices))
		for _, d := range devices {
			host, _ := d.Props["host"].(string)
			port, _ := d.Props["port"].(int)
			resp = append(resp, discoveredResp{
				DeviceInstance: d.Props["device_instance"],
				VendorID:       d.Props["vendor_id"],
				MaxAPDU:        d.Props["max_apdu"],
				Host:           host,
				Port:           port,
			})
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// ---- Sheet handlers ----

type sheetSummaryResponse struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	FolderID string `json:"folder_id,omitempty"`
}

type sheetDetailResponse struct {
	ID         string                    `json:"id"`
	Name       string                    `json:"name"`
	FolderID   string                    `json:"folder_id,omitempty"`
	Nodes      []sheetNodeResponse       `json:"nodes"`
	Links      []sheetLinkResponse       `json:"links"`
	SlotValues map[string]map[string]any `json:"slot_values,omitempty"`
}

type sheetNodeResponse struct {
	ID     string         `json:"id"`
	Type   string         `json:"type"`
	Config map[string]any `json:"config,omitempty"`
	X      float64        `json:"x,omitempty"`
	Y      float64        `json:"y,omitempty"`
}

type sheetLinkResponse struct {
	FromNode string `json:"from_node"`
	FromSlot string `json:"from_slot"`
	ToNode   string `json:"to_node"`
	ToSlot   string `json:"to_slot"`
}

func makeListSheets(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sheets := eng.AllSheets()
		resp := make([]sheetSummaryResponse, 0, len(sheets))
		for _, s := range sheets {
			resp = append(resp, sheetSummaryResponse{ID: s.ID, Name: s.Name, FolderID: s.FolderID})
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func makeGetSheet(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		s, exec, ok := eng.Sheet(id)
		if !ok {
			writeError(w, http.StatusNotFound, "sheet not found: "+id)
			return
		}
		resp := sheetDetailResponse{ID: s.ID, Name: s.Name, FolderID: s.FolderID}
		for _, n := range s.Graph.Nodes() {
			nr := sheetNodeResponse{ID: n.ID(), Type: n.Type(), Config: n.Config()}
			if s.NodePositions != nil {
				if pos, ok := s.NodePositions[n.ID()]; ok {
					nr.X = pos[0]
					nr.Y = pos[1]
				}
			}
			resp.Nodes = append(resp.Nodes, nr)
		}
		for _, l := range s.Graph.Links() {
			resp.Links = append(resp.Links, sheetLinkResponse{
				FromNode: l.FromNode, FromSlot: l.FromSlot,
				ToNode: l.ToNode, ToSlot: l.ToSlot,
			})
		}
		if exec != nil {
			resp.SlotValues = exec.AllSlotValues()
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func makeAddSheet(eng *engine.Engine, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var s dataflow.Sheet
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			writeError(w, http.StatusBadRequest, "invalid sheet JSON: "+err.Error())
			return
		}
		if s.ID == "" {
			writeError(w, http.StatusBadRequest, "sheet id is required")
			return
		}
		if err := eng.AddSheet(&s); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if st != nil {
			payload, err := json.Marshal(&s)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "marshal sheet: "+err.Error())
				return
			}
			if err := st.SaveSheet(s.ID, s.Name, s.FolderID, string(payload)); err != nil {
				log.Printf("store: SaveSheet %q: %v", s.ID, err)
				writeError(w, http.StatusInternalServerError, "sheet created but failed to persist: "+err.Error())
				return
			}
		}
		writeJSON(w, http.StatusCreated, sheetSummaryResponse{ID: s.ID, Name: s.Name, FolderID: s.FolderID})
	}
}

func makeRemoveSheet(eng *engine.Engine, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		eng.RemoveSheet(id)
		if st != nil {
			if err := st.DeleteSheet(id); err != nil {
				log.Printf("store: DeleteSheet %q: %v", id, err)
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// makeUpdateSheet handles a full graph save from the wire sheet editor. The
// editor's save payload never includes folder_id — folder placement is
// exclusively changed via makeMoveSheet — so the sheet's current FolderID is
// carried forward here rather than being reset to "" by a normal graph edit.
func makeUpdateSheet(eng *engine.Engine, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		var s dataflow.Sheet
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			writeError(w, http.StatusBadRequest, "invalid sheet JSON: "+err.Error())
			return
		}
		s.ID = id
		if existing, _, ok := eng.Sheet(id); ok {
			s.FolderID = existing.FolderID
		}
		eng.RemoveSheet(id)
		if err := eng.AddSheet(&s); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if st != nil {
			payload, err := json.Marshal(&s)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "marshal sheet: "+err.Error())
				return
			}
			if err := st.SaveSheet(s.ID, s.Name, s.FolderID, string(payload)); err != nil {
				log.Printf("store: SaveSheet %q: %v", s.ID, err)
				writeError(w, http.StatusInternalServerError, "sheet updated but failed to persist: "+err.Error())
				return
			}
		}
		writeJSON(w, http.StatusOK, sheetSummaryResponse{ID: s.ID, Name: s.Name, FolderID: s.FolderID})
	}
}

// makeMoveSheet changes a sheet's folder placement only. Unlike
// makeUpdateSheet, this never touches the live graph/executor — it mutates
// the engine's in-memory Sheet.FolderID directly (eng.Sheet returns a
// pointer into the engine's own map) and persists the change.
func makeMoveSheet(eng *engine.Engine, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		var body struct {
			FolderID string `json:"folder_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		s, _, ok := eng.Sheet(id)
		if !ok {
			writeError(w, http.StatusNotFound, "sheet not found: "+id)
			return
		}
		s.FolderID = body.FolderID
		if st != nil {
			payload, err := json.Marshal(s)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "marshal sheet: "+err.Error())
				return
			}
			if err := st.SaveSheet(s.ID, s.Name, s.FolderID, string(payload)); err != nil {
				log.Printf("store: SaveSheet %q (move): %v", s.ID, err)
				writeError(w, http.StatusInternalServerError, "sheet moved but failed to persist: "+err.Error())
				return
			}
		}
		writeJSON(w, http.StatusOK, sheetSummaryResponse{ID: s.ID, Name: s.Name, FolderID: s.FolderID})
	}
}

// ---- Sheet folder handlers ----
//
// Folders are pure organizational metadata with no runtime/execution
// behavior — these handlers talk to the store directly and never involve
// the engine, except makeDeleteSheetFolder which must also stop/remove any
// sheets cascaded into the deletion.

type sheetFolderResponse struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ParentID string `json:"parent_id,omitempty"`
}

// sheetFolderDescendants returns the set of folder IDs reachable from
// rootID (including rootID itself) by walking parent_id edges in folders.
// Used both to cascade-delete a folder's contents and to reject a
// rename/move that would create a cycle in the tree.
func sheetFolderDescendants(folders []store.SheetFolderRow, rootID string) map[string]bool {
	children := make(map[string][]string, len(folders))
	for _, f := range folders {
		children[f.ParentID] = append(children[f.ParentID], f.ID)
	}
	set := map[string]bool{rootID: true}
	queue := []string{rootID}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, childID := range children[id] {
			if !set[childID] {
				set[childID] = true
				queue = append(queue, childID)
			}
		}
	}
	return set
}

func makeListSheetFolders(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if st == nil {
			writeJSON(w, http.StatusOK, []sheetFolderResponse{})
			return
		}
		folders, err := st.LoadSheetFolders()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		resp := make([]sheetFolderResponse, len(folders))
		for i, f := range folders {
			resp[i] = sheetFolderResponse{ID: f.ID, Name: f.Name, ParentID: f.ParentID}
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func makeAddSheetFolder(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name     string `json:"name"`
			ParentID string `json:"parent_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if body.Name == "" {
			writeError(w, http.StatusBadRequest, "name is required")
			return
		}
		id := model.NewID()
		if st != nil {
			if err := st.SaveSheetFolder(id, body.Name, body.ParentID); err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
		writeJSON(w, http.StatusCreated, sheetFolderResponse{ID: id, Name: body.Name, ParentID: body.ParentID})
	}
}

// makeUpdateSheetFolder handles both rename and move (reparent) — both are
// just "update these two fields" against the same row.
func makeUpdateSheetFolder(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		var body struct {
			Name     string `json:"name"`
			ParentID string `json:"parent_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if body.Name == "" {
			writeError(w, http.StatusBadRequest, "name is required")
			return
		}
		if st == nil {
			writeError(w, http.StatusServiceUnavailable, "store not available")
			return
		}
		if body.ParentID != "" {
			folders, err := st.LoadSheetFolders()
			if err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			if sheetFolderDescendants(folders, id)[body.ParentID] {
				writeError(w, http.StatusBadRequest, "cannot move a folder into itself or one of its own subfolders")
				return
			}
		}
		if err := st.SaveSheetFolder(id, body.Name, body.ParentID); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, sheetFolderResponse{ID: id, Name: body.Name, ParentID: body.ParentID})
	}
}

func makeDeleteSheetFolder(eng *engine.Engine, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if st == nil {
			writeError(w, http.StatusServiceUnavailable, "store not available")
			return
		}
		folders, err := st.LoadSheetFolders()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		doomed := sheetFolderDescendants(folders, id)

		for _, s := range eng.AllSheets() {
			if !doomed[s.FolderID] {
				continue
			}
			eng.RemoveSheet(s.ID)
			_ = st.DeleteSheet(s.ID)
		}
		for folderID := range doomed {
			_ = st.DeleteSheetFolder(folderID)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// ---- History ----

func makeGetHistory(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if st == nil {
			writeError(w, http.StatusServiceUnavailable, "history store not available")
			return
		}
		pointPath := r.URL.Query().Get("point")
		if pointPath == "" {
			writeError(w, http.StatusBadRequest, "point query param required")
			return
		}
		var start, end time.Time
		if s := r.URL.Query().Get("start"); s != "" {
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				start = t
			}
		}
		if e := r.URL.Query().Get("end"); e != "" {
			if t, err := time.Parse(time.RFC3339, e); err == nil {
				end = t
			}
		}
		limit := 1000
		if l := r.URL.Query().Get("limit"); l != "" {
			if n, err := strconv.Atoi(l); err == nil && n > 0 {
				limit = n
			}
		}
		pts, err := st.QueryHistory(pointPath, start, end, limit)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		type row struct {
			Timestamp time.Time `json:"ts"`
			Value     any       `json:"value"`
			Status    uint8     `json:"status"`
		}
		resp := make([]row, len(pts))
		for i, p := range pts {
			resp[i] = row{Timestamp: p.Timestamp, Value: p.Value, Status: uint8(p.Status)}
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// ---- Converters ----

func toNetworkResponse(n *model.Network, reg *engine.Registry) networkResponse {
	return networkResponse{
		ID:          n.ID,
		Path:        n.Path,
		Name:        n.Name,
		Desc:        n.Desc,
		Protocol:    n.Protocol,
		Props:       n.Props,
		DeviceCount: len(reg.DevicesForNetwork(n.Path)),
	}
}

func toDeviceResponse(d *model.Device, reg *engine.Registry, includePoints bool) deviceResponse {
	host, _ := d.Props["host"].(string)
	resp := deviceResponse{
		ID:          d.ID,
		Path:        d.Path,
		Name:        d.Name,
		Desc:        d.Desc,
		NetworkPath: d.NetworkPath,
		Host:        host,
		Props:       d.Props,
		PointCount:  reg.PointCount(d.Path),
	}
	if includePoints {
		points := reg.PointsForDevice(d.Path)
		resp.Points = make([]pointResponse, 0, len(points))
		for _, p := range points {
			resp.Points = append(resp.Points, toPointResponse(p))
		}
	}
	return resp
}

func toPointResponse(p *model.Point) pointResponse {
	return pointResponse{
		ID:         p.ID,
		Path:       p.Path,
		Name:       p.Name,
		Desc:       p.Desc,
		DevicePath: p.DevicePath,
		ValueType:  string(p.ValueType),
		Direction:  string(p.Direction),
		Units:      p.Units,
		ScanRateMs: p.ScanRate.Milliseconds(),
		Props:      p.Props,
		Enabled:    p.Enabled,
		Value:      p.Current.Raw,
		Status:     uint8(p.Current.Status),
		Detail:     p.Current.Detail,
		Timestamp:  p.Current.Timestamp,
	}
}

// ---- Auth ----

// cloudAuthBaseURL is the Stratum cloud API base for auth calls.
// Injected at build time via build.ps1 — do not hardcode here.
// See build.ps1 at repo root for usage.
var cloudAuthBaseURL = "https://api.stratum.ecologik.io"

// makeLogin authenticates one email and password against whichever authority
// owns that address.
//
// A local account is tried first, and when one exists it is the whole answer —
// success or failure, with no cloud call. Falling through to the cloud on a
// failed local password would let one email resolve to two identities with two
// different roles depending on which password was typed, and would leak
// whether the local password differs from the cloud one.
//
// Every other address goes to the cloud, which checks the caller's grant on
// this instance and embeds the role. When the cloud cannot be reached the error
// says so plainly: on a building controller that is exactly the moment an
// operator needs to be told a local account is the way in.
//
// POST /api/v1/auth/login  {"email":"...","password":"..."}
// → {"token":"<signed-jwt>","source":"local"|"cloud"}
func makeLogin(httpClient *http.Client, instanceID string, svc *localuser.Service, link *cloudlink.Status) http.HandlerFunc {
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

		if svc != nil && hasLocalAccount(svc, body.Email) {
			token, expires, user, err := svc.Authenticate(body.Email, body.Password, clientAddr(r))
			if err != nil {
				status := http.StatusUnauthorized
				if errors.Is(err, localuser.ErrLockedOut) {
					status = http.StatusTooManyRequests
				}
				writeError(w, status, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"token":      token,
				"expires_at": expires.Unix(),
				"source":     auth.SourceLocal,
				"role":       user.Role,
			})
			return
		}

		payload, _ := json.Marshal(map[string]string{
			"email":       body.Email,
			"password":    body.Password,
			"scope":       "runtime",
			"instance_id": instanceID,
		})

		resp, err := httpClient.Post(
			cloudAuthBaseURL+"/v1/auth/login",
			"application/json",
			bytes.NewReader(payload),
		)
		if err != nil {
			link.Failure(err.Error())
			writeError(w, http.StatusBadGateway,
				"the Stratum cloud is unreachable, so cloud sign-in is unavailable — use a local account if this supervisor has one")
			return
		}
		defer resp.Body.Close()
		respBody, _ := io.ReadAll(resp.Body)

		if resp.StatusCode == http.StatusUnauthorized {
			link.Success()
			writeError(w, http.StatusUnauthorized, "invalid credentials")
			return
		}
		if resp.StatusCode != http.StatusOK {
			// This endpoint is unauthenticated, so the upstream status and body
			// stay in the log rather than going back to the caller.
			link.Failure(fmt.Sprintf("cloud returned %d", resp.StatusCode))
			log.Printf("auth: cloud returned %d: %s", resp.StatusCode, string(respBody))
			writeError(w, http.StatusBadGateway, "could not reach the Stratum cloud")
			return
		}
		link.Success()

		if svc != nil {
			// The station keeps its own record of who signed in, so its audit
			// trail covers cloud sessions too and not only local ones.
			svc.RecordCloudLogin(body.Email, clientAddr(r))
		}

		// Forward the cloud response (it holds the signed JWT), tagging the
		// source so the UI can show which authority let the caller in.
		var cloudResp map[string]any
		if err := json.Unmarshal(respBody, &cloudResp); err != nil {
			log.Printf("auth: unreadable cloud response: %v", err)
			writeError(w, http.StatusBadGateway, "could not reach the Stratum cloud")
			return
		}
		cloudResp["source"] = auth.SourceCloud
		writeJSON(w, http.StatusOK, cloudResp)
	}
}

// hasLocalAccount reports whether email belongs to a local account. A store
// error reads as "no", so a database problem falls through to the cloud rather
// than blocking every sign-in.
func hasLocalAccount(svc *localuser.Service, email string) bool {
	users, err := svc.List()
	if err != nil {
		return false
	}
	want := localuser.NormaliseEmail(email)
	for _, u := range users {
		if u.Email == want {
			return true
		}
	}
	return false
}

// makeLogout is a no-op server-side: JWT auth is stateless.
// The browser discards the token on receipt of 200.
// POST /api/v1/auth/logout
func makeLogout() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// makeMe returns the current user's identity from the JWT in context.
// GET /api/v1/auth/me
func makeMe() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := auth.ClaimsFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"user_id":       claims.UserID(),
			"email":         claims.Email,
			"integrator_id": claims.IntegratorID,
			"instance_id":   claims.InstanceID,
			"role":          claims.Role,
			// Which authority issued this session. The UI labels a local
			// session with it and hides cloud-only actions from one.
			"source": claims.Source,
		})
	}
}
