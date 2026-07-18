package engine

import (
	"bas-supervisor/internal/model"
	"fmt"
	"sync"
)

// Registry is a thread-safe store of every Network, Device, and Point in the project,
// indexed by their unique path strings.
type Registry struct {
	mu sync.RWMutex

	networks map[string]*model.Network
	devices  map[string]*model.Device
	points   map[string]*model.Point

	// networkOrder preserves network registration order — Go map iteration is
	// randomized, and the network list must not reorder itself between fetches.
	networkOrder []string

	// Reverse indexes for fast child lookups.
	networkDevices map[string][]string // network path → device paths
	devicePoints   map[string][]string // device path  → point paths
	pointDevice    map[string]string   // point path   → device path
}

func newRegistry() *Registry {
	return &Registry{
		networks:       make(map[string]*model.Network),
		devices:        make(map[string]*model.Device),
		points:         make(map[string]*model.Point),
		networkDevices: make(map[string][]string),
		devicePoints:   make(map[string][]string),
		pointDevice:    make(map[string]string),
	}
}

// ---- Registration ----

func (r *Registry) RegisterNetwork(n *model.Network) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.networks[n.Path] = n
	r.networkOrder = appendUnique(r.networkOrder, n.Path)
	if _, ok := r.networkDevices[n.Path]; !ok {
		r.networkDevices[n.Path] = nil
	}
}

func (r *Registry) RegisterDevice(d *model.Device) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.devices[d.Path] = d
	r.networkDevices[d.NetworkPath] = appendUnique(r.networkDevices[d.NetworkPath], d.Path)
	if _, ok := r.devicePoints[d.Path]; !ok {
		r.devicePoints[d.Path] = nil
	}
}

func (r *Registry) RegisterPoint(p *model.Point) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.points[p.Path] = p
	r.devicePoints[p.DevicePath] = appendUnique(r.devicePoints[p.DevicePath], p.Path)
	r.pointDevice[p.Path] = p.DevicePath
}

// ---- Lookups ----

func (r *Registry) Network(path string) (*model.Network, bool) {
	r.mu.RLock()
	n, ok := r.networks[path]
	r.mu.RUnlock()
	return n, ok
}

func (r *Registry) Device(path string) (*model.Device, bool) {
	r.mu.RLock()
	d, ok := r.devices[path]
	r.mu.RUnlock()
	return d, ok
}

func (r *Registry) Point(path string) (*model.Point, bool) {
	r.mu.RLock()
	p, ok := r.points[path]
	r.mu.RUnlock()
	return p, ok
}

func (r *Registry) DeviceForPoint(pointPath string) (*model.Device, error) {
	r.mu.RLock()
	devPath, ok := r.pointDevice[pointPath]
	r.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("engine: no device owns point %q", pointPath)
	}
	d, _ := r.Device(devPath)
	return d, nil
}

func (r *Registry) NetworkForDevice(devicePath string) (*model.Network, error) {
	d, ok := r.Device(devicePath)
	if !ok {
		return nil, fmt.Errorf("engine: device %q not found", devicePath)
	}
	n, ok := r.Network(d.NetworkPath)
	if !ok {
		return nil, fmt.Errorf("engine: network %q not found for device %q", d.NetworkPath, devicePath)
	}
	return n, nil
}

// ---- Snapshots ----

// AllNetworks returns every network in stable registration order.
func (r *Registry) AllNetworks() []*model.Network {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*model.Network, 0, len(r.networkOrder))
	for _, path := range r.networkOrder {
		if n, ok := r.networks[path]; ok {
			out = append(out, n)
		}
	}
	return out
}

// AllDevices returns every device grouped by network in stable registration order.
func (r *Registry) AllDevices() []*model.Device {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*model.Device, 0, len(r.devices))
	for _, netPath := range r.networkOrder {
		for _, devPath := range r.networkDevices[netPath] {
			if d, ok := r.devices[devPath]; ok {
				out = append(out, d)
			}
		}
	}
	return out
}

// AllPoints returns every registered point. Order is not guaranteed; callers that
// need a stable sort (e.g. API responses) should sort by path after calling.
// This is a flat O(N) range over the points map — avoids the three-level nested
// loop over networkOrder → networkDevices → devicePoints that the old implementation
// used, which serialised all readers under one lock for much longer than necessary.
func (r *Registry) AllPoints() []*model.Point {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*model.Point, 0, len(r.points))
	for _, p := range r.points {
		out = append(out, p)
	}
	return out
}

func (r *Registry) DevicesForNetwork(networkPath string) []*model.Device {
	r.mu.RLock()
	paths := r.networkDevices[networkPath]
	r.mu.RUnlock()
	out := make([]*model.Device, 0, len(paths))
	for _, p := range paths {
		if d, ok := r.Device(p); ok {
			out = append(out, d)
		}
	}
	return out
}

func (r *Registry) PointsForDevice(devicePath string) []*model.Point {
	r.mu.RLock()
	paths := r.devicePoints[devicePath]
	r.mu.RUnlock()
	out := make([]*model.Point, 0, len(paths))
	for _, p := range paths {
		if pt, ok := r.Point(p); ok {
			out = append(out, pt)
		}
	}
	return out
}

// ---- Mutations ----

func (r *Registry) RemoveNetwork(path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.networks, path)
	delete(r.networkDevices, path)
	r.networkOrder = removeFrom(r.networkOrder, path)
}

func (r *Registry) RemoveDevice(path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	dev, ok := r.devices[path]
	if !ok {
		return
	}
	delete(r.devices, path)
	r.networkDevices[dev.NetworkPath] = removeFrom(r.networkDevices[dev.NetworkPath], path)
	for _, pPath := range r.devicePoints[path] {
		delete(r.points, pPath)
		delete(r.pointDevice, pPath)
	}
	delete(r.devicePoints, path)
}

func (r *Registry) AddPoint(p *model.Point) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.points[p.Path] = p
	r.devicePoints[p.DevicePath] = appendUnique(r.devicePoints[p.DevicePath], p.Path)
	r.pointDevice[p.Path] = p.DevicePath
}

func (r *Registry) RemovePoint(pointPath string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	devPath := r.pointDevice[pointPath]
	delete(r.points, pointPath)
	delete(r.pointDevice, pointPath)
	r.devicePoints[devPath] = removeFrom(r.devicePoints[devPath], pointPath)
}

// PointCount returns the number of points registered for a device.
func (r *Registry) PointCount(devicePath string) int {
	r.mu.RLock()
	n := len(r.devicePoints[devicePath])
	r.mu.RUnlock()
	return n
}

// Clear removes all data from the registry, resetting it to an empty state.
func (r *Registry) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.networks = make(map[string]*model.Network)
	r.devices = make(map[string]*model.Device)
	r.points = make(map[string]*model.Point)
	r.networkOrder = nil
	r.networkDevices = make(map[string][]string)
	r.devicePoints = make(map[string][]string)
	r.pointDevice = make(map[string]string)
}

// ---- Helpers ----

func appendUnique(slice []string, s string) []string {
	for _, existing := range slice {
		if existing == s {
			return slice
		}
	}
	return append(slice, s)
}

func removeFrom(slice []string, s string) []string {
	out := slice[:0]
	for _, v := range slice {
		if v != s {
			out = append(out, v)
		}
	}
	return out
}
