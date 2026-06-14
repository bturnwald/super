package api

import (
	"bas-supervisor/internal/dataflow"
	"bas-supervisor/internal/engine"
	"bas-supervisor/internal/model"
	"bas-supervisor/internal/store"
	"encoding/json"
	"net/http"
	"strconv"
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
	Value      any            `json:"value"`
	Status     uint8          `json:"status"`
	Timestamp  time.Time      `json:"timestamp"`
}

type projectResponse struct {
	Name         string `json:"name"`
	NetworkCount int    `json:"network_count"`
	DeviceCount  int    `json:"device_count"`
	PointCount   int    `json:"point_count"`
}

// ---- Health ----

func makeHealth() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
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

func buildProjectResponse(eng *engine.Engine) projectResponse {
	reg := eng.Registry()
	var pointCount int
	for _, dev := range reg.AllDevices() {
		pointCount += reg.PointCount(dev.Path)
	}
	return projectResponse{
		Name:         eng.ProjectName(),
		NetworkCount: len(reg.AllNetworks()),
		DeviceCount:  len(reg.AllDevices()),
		PointCount:   pointCount,
	}
}

// ---- Network handlers ----

func makeListNetworks(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		networks := eng.Registry().AllNetworks()
		resp := make([]networkResponse, 0, len(networks))
		for _, n := range networks {
			resp = append(resp, toNetworkResponse(n, eng.Registry()))
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func makeGetNetwork(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := pathParam(r)
		n, ok := eng.Registry().Network(path)
		if !ok {
			writeError(w, http.StatusNotFound, "network not found: "+path)
			return
		}
		writeJSON(w, http.StatusOK, toNetworkResponse(n, eng.Registry()))
	}
}

func makeAddNetwork(eng *engine.Engine, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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
			_ = st.SaveNetwork(n)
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
			_ = st.SaveNetwork(updated)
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
			_ = st.DeleteNetwork(path)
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
			resp = append(resp, toDeviceResponse(d, eng.Registry(), false))
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func makeGetDevice(eng *engine.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := pathParam(r)
		dev, ok := eng.Registry().Device(path)
		if !ok {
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
			_ = st.SaveDevice(dev)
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
			_ = st.DeleteDevice(path)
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
		}
		if pt.Props == nil {
			pt.Props = make(map[string]any)
		}
		if err := eng.AddPoint(pt); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if st != nil {
			_ = st.SavePoint(pt)
		}
		writeJSON(w, http.StatusCreated, toPointResponse(pt))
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
			_ = st.DeletePoint(pointPath)
			_ = st.DeletePointValue(pointPath)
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
	ID   string `json:"id"`
	Name string `json:"name"`
}

type sheetDetailResponse struct {
	ID         string                    `json:"id"`
	Name       string                    `json:"name"`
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
			resp = append(resp, sheetSummaryResponse{ID: s.ID, Name: s.Name})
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
		resp := sheetDetailResponse{ID: s.ID, Name: s.Name}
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
			if payload, err := json.Marshal(&s); err == nil {
				_ = st.SaveSheet(s.ID, s.Name, string(payload))
			}
		}
		writeJSON(w, http.StatusCreated, sheetSummaryResponse{ID: s.ID, Name: s.Name})
	}
}

func makeRemoveSheet(eng *engine.Engine, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		eng.RemoveSheet(id)
		if st != nil {
			_ = st.DeleteSheet(id)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func makeUpdateSheet(eng *engine.Engine, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		var s dataflow.Sheet
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			writeError(w, http.StatusBadRequest, "invalid sheet JSON: "+err.Error())
			return
		}
		s.ID = id
		eng.RemoveSheet(id)
		if err := eng.AddSheet(&s); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if st != nil {
			if payload, err := json.Marshal(&s); err == nil {
				_ = st.SaveSheet(s.ID, s.Name, string(payload))
			}
		}
		writeJSON(w, http.StatusOK, sheetSummaryResponse{ID: s.ID, Name: s.Name})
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
		Value:      p.Current.Raw,
		Status:     uint8(p.Current.Status),
		Timestamp:  p.Current.Timestamp,
	}
}
