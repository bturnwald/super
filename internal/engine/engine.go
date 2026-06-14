package engine

import (
	"bas-supervisor/internal/bus"
	"bas-supervisor/internal/dataflow"
	"bas-supervisor/internal/model"
	"bas-supervisor/internal/protocol"
	"bas-supervisor/internal/protocol/bacnet"
	"bas-supervisor/internal/protocol/virtual"
	"context"
	"fmt"
	"sync"

	_ "bas-supervisor/internal/dataflow/nodes"
)

// networkState holds the live driver for one connected network.
type networkState struct {
	driver protocol.Driver
}

// deviceState holds the running poller for one device.
type deviceState struct {
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// Engine is the top-level supervisor orchestrator.
type Engine struct {
	bus      *bus.Bus
	registry *Registry
	project  *Project

	mu             sync.RWMutex
	networkStates  map[string]*networkState
	deviceStates   map[string]*deviceState

	sheetMu   sync.RWMutex
	sheets    map[string]*dataflow.Sheet
	executors map[string]*dataflow.Executor

	slotPusher func(sheetID string, slots map[string]map[string]any)

	ctx    context.Context
	cancel context.CancelFunc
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
	states := make([]*deviceState, 0, len(e.deviceStates))
	for _, s := range e.deviceStates {
		states = append(states, s)
	}
	e.deviceStates = make(map[string]*deviceState)
	nets := make([]*networkState, 0, len(e.networkStates))
	for _, ns := range e.networkStates {
		nets = append(nets, ns)
	}
	e.networkStates = make(map[string]*networkState)
	e.mu.Unlock()

	for _, s := range states {
		s.wg.Wait()
	}
	for _, ns := range nets {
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

	// Close the old driver.
	e.mu.Lock()
	old := e.networkStates[n.Path]
	delete(e.networkStates, n.Path)
	e.mu.Unlock()
	if old != nil {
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
	// Stop device pollers (waits for each goroutine to exit).
	e.mu.Lock()
	paths := make([]string, 0, len(e.deviceStates))
	for path := range e.deviceStates {
		paths = append(paths, path)
	}
	e.mu.Unlock()
	for _, path := range paths {
		e.stopDevicePoller(path)
	}

	// Close all network drivers.
	e.mu.Lock()
	for _, ns := range e.networkStates {
		_ = ns.driver.Close()
	}
	e.networkStates = make(map[string]*networkState)
	e.mu.Unlock()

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
	driver, err := newDriver(n.Protocol)
	if err != nil {
		return err
	}
	if err := driver.Connect(ctx, n); err != nil {
		return err
	}
	e.mu.Lock()
	e.networkStates[n.Path] = &networkState{driver: driver}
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
	devCtx, cancel := context.WithCancel(e.ctx)
	state := &deviceState{cancel: cancel}
	state.wg.Add(1)
	go func() {
		defer state.wg.Done()
		newDevicePoller(driver, dev.Path, points, e.bus).run(devCtx)
	}()
	e.mu.Lock()
	e.deviceStates[dev.Path] = state
	e.mu.Unlock()
	return nil
}

func (e *Engine) stopDevicePoller(path string) *deviceState {
	e.mu.Lock()
	state, ok := e.deviceStates[path]
	if ok {
		delete(e.deviceStates, path)
	}
	e.mu.Unlock()
	if !ok {
		return nil
	}
	state.cancel()
	state.wg.Wait()
	return state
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
		return nil // engine not started or network removed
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

func newDriver(proto string) (protocol.Driver, error) {
	switch proto {
	case "bacnet-ip":
		return bacnet.NewDriver(), nil
	case "virtual":
		return virtual.NewDriver(), nil
	default:
		return nil, fmt.Errorf("engine: unknown protocol %q", proto)
	}
}
