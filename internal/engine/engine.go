package engine

import (
	"bas-supervisor/internal/bus"
	"bas-supervisor/internal/dataflow"
	"bas-supervisor/internal/model"
	"bas-supervisor/internal/protocol"
	"bas-supervisor/internal/protocol/bacnet"
	httpsvc "bas-supervisor/internal/protocol/http"
	"bas-supervisor/internal/protocol/virtual"
	"bas-supervisor/internal/store"
	"context"
	"fmt"
	"strings"
	"sync"

	_ "bas-supervisor/internal/dataflow/nodes"
)

// internalNetworkPath is the hidden network/device that backs every wire-sheet
// "point" node — created lazily on first use. It is excluded from all discovery/
// listing APIs and the Network page; it exists purely so each point node gets a
// real, fully-functional model.Point (read/write/priority-array/COV/bus
// semantics identical to any BACnet or HTTP point) without cluttering the
// user-facing network list.
const (
	internalNetworkPath = "/net/internal"
	internalDevicePath  = internalNetworkPath + "/points"
)

// IsInternalPath reports whether path belongs to the hidden internal network
// (or is the network/device path itself). Used by the API layer to filter
// internal entities out of listing/discovery responses.
func IsInternalPath(path string) bool {
	return path == internalNetworkPath || strings.HasPrefix(path, internalNetworkPath+"/")
}

// networkState holds the live driver and poll scheduler for one connected network.
type networkState struct {
	driver    protocol.Driver
	scheduler *pollScheduler
	cancel    context.CancelFunc // cancels the network-scoped context (stops scheduler)
}

// deviceState holds the per-device cancel func and WaitGroup for COV forwarder goroutines.
// Scan-group polling is now managed by the network's pollScheduler, not by goroutines here.
type deviceState struct {
	cancel context.CancelFunc
	wg     sync.WaitGroup // waits for COV forwarder goroutines only
}

// Engine is the top-level supervisor orchestrator.
type Engine struct {
	bus      *bus.Bus
	registry *Registry
	project  *Project
	store    *store.Store

	mu             sync.RWMutex
	networkStates  map[string]*networkState
	deviceStates   map[string]*deviceState

	sheetMu   sync.RWMutex
	sheets    map[string]*dataflow.Sheet
	executors map[string]*dataflow.Executor

	setpointMu sync.Mutex // guards lazy creation of the global setpoints network/device

	slotPusher func(sheetID string, slots map[string]map[string]any)

	ctx    context.Context
	cancel context.CancelFunc
}

// SetStore wires up persistence for entities the engine creates on its own
// initiative (currently: the hidden global setpoints network/device/points
// created lazily by EnsurePoint). Optional — if unset, EnsurePoint still works
// for the lifetime of the process, but the setpoints won't survive a restart.
func (e *Engine) SetStore(st *store.Store) {
	e.store = st
}

func New(b *bus.Bus) *Engine {
	return &Engine{
		bus:           b,
		registry:      newRegistry(),
		networkStates: make(map[string]*networkState),
		deviceStates:  make(map[string]*deviceState),
		sheets:        make(map[string]*dataflow.Sheet),
		executors:     make(map[string]*dataflow.Executor),
	}
}

func (e *Engine) Load(p *Project) {
	e.project = p
	for _, n := range p.Networks {
		e.registry.RegisterNetwork(n)
	}
	for _, d := range p.Devices {
		e.registry.RegisterDevice(d)
	}
	for _, pt := range p.Points {
		e.registry.RegisterPoint(pt)
	}
}

// Start connects all project networks, starts pollers, and launches sheet executors.
func (e *Engine) Start(ctx context.Context) error {
	if e.project == nil {
		return fmt.Errorf("engine: no project loaded")
	}

	ctx, e.cancel = context.WithCancel(ctx)
	e.ctx = ctx

	for _, n := range e.project.Networks {
		if err := e.connectNetwork(ctx, n); err != nil {
			e.Stop()
			return fmt.Errorf("engine: connect network %s: %w", n.Path, err)
		}
	}

	for _, dev := range e.project.Devices {
		if err := e.registerAndPollDevice(dev); err != nil {
			e.Stop()
			return fmt.Errorf("engine: start device %s: %w", dev.Path, err)
		}
	}

	e.sheetMu.RLock()
	sheets := make([]*dataflow.Sheet, 0, len(e.sheets))
	for _, s := range e.sheets {
		sheets = append(sheets, s)
	}
	e.sheetMu.RUnlock()

	for _, s := range sheets {
		if err := e.startSheetExecutor(ctx, s); err != nil {
			e.Stop()
			return err
		}
	}

	return nil
}

// Stop gracefully shuts down all pollers, drivers, and sheet executors.
func (e *Engine) Stop() {
	if e.cancel != nil {
		e.cancel()
	}

	e.mu.Lock()
	oldStates := e.deviceStates
	e.deviceStates = make(map[string]*deviceState)
	oldNets := e.networkStates
	e.networkStates = make(map[string]*networkState)
	e.mu.Unlock()

	// Wait for COV forwarder goroutines (cancelled via e.cancel → devCtx).
	for _, s := range oldStates {
		s.wg.Wait()
	}
	// Wait for per-network scheduler goroutines (cancelled via e.cancel → netCtx),
	// then close the driver.
	for _, ns := range oldNets {
		if ns.scheduler != nil {
			ns.scheduler.stop()
		}
		_ = ns.driver.Close()
	}

	e.sheetMu.Lock()
	for _, exec := range e.executors {
		exec.Stop()
	}
	e.executors = make(map[string]*dataflow.Executor)
	e.sheetMu.Unlock()
}

// ---- Network management ----

// AddNetwork connects a new network at runtime and registers it.
func (e *Engine) AddNetwork(n *model.Network) error {
	if e.ctx == nil {
		return fmt.Errorf("engine: not started")
	}
	e.registry.RegisterNetwork(n)
	return e.connectNetwork(e.ctx, n)
}

// UpdateNetwork applies new config (name, desc, props) to an existing network and
// reconnects the driver. All device pollers are restarted against the new driver.
func (e *Engine) UpdateNetwork(n *model.Network) error {
	if e.ctx == nil {
		return fmt.Errorf("engine: not started")
	}

	// Stop device pollers but keep device registrations.
	for _, dev := range e.registry.DevicesForNetwork(n.Path) {
		e.stopDevicePoller(dev.Path)
	}

	// Cancel the old network's scheduler context, wait for it, then close the driver.
	e.mu.Lock()
	old := e.networkStates[n.Path]
	delete(e.networkStates, n.Path)
	e.mu.Unlock()
	if old != nil {
		if old.cancel != nil {
			old.cancel()
		}
		if old.scheduler != nil {
			old.scheduler.stop()
		}
		_ = old.driver.Close()
	}

	// Update registry entry in-place.
	e.registry.RegisterNetwork(n)

	// Reconnect with new config.
	if err := e.connectNetwork(e.ctx, n); err != nil {
		return err
	}

	// Re-register devices and restart pollers.
	e.mu.RLock()
	ns := e.networkStates[n.Path]
	e.mu.RUnlock()
	if ns != nil {
		for _, dev := range e.registry.DevicesForNetwork(n.Path) {
			if err := ns.driver.AddDevice(dev); err == nil {
				_ = e.startDevicePoller(dev, ns.driver)
			}
		}
	}
	return nil
}

// RemoveNetwork stops all devices on the network, closes the driver, and removes it.
func (e *Engine) RemoveNetwork(path string) error {
	for _, dev := range e.registry.DevicesForNetwork(path) {
		_ = e.removeDeviceInner(dev.Path)
	}

	e.mu.Lock()
	ns := e.networkStates[path]
	delete(e.networkStates, path)
	e.mu.Unlock()

	e.registry.RemoveNetwork(path)

	if ns != nil {
		if ns.cancel != nil {
			ns.cancel()
		}
		if ns.scheduler != nil {
			ns.scheduler.stop()
		}
		return ns.driver.Close()
	}
	return nil
}

// ---- Device management ----

// AddDevice connects a device to its network and starts polling at runtime.
func (e *Engine) AddDevice(dev *model.Device) error {
	if e.ctx == nil {
		return fmt.Errorf("engine: not started")
	}
	e.registry.RegisterDevice(dev)
	return e.registerAndPollDevice(dev)
}

// RemoveDevice stops polling, deregisters from the driver, and removes from registry.
func (e *Engine) RemoveDevice(path string) error {
	return e.removeDeviceInner(path)
}

// ---- Point management ----

// AddPoint adds a point to a device and restarts the device poller.
func (e *Engine) AddPoint(pt *model.Point) error {
	e.registry.AddPoint(pt)
	return e.restartDevicePoller(pt.DevicePath)
}

// RemovePoint removes a point and restarts the device poller.
func (e *Engine) RemovePoint(pointPath string) error {
	pt, ok := e.registry.Point(pointPath)
	if !ok {
		return fmt.Errorf("engine: point %q not found", pointPath)
	}
	devicePath := pt.DevicePath
	e.registry.RemovePoint(pointPath)
	return e.restartDevicePoller(devicePath)
}

// RestartDevicePoller restarts a device's polling goroutines so they pick up
// changes to its points' scan rates (e.g. after editing a point's
// definition). No-op if the engine isn't running or the network isn't
// connected. Other point-definition edits (name, units, props, etc.) need no
// restart — the poller and protocol drivers read straight from the same
// *model.Point the registry already holds.
func (e *Engine) RestartDevicePoller(devicePath string) error {
	return e.restartDevicePoller(devicePath)
}

// EnsurePoint returns the path of a wire-sheet point node's dedicated, fully-
// internal backing point, lazily creating it — and the hidden internal
// network/device — on first use. key must be a deterministic per-node identity
// (callers use "sheetID:nodeID" so each node gets its own point, never shared);
// name is the user-facing label stored on the point for display only. The
// returned point is a real model.Point — backed by the "virtual" driver, which
// implements protocol.PriorityController, so it supports a full BACnet-style
// 16-level priority array (override at a specific priority, release, and the
// node's continuously-computed "auto" value written at the lowest priority).
// Implements dataflow.PointRegistrar.
func (e *Engine) EnsurePoint(key, name string, valueType model.ValueType, enumSet []string, units string) (string, error) {
	if key == "" {
		return "", fmt.Errorf("engine: point key is required")
	}
	if e.ctx == nil {
		return "", fmt.Errorf("engine: not started")
	}

	e.setpointMu.Lock()
	defer e.setpointMu.Unlock()

	if _, ok := e.registry.Network(internalNetworkPath); !ok {
		net := &model.Network{
			Node:     model.Node{ID: model.NewID(), Path: internalNetworkPath, Name: "Internal", Props: map[string]any{}},
			Protocol: "virtual",
		}
		if err := e.AddNetwork(net); err != nil {
			return "", fmt.Errorf("engine: create internal network: %w", err)
		}
		if e.store != nil {
			_ = e.store.SaveNetwork(net)
		}
	}

	if _, ok := e.registry.Device(internalDevicePath); !ok {
		dev := &model.Device{
			Node:        model.Node{ID: model.NewID(), Path: internalDevicePath, Name: "Points", Props: map[string]any{}},
			NetworkPath: internalNetworkPath,
		}
		if err := e.AddDevice(dev); err != nil {
			return "", fmt.Errorf("engine: create internal device: %w", err)
		}
		if e.store != nil {
			_ = e.store.SaveDevice(dev)
		}
	}

	ptPath := internalDevicePath + "/" + sanitizeSetpointKey(key)
	if pt, ok := e.registry.Point(ptPath); ok {
		if name != "" && pt.Name != name {
			pt.Name = name
			if e.store != nil {
				_ = e.store.SavePoint(pt)
			}
		}
		return pt.Path, nil
	}

	if name == "" {
		name = key
	}
	pt := &model.Point{
		Node:       model.Node{ID: model.NewID(), Path: ptPath, Name: name, Props: map[string]any{}},
		DevicePath: internalDevicePath,
		ValueType:  valueType,
		Direction:  model.DirInOut,
		Units:      units,
		EnumSet:    enumSet,
		Enabled:    true,
	}
	if err := e.AddPoint(pt); err != nil {
		return "", fmt.Errorf("engine: create internal point %q: %w", key, err)
	}
	if e.store != nil {
		_ = e.store.SavePoint(pt)
	}
	return pt.Path, nil
}

// sanitizeSetpointKey turns an arbitrary key into a stable, URL-safe path segment.
func sanitizeSetpointKey(key string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(key) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	return b.String()
}

// ---- Point I/O ----

func (e *Engine) WritePoint(ctx context.Context, pointPath string, v model.Value) error {
	pt, ok := e.registry.Point(pointPath)
	if !ok {
		return fmt.Errorf("engine: point %q not found", pointPath)
	}
	net, err := e.registry.NetworkForDevice(pt.DevicePath)
	if err != nil {
		return err
	}
	e.mu.RLock()
	ns := e.networkStates[net.Path]
	e.mu.RUnlock()
	if ns == nil {
		return fmt.Errorf("engine: network %q not connected", net.Path)
	}
	if err := ns.driver.WritePoint(ctx, pt, v); err != nil {
		return err
	}
	// Update the registry immediately so the API reflects the new value without
	// waiting for the next poll tick. The poller will no-op on the next read if
	// the value hasn't changed (valuesEqual check in pollAndPublish).
	pt.Update(v)
	e.bus.PublishAll(pointPath, v)
	return nil
}

// PollPointNow performs an immediate, out-of-band read of a single point,
// independent of its normal scan-rate schedule and Enabled state, and
// publishes the result exactly like a normal poll tick would. Does not
// affect the device's offline-backoff timer (see poller.go) — it bypasses
// the scan-group loop entirely via a direct driver call.
func (e *Engine) PollPointNow(ctx context.Context, pointPath string) (model.Value, error) {
	pt, ok := e.registry.Point(pointPath)
	if !ok {
		return model.Value{}, fmt.Errorf("engine: point %q not found", pointPath)
	}
	net, err := e.registry.NetworkForDevice(pt.DevicePath)
	if err != nil {
		return model.Value{}, err
	}
	e.mu.RLock()
	ns := e.networkStates[net.Path]
	e.mu.RUnlock()
	if ns == nil {
		return model.Value{}, fmt.Errorf("engine: network %q not connected", net.Path)
	}
	values, err := ns.driver.ReadPoints(ctx, []*model.Point{pt})
	if err != nil {
		return model.Value{}, err
	}
	if len(values) == 0 {
		return model.Value{}, fmt.Errorf("engine: no value returned for point %q", pointPath)
	}
	v := values[0]
	pt.Update(v)
	e.bus.PublishAll(pointPath, v)
	return v, nil
}

func (e *Engine) GetPoint(path string) (model.Value, error) {
	pt, ok := e.registry.Point(path)
	if !ok {
		return model.FaultValue(), fmt.Errorf("engine: point %q not found", path)
	}
	return pt.Current, nil
}

// ---- Priority arrays ----

// ReadPriorityArray reads the BACnet priority array for a commandable point.
func (e *Engine) ReadPriorityArray(ctx context.Context, pointPath string) (*protocol.PriorityArrayResult, error) {
	pt, ok := e.registry.Point(pointPath)
	if !ok {
		return nil, fmt.Errorf("engine: point %q not found", pointPath)
	}
	net, err := e.registry.NetworkForDevice(pt.DevicePath)
	if err != nil {
		return nil, err
	}
	e.mu.RLock()
	ns := e.networkStates[net.Path]
	e.mu.RUnlock()
	if ns == nil {
		return nil, fmt.Errorf("engine: network %q not connected", net.Path)
	}
	pc, ok := ns.driver.(protocol.PriorityController)
	if !ok {
		return nil, fmt.Errorf("engine: protocol does not support priority arrays")
	}
	return pc.ReadPriorityArray(ctx, pt)
}

// WritePointAtPriority writes a value at a specific BACnet priority level (1–16).
func (e *Engine) WritePointAtPriority(ctx context.Context, pointPath string, v model.Value, priority uint8) error {
	pt, ok := e.registry.Point(pointPath)
	if !ok {
		return fmt.Errorf("engine: point %q not found", pointPath)
	}
	net, err := e.registry.NetworkForDevice(pt.DevicePath)
	if err != nil {
		return err
	}
	e.mu.RLock()
	ns := e.networkStates[net.Path]
	e.mu.RUnlock()
	if ns == nil {
		return fmt.Errorf("engine: network %q not connected", net.Path)
	}
	pc, ok := ns.driver.(protocol.PriorityController)
	if !ok {
		return fmt.Errorf("engine: protocol does not support priority arrays")
	}
	return pc.WritePointAtPriority(ctx, pt, v, priority)
}

// ReleasePoint writes NULL at a specific BACnet priority, relinquishing that override.
func (e *Engine) ReleasePoint(ctx context.Context, pointPath string, priority uint8) error {
	pt, ok := e.registry.Point(pointPath)
	if !ok {
		return fmt.Errorf("engine: point %q not found", pointPath)
	}
	net, err := e.registry.NetworkForDevice(pt.DevicePath)
	if err != nil {
		return err
	}
	e.mu.RLock()
	ns := e.networkStates[net.Path]
	e.mu.RUnlock()
	if ns == nil {
		return fmt.Errorf("engine: network %q not connected", net.Path)
	}
	pc, ok := ns.driver.(protocol.PriorityController)
	if !ok {
		return fmt.Errorf("engine: protocol does not support priority arrays")
	}
	return pc.ReleasePoint(ctx, pt, priority)
}

// ---- Discovery / Browse ----

// Discover runs device discovery on the named network.
func (e *Engine) Discover(ctx context.Context, networkPath string) ([]*model.Device, error) {
	e.mu.RLock()
	ns := e.networkStates[networkPath]
	e.mu.RUnlock()
	if ns == nil {
		return nil, fmt.Errorf("engine: network %q not connected", networkPath)
	}
	disc, ok := ns.driver.(protocol.Discoverer)
	if !ok {
		return nil, fmt.Errorf("engine: protocol does not support discovery")
	}
	return disc.Discover(ctx)
}

// FetchObjectName reads the BACnet ObjectName property for a point and returns
// it as a string, or ("", nil) if the driver does not support it or the
// property is not a string. Used to auto-populate the point name on add.
func (e *Engine) FetchObjectName(ctx context.Context, pt *model.Point) (string, error) {
	dev, ok := e.registry.Device(pt.DevicePath)
	if !ok {
		return "", fmt.Errorf("engine: device %q not found", pt.DevicePath)
	}
	e.mu.RLock()
	ns := e.networkStates[dev.NetworkPath]
	e.mu.RUnlock()
	if ns == nil {
		return "", nil // network not connected; skip silently
	}
	type objectNameFetcher interface {
		FetchObjectName(ctx context.Context, pt *model.Point) (string, error)
	}
	f, ok := ns.driver.(objectNameFetcher)
	if !ok {
		return "", nil // driver doesn't support object name reads
	}
	return f.FetchObjectName(ctx, pt)
}

// BrowseObjects reads the object list from a device.
func (e *Engine) BrowseObjects(ctx context.Context, devicePath string) ([]protocol.DiscoveredObject, error) {
	dev, ok := e.registry.Device(devicePath)
	if !ok {
		return nil, fmt.Errorf("engine: device %q not found", devicePath)
	}
	e.mu.RLock()
	ns := e.networkStates[dev.NetworkPath]
	e.mu.RUnlock()
	if ns == nil {
		return nil, fmt.Errorf("engine: network %q not connected", dev.NetworkPath)
	}
	browser, ok := ns.driver.(protocol.ObjectBrowser)
	if !ok {
		return nil, fmt.Errorf("engine: protocol does not support object browsing")
	}
	return browser.BrowseObjects(ctx, devicePath)
}

// ---- Sheet management ----

func (e *Engine) AddSheet(s *dataflow.Sheet) error {
	e.sheetMu.Lock()
	e.sheets[s.ID] = s
	e.sheetMu.Unlock()
	if e.ctx != nil {
		return e.startSheetExecutor(e.ctx, s)
	}
	return nil
}

func (e *Engine) RemoveSheet(id string) {
	e.sheetMu.Lock()
	exec := e.executors[id]
	delete(e.sheets, id)
	delete(e.executors, id)
	e.sheetMu.Unlock()
	if exec != nil {
		exec.Stop()
	}
}

func (e *Engine) Sheet(id string) (*dataflow.Sheet, *dataflow.Executor, bool) {
	e.sheetMu.RLock()
	s, ok := e.sheets[id]
	exec := e.executors[id]
	e.sheetMu.RUnlock()
	return s, exec, ok
}

func (e *Engine) AllSheets() []*dataflow.Sheet {
	e.sheetMu.RLock()
	defer e.sheetMu.RUnlock()
	out := make([]*dataflow.Sheet, 0, len(e.sheets))
	for _, s := range e.sheets {
		out = append(out, s)
	}
	return out
}

// ---- Accessors ----

func (e *Engine) ProjectName() string {
	if e.project == nil {
		return ""
	}
	return e.project.Name
}

func (e *Engine) Bus() *bus.Bus       { return e.bus }
func (e *Engine) Registry() *Registry { return e.registry }

// SetProjectName updates the in-memory project name.
func (e *Engine) SetProjectName(name string) {
	if e.project != nil {
		e.project.Name = name
	} else {
		e.project = &Project{Name: name}
	}
}

// Reset stops all running pollers, closes all drivers, stops all sheet
// executors, and clears the registry. The engine context remains alive so
// AddNetwork/AddDevice/AddPoint can be called immediately after.
func (e *Engine) Reset(projectName string) {
	// Stop device pollers (cancels COV goroutines, removes from schedulers).
	e.mu.Lock()
	paths := make([]string, 0, len(e.deviceStates))
	for path := range e.deviceStates {
		paths = append(paths, path)
	}
	e.mu.Unlock()
	for _, path := range paths {
		e.stopDevicePoller(path)
	}

	// Cancel network contexts, stop schedulers, close drivers.
	e.mu.Lock()
	oldNets := e.networkStates
	e.networkStates = make(map[string]*networkState)
	e.mu.Unlock()
	for _, ns := range oldNets {
		if ns.cancel != nil {
			ns.cancel()
		}
		if ns.scheduler != nil {
			ns.scheduler.stop()
		}
		_ = ns.driver.Close()
	}

	// Stop all sheet executors.
	e.sheetMu.Lock()
	for _, exec := range e.executors {
		exec.Stop()
	}
	e.executors = make(map[string]*dataflow.Executor)
	e.sheets = make(map[string]*dataflow.Sheet)
	e.sheetMu.Unlock()

	// Clear the registry in-place (pointer stays valid for concurrent readers).
	e.registry.Clear()
	e.project = &Project{Name: projectName}
}

// SetSlotPusher registers a callback invoked after every wire sheet wave settles.
// The hub calls this to push live slot values to WebSocket subscribers.
func (e *Engine) SetSlotPusher(fn func(sheetID string, slots map[string]map[string]any)) {
	e.slotPusher = fn
}

// ---- Internal ----

func (e *Engine) connectNetwork(ctx context.Context, n *model.Network) error {
	driver, err := e.newDriver(n.Protocol)
	if err != nil {
		return err
	}
	if err := driver.Connect(ctx, n); err != nil {
		return err
	}
	// Each network gets its own context so its scheduler can be stopped independently
	// (e.g. UpdateNetwork) without cancelling the whole engine.
	netCtx, netCancel := context.WithCancel(ctx)
	e.mu.Lock()
	e.networkStates[n.Path] = &networkState{
		driver:    driver,
		scheduler: newPollScheduler(netCtx),
		cancel:    netCancel,
	}
	e.mu.Unlock()
	return nil
}

func (e *Engine) registerAndPollDevice(dev *model.Device) error {
	e.mu.RLock()
	ns := e.networkStates[dev.NetworkPath]
	e.mu.RUnlock()
	if ns == nil {
		return fmt.Errorf("engine: network %q not connected", dev.NetworkPath)
	}
	if err := ns.driver.AddDevice(dev); err != nil {
		return err
	}
	return e.startDevicePoller(dev, ns.driver)
}

func (e *Engine) startDevicePoller(dev *model.Device, driver protocol.Driver) error {
	points := e.registry.PointsForDevice(dev.Path)
	poller := newDevicePoller(driver, dev.Path, points, e.bus)

	devCtx, cancel := context.WithCancel(e.ctx)
	state := &deviceState{cancel: cancel}

	// COV subscriptions are still event-driven; each needs its own goroutine.
	for _, pt := range poller.covPoints {
		ch := make(chan model.Value, 16)
		if err := driver.Subscribe(devCtx, pt, ch); err == nil {
			state.wg.Add(1)
			go func(point *model.Point) {
				defer state.wg.Done()
				poller.forwardCOV(devCtx, point, ch)
			}(pt)
		}
	}

	// Scan-group polling is handled by the network's shared worker pool.
	e.mu.RLock()
	ns := e.networkStates[dev.NetworkPath]
	e.mu.RUnlock()
	if ns != nil {
		ns.scheduler.addDevice(dev.Path, poller, devCtx)
	}

	e.mu.Lock()
	e.deviceStates[dev.Path] = state
	e.mu.Unlock()
	return nil
}

func (e *Engine) stopDevicePoller(path string) {
	e.mu.Lock()
	state, ok := e.deviceStates[path]
	if ok {
		delete(e.deviceStates, path)
	}
	e.mu.Unlock()
	if !ok {
		return
	}
	// Cancel device context: interrupts in-flight polls and COV forwarders.
	state.cancel()

	// Remove scan jobs from the scheduler heap immediately for heap cleanliness.
	dev, devOK := e.registry.Device(path)
	if devOK {
		e.mu.RLock()
		ns := e.networkStates[dev.NetworkPath]
		e.mu.RUnlock()
		if ns != nil {
			ns.scheduler.removeDevice(path)
		}
	}

	// Wait for COV forwarder goroutines to exit.
	state.wg.Wait()
}

func (e *Engine) restartDevicePoller(devicePath string) error {
	dev, ok := e.registry.Device(devicePath)
	if !ok {
		return fmt.Errorf("engine: device %q not found", devicePath)
	}
	e.stopDevicePoller(devicePath)
	e.mu.RLock()
	ns := e.networkStates[dev.NetworkPath]
	e.mu.RUnlock()
	if ns == nil {
		return nil
	}
	return e.startDevicePoller(dev, ns.driver)
}

func (e *Engine) removeDeviceInner(path string) error {
	dev, ok := e.registry.Device(path)
	if !ok {
		return fmt.Errorf("engine: device %q not found", path)
	}
	e.stopDevicePoller(path)
	e.mu.RLock()
	ns := e.networkStates[dev.NetworkPath]
	e.mu.RUnlock()
	if ns != nil {
		_ = ns.driver.RemoveDevice(path)
	}
	e.registry.RemoveDevice(path)
	return nil
}

func (e *Engine) startSheetExecutor(ctx context.Context, s *dataflow.Sheet) error {
	sc := dataflow.StartContext{
		Bus:    e.bus,
		Writer: e,
		CurrentValue: func(path string) (any, bool) {
			pt, ok := e.registry.Point(path)
			if !ok || pt.Current.Raw == nil {
				return nil, false
			}
			return pt.Current.Raw, true
		},
		Registrar: e,
		SheetID:   s.ID,
	}
	exec := dataflow.NewExecutor(s.Graph, sc)
	if e.slotPusher != nil {
		sheetID := s.ID
		pusher := e.slotPusher
		exec.SetOnWave(func(slots map[string]map[string]any) {
			pusher(sheetID, slots)
		})
	}
	if err := exec.Start(ctx); err != nil {
		return fmt.Errorf("engine: start sheet %q executor: %w", s.ID, err)
	}
	e.sheetMu.Lock()
	e.executors[s.ID] = exec
	e.sheetMu.Unlock()
	return nil
}

// newDriver is a method (not a free function) so the virtual driver can be
// wired to the engine's store for priority-override persistence — see
// SetStore and virtual.PersistenceStore.
func (e *Engine) newDriver(proto string) (protocol.Driver, error) {
	switch proto {
	case "bacnet-ip":
		return bacnet.NewDriver(), nil
	case "virtual":
		// e.store is a *store.Store; pass it through a nil interface unless
		// it's actually set, since a typed-nil *store.Store inside the
		// PersistenceStore interface would be non-nil and panic on use.
		var persist virtual.PersistenceStore
		if e.store != nil {
			persist = e.store
		}
		return virtual.NewDriver(persist), nil
	case "http":
		return httpsvc.NewDriver(), nil
	default:
		return nil, fmt.Errorf("engine: unknown protocol %q", proto)
	}
}
