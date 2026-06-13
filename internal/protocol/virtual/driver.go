// Package virtual implements an in-memory protocol driver for virtual points.
// Virtual points have no physical device — their values live in RAM and are
// written directly via the API or wire sheet point_write nodes.
// Subscribe is fully supported, so writes propagate to the bus instantly
// without waiting for the next poll tick.
//
// Points with a "webhook_url" prop are polled via HTTP GET on each scan tick.
// An optional "json_path" prop (dot-separated, e.g. "data.temperature") extracts
// a nested field from the JSON response.
package virtual

import (
	"bas-supervisor/internal/model"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Driver is a zero-configuration, in-memory protocol driver.
type Driver struct {
	mu         sync.RWMutex
	vals       map[string]model.Value       // point path → current value
	subs       map[string]chan<- model.Value // point path → COV subscriber channel
	httpClient *http.Client
}

func NewDriver() *Driver {
	return &Driver{
		vals: make(map[string]model.Value),
		subs: make(map[string]chan<- model.Value),
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

// Connect is a no-op — virtual networks need no transport.
func (d *Driver) Connect(_ context.Context, _ *model.Network) error { return nil }

// Close is a no-op.
func (d *Driver) Close() error { return nil }

// AddDevice is a no-op — virtual devices need no driver registration.
func (d *Driver) AddDevice(_ *model.Device) error { return nil }

// RemoveDevice cleans up stored values for all points on the device.
func (d *Driver) RemoveDevice(devicePath string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for path := range d.vals {
		if isUnder(path, devicePath) {
			delete(d.vals, path)
			delete(d.subs, path)
		}
	}
	return nil
}

// ReadPoints returns the current value for each point.
// Points with a "webhook_url" prop are fetched via HTTP GET concurrently;
// all others return their in-memory value.
func (d *Driver) ReadPoints(ctx context.Context, points []*model.Point) ([]model.Value, error) {
	out := make([]model.Value, len(points))
	var wg sync.WaitGroup

	for i, pt := range points {
		if url, ok := pt.Props["webhook_url"].(string); ok && url != "" {
			wg.Add(1)
			go func(idx int, p *model.Point, u string) {
				defer wg.Done()
				out[idx] = d.fetchWebhook(ctx, p, u)
			}(i, pt, url)
		} else {
			d.mu.RLock()
			if v, ok := d.vals[pt.Path]; ok {
				out[i] = v
			} else {
				out[i] = model.NewValue(nil)
			}
			d.mu.RUnlock()
		}
	}

	wg.Wait()
	return out, nil
}

// WritePoint stores the value and immediately notifies any COV subscriber.
func (d *Driver) WritePoint(_ context.Context, pt *model.Point, v model.Value) error {
	if v.Timestamp.IsZero() {
		v.Timestamp = time.Now()
	}
	d.mu.Lock()
	d.vals[pt.Path] = v
	ch := d.subs[pt.Path]
	d.mu.Unlock()

	if ch != nil {
		select {
		case ch <- v:
		default:
		}
	}
	return nil
}

// Subscribe registers a COV channel for the point (scan_rate_ms == 0).
// The first notification is sent immediately with the current value.
func (d *Driver) Subscribe(_ context.Context, pt *model.Point, ch chan<- model.Value) error {
	d.mu.Lock()
	d.subs[pt.Path] = ch
	current := d.vals[pt.Path]
	d.mu.Unlock()

	if current.Raw != nil {
		select {
		case ch <- current:
		default:
		}
	}
	return nil
}

// Unsubscribe removes the COV subscription for the point.
func (d *Driver) Unsubscribe(_ context.Context, pt *model.Point) error {
	d.mu.Lock()
	delete(d.subs, pt.Path)
	d.mu.Unlock()
	return nil
}

// ---- Webhook helpers ----

func (d *Driver) fetchWebhook(ctx context.Context, pt *model.Point, rawURL string) model.Value {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return model.FaultValue()
	}
	resp, err := d.httpClient.Do(req)
	if err != nil {
		return model.FaultValue()
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return model.FaultValue()
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return model.FaultValue()
	}

	jsonPath, _ := pt.Props["json_path"].(string)
	raw, err := extractJSONValue(body, jsonPath)
	if err != nil {
		return model.FaultValue()
	}

	v := model.NewValue(raw)
	// Cache so Subscribe/ReadPoints return the latest fetched value.
	d.mu.Lock()
	d.vals[pt.Path] = v
	ch := d.subs[pt.Path]
	d.mu.Unlock()
	if ch != nil {
		select {
		case ch <- v:
		default:
		}
	}
	return v
}

// extractJSONValue unmarshals data and traverses a dot-separated path.
// An empty path returns the root value.
func extractJSONValue(data []byte, path string) (any, error) {
	var root any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("virtual: parse webhook response: %w", err)
	}
	if path == "" {
		return root, nil
	}
	current := root
	for _, key := range strings.Split(path, ".") {
		m, ok := current.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("virtual: json_path %q: expected object at key %q", path, key)
		}
		current, ok = m[key]
		if !ok {
			return nil, fmt.Errorf("virtual: json_path %q: key %q not found", path, key)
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
