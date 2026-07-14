// Package http implements a protocol driver for third-party HTTP/REST services.
// A Device represents one external service (base URL + optional auth header).
// A Point represents one field on that service: polled via GET on each scan
// tick (with an optional dot-separated "json_path" to extract a nested field),
// and pushed via POST/PUT on write for points with Direction out/inout.
//
// There is no native push mechanism for HTTP services, so Subscribe always
// fails — points must use a non-zero ScanRate to be polled.
package http

import (
	"bas-supervisor/internal/model"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

type deviceConfig struct {
	baseURL    string
	authHeader string
	authValue  string
}

// Driver polls and pushes values to third-party HTTP/REST services.
type Driver struct {
	mu      sync.RWMutex
	devices map[string]deviceConfig // device path -> config
	vals    map[string]model.Value  // point path -> last read value
	client  *http.Client
}

func NewDriver() *Driver {
	return &Driver{
		devices: make(map[string]deviceConfig),
		vals:    make(map[string]model.Value),
		client:  &http.Client{Timeout: 10 * time.Second},
	}
}

// Connect is a no-op — each device carries its own base URL.
func (d *Driver) Connect(_ context.Context, _ *model.Network) error { return nil }

// Close is a no-op.
func (d *Driver) Close() error { return nil }

// AddDevice records the service's base URL and auth header from device.Props.
func (d *Driver) AddDevice(dev *model.Device) error {
	cfg := deviceConfig{
		baseURL:    stringProp(dev.Props, "base_url"),
		authHeader: stringProp(dev.Props, "auth_header"),
		authValue:  stringProp(dev.Props, "auth_value"),
	}
	d.mu.Lock()
	d.devices[dev.Path] = cfg
	d.mu.Unlock()
	return nil
}

// RemoveDevice deregisters the service and clears cached point values.
func (d *Driver) RemoveDevice(devicePath string) error {
	d.mu.Lock()
	delete(d.devices, devicePath)
	for path := range d.vals {
		if isUnder(path, devicePath) {
			delete(d.vals, path)
		}
	}
	d.mu.Unlock()
	return nil
}

// ReadPoints fetches each point concurrently via HTTP GET (or pt.Props["method"]).
func (d *Driver) ReadPoints(ctx context.Context, points []*model.Point) ([]model.Value, error) {
	out := make([]model.Value, len(points))
	var wg sync.WaitGroup
	for i, pt := range points {
		wg.Add(1)
		go func(idx int, p *model.Point) {
			defer wg.Done()
			out[idx] = d.fetch(ctx, p)
		}(i, pt)
	}
	wg.Wait()
	return out, nil
}

func (d *Driver) fetch(ctx context.Context, pt *model.Point) model.Value {
	d.mu.RLock()
	cfg, ok := d.devices[pt.DevicePath]
	d.mu.RUnlock()
	if !ok || cfg.baseURL == "" {
		return model.FaultValueWithDetail("device not configured")
	}

	url := joinURL(cfg.baseURL, stringProp(pt.Props, "path"))
	method := stringProp(pt.Props, "method")
	if method == "" {
		method = http.MethodGet
	}

	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return model.FaultValueWithDetail("build request: " + err.Error())
	}
	if cfg.authHeader != "" {
		req.Header.Set(cfg.authHeader, cfg.authValue)
	}

	resp, err := d.client.Do(req)
	if err != nil {
		return model.FaultValueWithDetail("request failed: " + err.Error())
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return model.FaultValueWithDetail("read response: " + err.Error())
	}

	// Go's transport transparently decompresses a single gzip layer when the
	// request didn't set its own Accept-Encoding header (true here), but
	// some servers/proxies double-gzip — a misconfigured layer compresses an
	// already-compressed upstream response — leaving one layer still
	// encoded even after Go's transparent handling. Content-Encoding can't
	// be trusted to detect this: Go strips that header as soon as it
	// unwraps the outer layer, whether or not an inner layer remains.
	// Sniff the gzip magic number on the actual bytes instead, and unwrap
	// repeatedly (capped, as a safety net against pathological nesting).
	for i := 0; i < 3 && len(body) >= 2 && body[0] == 0x1f && body[1] == 0x8b; i++ {
		gz, gzErr := gzip.NewReader(bytes.NewReader(body))
		if gzErr != nil {
			return model.FaultValueWithDetail("gzip decode: " + gzErr.Error())
		}
		decoded, readErr := io.ReadAll(gz)
		gz.Close()
		if readErr != nil {
			return model.FaultValueWithDetail("gzip decode: " + readErr.Error())
		}
		body = decoded
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return model.FaultValueWithDetail(fmt.Sprintf("HTTP %d: %s", resp.StatusCode, truncate(body)))
	}

	raw, err := extractJSONValue(body, stringProp(pt.Props, "json_path"))
	if err != nil {
		return model.FaultValueWithDetail(err.Error())
	}

	v := model.NewValue(raw)
	v.Detail = truncate(body)
	d.mu.Lock()
	d.vals[pt.Path] = v
	d.mu.Unlock()
	return v
}

// truncate caps a raw response body for storage in Value.Detail so a large
// or runaway response can't bloat memory or the API payload indefinitely.
const maxDetailLen = 4000

func truncate(b []byte) string {
	if len(b) <= maxDetailLen {
		return string(b)
	}
	return fmt.Sprintf("%s... (truncated, %d bytes total)", b[:maxDetailLen], len(b))
}

// WritePoint caches the value locally, and for points with Direction out/inout,
// pushes it to the service via POST (or pt.Props["write_method"]).
func (d *Driver) WritePoint(ctx context.Context, pt *model.Point, v model.Value) error {
	if v.Timestamp.IsZero() {
		v.Timestamp = time.Now()
	}
	d.mu.Lock()
	d.vals[pt.Path] = v
	d.mu.Unlock()

	if pt.Direction == model.DirIn {
		return nil
	}

	d.mu.RLock()
	cfg, ok := d.devices[pt.DevicePath]
	d.mu.RUnlock()
	if !ok || cfg.baseURL == "" {
		return fmt.Errorf("http: device %q not configured", pt.DevicePath)
	}

	url := joinURL(cfg.baseURL, stringProp(pt.Props, "path"))
	method := stringProp(pt.Props, "write_method")
	if method == "" {
		method = http.MethodPost
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(writeBody(pt, v)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.authHeader != "" {
		req.Header.Set(cfg.authHeader, cfg.authValue)
	}

	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("http: write to %s: status %d", url, resp.StatusCode)
	}
	return nil
}

// writeBody builds the push request body. pt.Props["write_template"] may contain
// a "{{value}}" placeholder for custom payload shapes; otherwise a default
// {"value": ...} JSON body is sent.
func writeBody(pt *model.Point, v model.Value) []byte {
	if tmpl := stringProp(pt.Props, "write_template"); tmpl != "" {
		literal, err := json.Marshal(v.Raw)
		if err != nil {
			literal = []byte("null")
		}
		return []byte(strings.ReplaceAll(tmpl, "{{value}}", string(literal)))
	}
	body, err := json.Marshal(map[string]any{"value": v.Raw})
	if err != nil {
		return []byte("{}")
	}
	return body
}

// Subscribe always fails — HTTP services have no native push mechanism.
func (d *Driver) Subscribe(_ context.Context, _ *model.Point, _ chan<- model.Value) error {
	return fmt.Errorf("http: COV/push subscriptions not supported, use a scan rate")
}

// Unsubscribe is a no-op since Subscribe never succeeds.
func (d *Driver) Unsubscribe(_ context.Context, _ *model.Point) error { return nil }

// ---- helpers ----

func stringProp(props map[string]any, key string) string {
	s, _ := props[key].(string)
	return s
}

func joinURL(base, path string) string {
	if path == "" {
		return base
	}
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(path, "/")
}

// extractJSONValue unmarshals data and traverses a dot-separated path.
// An empty path returns the root value.
func extractJSONValue(data []byte, path string) (any, error) {
	var root any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("http: parse response: %w", err)
	}
	if path == "" {
		return root, nil
	}
	current := root
	for _, key := range strings.Split(path, ".") {
		m, ok := current.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("http: json_path %q: expected object at key %q", path, key)
		}
		current, ok = m[key]
		if !ok {
			return nil, fmt.Errorf("http: json_path %q: key %q not found", path, key)
		}
	}
	return current, nil
}

// isUnder returns true if path is a child of parent in the path hierarchy.
func isUnder(path, parent string) bool {
	if len(path) <= len(parent) {
		return false
	}
	return path[:len(parent)] == parent && path[len(parent)] == '/'
}
