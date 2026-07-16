package bacnet

import (
	"bas-supervisor/internal/model"
	"bas-supervisor/internal/protocol"
	"bas-supervisor/internal/safeguard"
	"context"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Compile-time interface checks.
var _ protocol.Driver = (*Driver)(nil)
var _ protocol.Discoverer = (*Driver)(nil)
var _ protocol.ObjectBrowser = (*Driver)(nil)
var _ protocol.PriorityController = (*Driver)(nil)

// maxConcurrentRequestsPerDevice bounds how many requests may be in flight
// to a single device at once. Many field controllers (VAVs, etc.) can only
// queue a handful of requests; without this, a device with multiple
// scan-rate groups ticking at once (or a poll racing a manual write) can
// fire several concurrent requests at a controller that can only handle one.
const maxConcurrentRequestsPerDevice = 4

// bacnetDev holds runtime addressing for one registered device.
type bacnetDev struct {
	addr     *net.UDPAddr
	instance uint32
	maxAPDU  uint32        // from I-Am or fetched on AddDevice; 0 = unknown → conservative fallback
	dnet     uint16        // non-zero: device is on a non-IP BACnet network behind a router
	dadr     []byte        // device MAC address on that network (empty = no routing)
	sem      chan struct{} // bounds concurrent in-flight requests to this device
}

// route returns a Routing for use in client requests, or nil if no routing is needed.
func (bd *bacnetDev) route() *Routing {
	if len(bd.dadr) == 0 {
		return nil
	}
	return &Routing{DNET: bd.dnet, DADR: bd.dadr}
}

// acquire blocks until a request slot for this device is free, or ctx is
// done. On a nil error, the caller must call release exactly once.
func (bd *bacnetDev) acquire(ctx context.Context) error {
	select {
	case bd.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (bd *bacnetDev) release() { <-bd.sem }

// defaultCOVLifetime is the COV subscription duration in seconds sent to
// devices. Configurable via network prop "cov_lifetime". The renewal loop
// fires at 80 % of this value so subscriptions never actually expire.
const defaultCOVLifetime = uint32(3600)

// Driver is a BACnet/IP implementation of protocol.Driver.
// One Driver instance manages an entire BACnet/IP network — all devices
// on that network communicate through a single shared UDP socket.
type Driver struct {
	client     *Client
	covLifetime uint32 // seconds; set in Connect from network props

	mu   sync.RWMutex
	devs map[string]*bacnetDev // devicePath → addressing

	subMu sync.Mutex
	subs  map[string]*subscription // pointPath → subscription

	nextPID uint32 // atomic, process ID counter for COV subscriptions

	fdBBMD   *net.UDPAddr
	fdTTL    uint16
	fdCancel context.CancelFunc
}

type subscription struct {
	processID uint32
	addr      *net.UDPAddr
	cancel    context.CancelFunc
	done      chan struct{} // closed when renewLoop exits
}

// NewDriver returns an uninitialised Driver. Call Connect before any other method.
func NewDriver() *Driver {
	return &Driver{
		covLifetime: defaultCOVLifetime,
		devs:        make(map[string]*bacnetDev),
		subs:        make(map[string]*subscription),
	}
}

// Connect binds the UDP socket for this network.
// Props: "port" (int, default 47808), "bbmd" (string "host:port"), "fd_ttl" (int seconds, default 60),
// "cov_lifetime" (int seconds, default 3600).
func (d *Driver) Connect(ctx context.Context, network *model.Network) error {
	port := DefaultPort
	if p, err := anyToUint32(network.Props["port"]); err == nil && p > 0 {
		port = int(p)
	}
	if lt, err := anyToUint32(network.Props["cov_lifetime"]); err == nil && lt > 0 {
		d.covLifetime = lt
	}

	client, err := NewClient(port)
	if err != nil {
		return fmt.Errorf("bacnet: bind port %d: %w", port, err)
	}
	d.client = client

	if bbmdStr, ok := network.Props["bbmd"].(string); ok && bbmdStr != "" {
		ttl := uint16(60)
		if t, err := anyToUint32(network.Props["fd_ttl"]); err == nil && t > 0 {
			ttl = uint16(t)
		}
		bbmdAddr, err := net.ResolveUDPAddr("udp4", bbmdStr)
		if err != nil {
			client.Close()
			return fmt.Errorf("bacnet: resolve bbmd %q: %w", bbmdStr, err)
		}
		if err := client.RegisterWithBBMD(ctx, bbmdAddr, ttl); err != nil {
			client.Close()
			return fmt.Errorf("bacnet: foreign device registration: %w", err)
		}
		fdCtx, cancel := context.WithCancel(ctx)
		d.fdBBMD = bbmdAddr
		d.fdTTL = ttl
		d.fdCancel = cancel
		safeguard.Go("bacnet.renewFDRegistration", func() { d.renewFDRegistration(fdCtx) })
	}

	return nil
}

// Close cancels all subscriptions and releases the UDP socket.
func (d *Driver) Close() error {
	if d.fdCancel != nil {
		d.fdCancel()
	}
	d.subMu.Lock()
	for _, sub := range d.subs {
		sub.cancel()
	}
	d.subMu.Unlock()
	if d.client != nil {
		return d.client.Close()
	}
	return nil
}

// AddDevice registers a device so the driver can route requests to it.
// Props: "host" (string, required), "port" (int, default 47808), "device_instance" (int/uint32),
// "bacnet_network" (int, optional), "bacnet_mac" (hex string, optional — for routed sub-networks).
func (d *Driver) AddDevice(dev *model.Device) error {
	hostStr, _ := dev.Props["host"].(string)
	if hostStr == "" {
		return fmt.Errorf("bacnet: device %q missing 'host' prop", dev.Path)
	}
	devPort := DefaultPort
	if p, err := anyToUint32(dev.Props["port"]); err == nil && p > 0 {
		devPort = int(p)
	}
	addr, err := net.ResolveUDPAddr("udp4", fmt.Sprintf("%s:%d", hostStr, devPort))
	if err != nil {
		return fmt.Errorf("bacnet: resolve device addr for %q: %w", dev.Path, err)
	}
	instance, _ := anyToUint32(dev.Props["device_instance"])
	maxAPDU, _ := anyToUint32(dev.Props["max_apdu"])
	dnet, dadr := extractRouting(dev.Props)

	bdev := &bacnetDev{
		addr:     addr,
		instance: instance,
		maxAPDU:  maxAPDU,
		dnet:     dnet,
		dadr:     dadr,
		sem:      make(chan struct{}, maxConcurrentRequestsPerDevice),
	}
	d.mu.Lock()
	d.devs[dev.Path] = bdev
	d.mu.Unlock()

	// For manually-added devices (max_apdu not in props), query it from the
	// device. Attempt a synchronous short-timeout fetch first so the first
	// poll uses the real APDU size; fall back to a background retry if that
	// fails (e.g. device is temporarily unreachable at add time).
	if maxAPDU == 0 && d.client != nil {
		syncCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		d.fetchMaxAPDUCtx(syncCtx, bdev)
		cancel()
		if atomic.LoadUint32(&bdev.maxAPDU) == 0 {
			safeguard.Go("bacnet.fetchMaxAPDU", func() { d.fetchMaxAPDU(bdev) })
		}
	}
	return nil
}

// RemoveDevice deregisters a device.
func (d *Driver) RemoveDevice(devicePath string) error {
	d.mu.Lock()
	delete(d.devs, devicePath)
	d.mu.Unlock()
	return nil
}

// ReadPoints reads multiple points in one or more RPM requests (chunked by MaxAPDU).
// All points must belong to the same device; routing uses points[0].DevicePath.
func (d *Driver) ReadPoints(ctx context.Context, points []*model.Point) ([]model.Value, error) {
	if len(points) == 0 {
		return nil, nil
	}
	d.mu.RLock()
	dev := d.devs[points[0].DevicePath]
	d.mu.RUnlock()
	if dev == nil {
		return nil, fmt.Errorf("bacnet: device %q not registered", points[0].DevicePath)
	}
	return d.readPointsRPM(ctx, dev, points)
}

// WritePoint writes a value to a single point.
func (d *Driver) WritePoint(ctx context.Context, p *model.Point, v model.Value) error {
	d.mu.RLock()
	dev := d.devs[p.DevicePath]
	d.mu.RUnlock()
	if dev == nil {
		return fmt.Errorf("bacnet: device %q not registered", p.DevicePath)
	}
	return d.writeProperty(ctx, dev, p, v)
}

// Subscribe registers a COV subscription for a point.
func (d *Driver) Subscribe(ctx context.Context, p *model.Point, ch chan<- model.Value) error {
	d.mu.RLock()
	dev := d.devs[p.DevicePath]
	d.mu.RUnlock()
	if dev == nil {
		return fmt.Errorf("bacnet: device %q not registered", p.DevicePath)
	}

	obj, _, err := pointAddress(p)
	if err != nil {
		return err
	}

	processID := atomic.AddUint32(&d.nextPID, 1)
	lifetime := d.covLifetime

	d.client.RegisterCOVHandler(processID, func(notif COVNotification) {
		for _, val := range notif.Values {
			if val.Property == PropPresentValue {
				if v, err := decodeValue(val.Value); err == nil {
					select {
					case ch <- v:
					default:
					}
				}
				break
			}
		}
	})

	if err := d.client.SubscribeCOV(ctx, dev.addr, processID, obj, false, false, lifetime, dev.route()); err != nil {
		d.client.UnregisterCOVHandler(processID)
		return err
	}

	subCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	d.subMu.Lock()
	if old, ok := d.subs[p.Path]; ok {
		old.cancel()
		// Don't wait for the old renewLoop here; it will unsubscribe itself on ctx.Done.
	}
	d.subs[p.Path] = &subscription{processID: processID, addr: dev.addr, cancel: cancel, done: done}
	d.subMu.Unlock()

	safeguard.Go("bacnet.renewLoop", func() { d.renewLoop(subCtx, dev.addr, processID, obj, lifetime, dev.route(), done) })
	return nil
}

// Unsubscribe cancels an active COV subscription and waits for the renewal
// goroutine to exit (up to 5 s) so state is fully cleaned up before the
// caller proceeds.
func (d *Driver) Unsubscribe(ctx context.Context, p *model.Point) error {
	d.subMu.Lock()
	sub, ok := d.subs[p.Path]
	if ok {
		delete(d.subs, p.Path)
	}
	d.subMu.Unlock()
	if ok {
		sub.cancel()
		select {
		case <-sub.done:
		case <-time.After(5 * time.Second):
			log.Printf("bacnet: Unsubscribe %q: renewLoop did not exit within 5 s", p.Path)
		}
	}
	return nil
}

// Discover sends a Who-Is and returns responding devices. Implements protocol.Discoverer.
func (d *Driver) Discover(ctx context.Context) ([]*model.Device, error) {
	iams, err := d.client.DiscoverDevices(ctx, 3*time.Second)
	if err != nil {
		return nil, err
	}
	devices := make([]*model.Device, 0, len(iams))
	for _, iam := range iams {
		if iam.Addr == nil {
			continue
		}
		devices = append(devices, &model.Device{
			Node: model.Node{
				Name: fmt.Sprintf("Device-%d", iam.DeviceID.Instance),
				Props: map[string]any{
					"host":            iam.Addr.IP.String(),
					"port":            iam.Addr.Port,
					"device_instance": iam.DeviceID.Instance,
					"vendor_id":       iam.VendorID,
					"max_apdu":        iam.MaxAPDU,
				},
			},
		})
	}
	return devices, nil
}

// BrowseObjects reads the object list from a device and enriches each entry with
// its ObjectName and PresentValue via a batched ReadPropertyMultiple call.
// Implements protocol.ObjectBrowser.
func (d *Driver) BrowseObjects(ctx context.Context, devicePath string) ([]protocol.DiscoveredObject, error) {
	d.mu.RLock()
	dev := d.devs[devicePath]
	d.mu.RUnlock()
	if dev == nil {
		return nil, fmt.Errorf("bacnet: device %q not registered", devicePath)
	}

	objectIDs, err := d.client.ReadObjectList(ctx, dev.addr, dev.instance, dev.route())
	if err != nil {
		return nil, err
	}

	result := make([]protocol.DiscoveredObject, len(objectIDs))
	idToIdx := make(map[ObjectID]int, len(objectIDs))
	for i, o := range objectIDs {
		result[i] = protocol.DiscoveredObject{Type: uint16(o.Type), Instance: o.Instance}
		idToIdx[o] = i
	}

	// Build RPM list: ObjectName for all objects, PresentValue for non-Device objects.
	rpmObjs := make([]RPMObject, 0, len(objectIDs))
	for _, o := range objectIDs {
		props := []PropertyID{PropObjectName}
		if o.Type != Device {
			props = append(props, PropPresentValue)
		}
		rpmObjs = append(rpmObjs, RPMObject{ObjectID: o, Properties: props})
	}

	chunkSize := rpmChunkSize(atomic.LoadUint32(&dev.maxAPDU))
	for i := 0; i < len(rpmObjs); i += chunkSize {
		end := i + chunkSize
		if end > len(rpmObjs) {
			end = len(rpmObjs)
		}
		rpmResults, err := d.client.ReadPropertyMultiple(ctx, dev.addr, rpmObjs[i:end], dev.route())
		if err != nil {
			continue // best-effort; names/values are optional metadata
		}
		for _, r := range rpmResults {
			idx, ok := idToIdx[r.ObjectID]
			if !ok {
				continue
			}
			for _, prop := range r.Properties {
				if prop.Error != nil || len(prop.Value) == 0 {
					continue
				}
				v, err := decodeValue(prop.Value)
				if err != nil {
					continue
				}
				switch prop.PropertyID {
				case PropObjectName:
					if s, ok := v.Raw.(string); ok {
						result[idx].Name = s
					}
				case PropPresentValue:
					result[idx].Value = v.Raw
				}
			}
		}
	}

	return result, nil
}

// FetchObjectName reads the ObjectName property for a single BACnet point and
// returns it as a string. Returns ("", nil) if the value is not a string type.
// Useful for populating a point's display name on add without a full browse.
func (d *Driver) FetchObjectName(ctx context.Context, p *model.Point) (string, error) {
	d.mu.RLock()
	dev := d.devs[p.DevicePath]
	d.mu.RUnlock()
	if dev == nil {
		return "", fmt.Errorf("bacnet: device %q not registered", p.DevicePath)
	}
	obj, _, err := pointAddress(p)
	if err != nil {
		return "", err
	}
	result, err := d.client.ReadProperty(ctx, dev.addr, obj, PropObjectName, -1, dev.route())
	if err != nil {
		return "", err
	}
	v, err := decodeValue(result.Value)
	if err != nil {
		return "", err
	}
	if s, ok := v.Raw.(string); ok {
		return s, nil
	}
	return "", nil
}

// ---- Internal ----

// fetchMaxAPDU queries PropMaxAPDULength from the device with a 5 s timeout.
// Called in a background goroutine from AddDevice as a fallback when the
// synchronous attempt fails.
func (d *Driver) fetchMaxAPDU(bdev *bacnetDev) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	d.fetchMaxAPDUCtx(ctx, bdev)
}

// fetchMaxAPDUCtx reads PropMaxAPDULength from the device object and stores
// the result atomically in bdev.maxAPDU. No-op on error; the conservative
// 480-byte fallback in rpmChunkSize handles the unknown case.
func (d *Driver) fetchMaxAPDUCtx(ctx context.Context, bdev *bacnetDev) {
	obj := ObjectID{Type: Device, Instance: bdev.instance}
	result, err := d.client.ReadProperty(ctx, bdev.addr, obj, PropMaxAPDULength, -1, bdev.route())
	if err != nil {
		return
	}
	v, err := decodeValue(result.Value)
	if err != nil {
		return
	}
	var n uint32
	switch val := v.Raw.(type) {
	case uint32:
		n = val
	case float64:
		n = uint32(val)
	}
	if n > 0 {
		atomic.StoreUint32(&bdev.maxAPDU, n)
	}
}

// extractRouting parses optional BACnet network-layer routing props from a device's prop map.
// "bacnet_network": destination network number (uint16).
// "bacnet_mac": destination MAC address on that network as a hex string (e.g. "03" for MS/TP node 3).
func extractRouting(props map[string]any) (dnet uint16, dadr []byte) {
	if n, err := anyToUint32(props["bacnet_network"]); err == nil && n > 0 {
		dnet = uint16(n)
	}
	switch v := props["bacnet_mac"].(type) {
	case []byte:
		dadr = v
	case string:
		if v != "" {
			s := strings.ReplaceAll(strings.ReplaceAll(v, ":", ""), "-", "")
			if b, err := hex.DecodeString(s); err == nil {
				dadr = b
			}
		}
	}
	return
}

func (d *Driver) renewFDRegistration(ctx context.Context) {
	interval := time.Duration(float64(d.fdTTL)*0.8) * time.Second
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			safeguard.Try("bacnet.renewFDRegistration.tick", func() {
				_ = d.client.RegisterWithBBMD(ctx, d.fdBBMD, d.fdTTL)
			})
		case <-ctx.Done():
			return
		}
	}
}

// renewLoop periodically re-sends the COV subscription request so it never
// expires. On consecutive renewal failures it backs off exponentially (capped
// at 1 minute) and logs a warning after 3 consecutive failures. On success
// after backoff it resets to the normal 80 %-of-lifetime interval. done is
// closed when the loop exits, allowing Unsubscribe to synchronise.
func (d *Driver) renewLoop(ctx context.Context, addr *net.UDPAddr, processID uint32, obj ObjectID, lifetime uint32, route *Routing, done chan struct{}) {
	defer close(done)

	baseInterval := time.Duration(float64(lifetime)*0.8) * time.Second
	current := baseInterval
	consecutive := 0

	timer := time.NewTimer(current)
	defer timer.Stop()

	for {
		select {
		case <-timer.C:
			safeguard.Try("bacnet.renewLoop.tick", func() {
				if err := d.client.SubscribeCOV(ctx, addr, processID, obj, false, false, lifetime, route); err != nil {
					consecutive++
					if consecutive == 3 {
						log.Printf("bacnet: COV subscription (pid=%d) lost after 3 consecutive renewal failures: %v", processID, err)
					}
					current *= 2
					if current > time.Minute {
						current = time.Minute
					}
				} else {
					if consecutive >= 3 {
						log.Printf("bacnet: COV subscription (pid=%d) renewed successfully", processID)
					}
					consecutive = 0
					current = baseInterval
				}
			})
			timer.Reset(current)
		case <-ctx.Done():
			_ = d.client.SubscribeCOV(context.Background(), addr, processID, obj, true, false, 0, route)
			d.client.UnregisterCOVHandler(processID)
			return
		}
	}
}

func (d *Driver) readPointsRPM(ctx context.Context, dev *bacnetDev, points []*model.Point) ([]model.Value, error) {
	objects, pointIndex, err := buildRPMRequest(points)
	if err != nil || len(objects) == 0 {
		return d.readPointsSerial(ctx, dev, points)
	}

	chunkSize := rpmChunkSize(atomic.LoadUint32(&dev.maxAPDU))
	allResults := make([]RPMResult, 0, len(objects))
	for i := 0; i < len(objects); i += chunkSize {
		end := i + chunkSize
		if end > len(objects) {
			end = len(objects)
		}
		if err := dev.acquire(ctx); err != nil {
			return d.readPointsSerial(ctx, dev, points)
		}
		chunk, err := d.client.ReadPropertyMultiple(ctx, dev.addr, objects[i:end], dev.route())
		dev.release()
		if err != nil {
			return d.readPointsSerial(ctx, dev, points)
		}
		allResults = append(allResults, chunk...)
	}
	return mapRPMResults(points, pointIndex, allResults), nil
}

func (d *Driver) readPointsSerial(ctx context.Context, dev *bacnetDev, points []*model.Point) ([]model.Value, error) {
	values := make([]model.Value, len(points))
	for i, p := range points {
		obj, prop, err := pointAddress(p)
		if err != nil {
			values[i] = model.FaultValue()
			continue
		}
		if err := dev.acquire(ctx); err != nil {
			values[i] = model.FaultValue()
			continue
		}
		result, err := d.client.ReadProperty(ctx, dev.addr, obj, prop, -1, dev.route())
		dev.release()
		if err != nil {
			values[i] = model.FaultValue()
			continue
		}
		v, err := decodeValue(result.Value)
		if err != nil {
			values[i] = model.FaultValue()
		} else {
			values[i] = v
		}
	}
	return values, nil
}

func (d *Driver) writeProperty(ctx context.Context, dev *bacnetDev, p *model.Point, v model.Value) error {
	obj, prop, err := pointAddress(p)
	if err != nil {
		return err
	}
	encoded, err := encodeValue(v)
	if err != nil {
		return err
	}
	priority := writePriority(p)
	if err := dev.acquire(ctx); err != nil {
		return err
	}
	defer dev.release()
	return d.client.WriteProperty(ctx, dev.addr, obj, prop, encoded, priority, dev.route())
}

// ---- Point address helpers ----

// pointAddress extracts the BACnet ObjectID and PropertyID from point.Props.
// Expected keys: "object_type" (int), "object_instance" (int), optional "property_id" (int).
func pointAddress(p *model.Point) (ObjectID, PropertyID, error) {
	if p.Props == nil {
		return ObjectID{}, 0, fmt.Errorf("bacnet: point %q has no props", p.Path)
	}
	ot, err := propsUint32(p, "object_type")
	if err != nil {
		return ObjectID{}, 0, err
	}
	inst, err := propsUint32(p, "object_instance")
	if err != nil {
		return ObjectID{}, 0, err
	}
	prop := PropPresentValue
	if raw, ok := p.Props["property_id"]; ok {
		if pv, err := anyToUint32(raw); err == nil {
			prop = PropertyID(pv)
		}
	}
	return ObjectID{Type: ObjectType(ot), Instance: inst}, prop, nil
}

func propsUint32(p *model.Point, key string) (uint32, error) {
	raw, ok := p.Props[key]
	if !ok {
		return 0, fmt.Errorf("bacnet: point %q missing props key %q", p.Path, key)
	}
	v, err := anyToUint32(raw)
	if err != nil {
		return 0, fmt.Errorf("bacnet: point %q props key %q: %w", p.Path, key, err)
	}
	return v, nil
}

func anyToUint32(v any) (uint32, error) {
	switch val := v.(type) {
	case int:
		return uint32(val), nil
	case int64:
		return uint32(val), nil
	case uint32:
		return val, nil
	case float64:
		return uint32(val), nil
	default:
		return 0, fmt.Errorf("cannot convert %T to uint32", v)
	}
}

func writePriority(p *model.Point) uint8 {
	if raw, ok := p.Props["priority"]; ok {
		if v, err := anyToUint32(raw); err == nil {
			return uint8(v)
		}
	}
	return 0
}

// ---- RPM helpers ----

// rpmChunkSize returns how many RPM objects to batch per request given the device's MaxAPDU.
// Each object property response is estimated at ~12 bytes: object ID (5) + property specifier
// (3) + value tag header + data (4). This is intentionally conservative — complex or string
// values are larger — so we err on the side of smaller chunks to avoid over-filling the
// response buffer and triggering truncation or segmentation.
// When maxAPDU is 0 (unknown), a conservative 480-byte default is used.
func rpmChunkSize(maxAPDU uint32) int {
	if maxAPDU == 0 {
		maxAPDU = 480
	}
	n := (int(maxAPDU) - 30) / 12
	if n < 1 {
		return 1
	}
	if n > 100 {
		return 100
	}
	return n
}

type pointKey struct {
	obj  ObjectID
	prop PropertyID
}

func buildRPMRequest(points []*model.Point) ([]RPMObject, map[int]pointKey, error) {
	objIndex := make(map[ObjectID]int)
	objects := make([]RPMObject, 0)
	pointIndex := make(map[int]pointKey)

	for i, p := range points {
		obj, prop, err := pointAddress(p)
		if err != nil {
			continue
		}
		pointIndex[i] = pointKey{obj, prop}

		idx, found := objIndex[obj]
		if !found {
			idx = len(objects)
			objIndex[obj] = idx
			objects = append(objects, RPMObject{ObjectID: obj})
		}
		// Status_Flags is requested alongside every object's value property so
		// override status can be reported without a separate round trip.
		for _, want := range [2]PropertyID{prop, PropStatusFlags} {
			alreadyAdded := false
			for _, existing := range objects[idx].Properties {
				if existing == want {
					alreadyAdded = true
					break
				}
			}
			if !alreadyAdded {
				objects[idx].Properties = append(objects[idx].Properties, want)
			}
		}
	}
	return objects, pointIndex, nil
}

func mapRPMResults(points []*model.Point, pointIndex map[int]pointKey, results []RPMResult) []model.Value {
	type lookup struct {
		value []byte
		err   *BACnetError
	}
	valueMap := make(map[pointKey]lookup)
	for _, r := range results {
		for _, prop := range r.Properties {
			k := pointKey{r.ObjectID, prop.PropertyID}
			valueMap[k] = lookup{value: prop.Value, err: prop.Error}
		}
	}
	values := make([]model.Value, len(points))
	for i := range points {
		k, ok := pointIndex[i]
		if !ok {
			values[i] = model.FaultValue()
			continue
		}
		l, ok := valueMap[k]
		if !ok || l.err != nil {
			values[i] = model.FaultValue()
			continue
		}
		v, err := decodeValue(l.value)
		if err != nil {
			values[i] = model.FaultValue()
			continue
		}
		if sf, ok := valueMap[pointKey{k.obj, PropStatusFlags}]; ok && sf.err == nil && decodeStatusOverridden(sf.value) {
			v.Status |= model.StatusOverride
		}
		values[i] = v
	}
	return values
}

// decodeStatusOverridden reports whether the BACnetStatusFlags bit string raw
// (tag header + data) has the OVERRIDDEN bit (index 2, MSB-first) set.
func decodeStatusOverridden(raw []byte) bool {
	t, err := DecodeTag(raw)
	if err != nil || t.Number != TagBitStr || t.Length < 2 {
		return false
	}
	data := raw[t.HeaderLen : t.HeaderLen+t.Length]
	// data[0] = count of unused bits in the last octet; data[1] = the octet
	// holding IN_ALARM(bit0,0x80) FAULT(bit1,0x40) OVERRIDDEN(bit2,0x20) OUT_OF_SERVICE(bit3,0x10).
	return data[1]&0x20 != 0
}

// ---- Value encode/decode ----

func decodeValue(raw []byte) (model.Value, error) {
	if len(raw) == 0 {
		return model.FaultValue(), fmt.Errorf("bacnet: empty value bytes")
	}
	t, err := DecodeTag(raw)
	if err != nil {
		return model.FaultValue(), err
	}
	if !t.IsContext && t.Number == TagBoolean {
		return model.NewValue(t.RawLVT != 0), nil
	}
	if t.IsOpen || t.IsClose || t.Length < 0 {
		return model.FaultValue(), fmt.Errorf("bacnet: unexpected tag type in value")
	}
	end := t.HeaderLen + t.Length
	if len(raw) < end {
		return model.FaultValue(), fmt.Errorf("bacnet: value bytes truncated")
	}
	data := raw[t.HeaderLen:end]
	switch t.Number {
	case TagReal:
		if len(data) < 4 {
			return model.FaultValue(), fmt.Errorf("bacnet: real too short")
		}
		return model.NewValue(float64(DecodeReal(data))), nil
	case TagDouble:
		if len(data) < 8 {
			return model.FaultValue(), fmt.Errorf("bacnet: double too short")
		}
		return model.NewValue(DecodeDouble(data)), nil
	case TagUnsigned:
		return model.NewValue(DecodeUint(data)), nil
	case TagSigned:
		return model.NewValue(int32(DecodeUint(data))), nil
	case TagEnum:
		return model.NewValue(DecodeUint(data)), nil
	case TagCharStr:
		return model.NewValue(DecodeCharString(data)), nil
	case TagNull:
		return model.NewValue(nil), nil
	default:
		return model.NewValue(raw), nil
	}
}

// ---- Priority array ----

// parsePriorityArray decodes 16 sequential BACnetPriorityValue elements from raw
// ReadProperty(PropPriorityArray) value bytes. Each element is either an application
// Null tag (inactive slot) or an application-tagged typed value (active slot).
func parsePriorityArray(data []byte) []protocol.PrioritySlot {
	slots := make([]protocol.PrioritySlot, 16)
	pos := 0
	for i := 0; i < 16 && pos < len(data); i++ {
		slots[i].Priority = uint8(i + 1)
		tagStart := pos
		t, _, n, err := ReadTagValue(data[pos:])
		if err != nil {
			break
		}
		pos += n
		if t.IsContext || t.IsOpen || t.IsClose || t.Number == TagNull {
			continue // inactive slot
		}
		v, err := decodeValue(data[tagStart:pos])
		if err == nil {
			slots[i].Active = true
			slots[i].Value = v.Raw
		}
	}
	return slots
}

// ReadPriorityArray reads the 16-slot priority array and relinquish default for a
// commandable BACnet point. Implements protocol.PriorityController.
func (d *Driver) ReadPriorityArray(ctx context.Context, pt *model.Point) (*protocol.PriorityArrayResult, error) {
	d.mu.RLock()
	dev := d.devs[pt.DevicePath]
	d.mu.RUnlock()
	if dev == nil {
		return nil, fmt.Errorf("bacnet: device %q not registered", pt.DevicePath)
	}
	obj, _, err := pointAddress(pt)
	if err != nil {
		return nil, err
	}

	rpResult, err := d.client.ReadProperty(ctx, dev.addr, obj, PropPriorityArray, -1, dev.route())
	if err != nil {
		return nil, fmt.Errorf("bacnet: read priority array: %w", err)
	}
	slots := parsePriorityArray(rpResult.Value)

	result := &protocol.PriorityArrayResult{Slots: slots}
	// Relinquish default is best-effort; failure is non-fatal.
	if rdResult, err := d.client.ReadProperty(ctx, dev.addr, obj, PropRelinquishDefault, -1, dev.route()); err == nil {
		if v, err2 := decodeValue(rdResult.Value); err2 == nil {
			result.RelinquishDefault = v.Raw
		}
	}
	return result, nil
}

// WritePointAtPriority writes a value at a specific BACnet priority level (1–16).
// Implements protocol.PriorityController.
func (d *Driver) WritePointAtPriority(ctx context.Context, pt *model.Point, v model.Value, priority uint8) error {
	d.mu.RLock()
	dev := d.devs[pt.DevicePath]
	d.mu.RUnlock()
	if dev == nil {
		return fmt.Errorf("bacnet: device %q not registered", pt.DevicePath)
	}
	obj, prop, err := pointAddress(pt)
	if err != nil {
		return err
	}
	encoded, err := encodeValue(v)
	if err != nil {
		return err
	}
	return d.client.WriteProperty(ctx, dev.addr, obj, prop, encoded, priority, dev.route())
}

// ReleasePoint writes NULL at the given priority, relinquishing that level's override.
// Implements protocol.PriorityController.
func (d *Driver) ReleasePoint(ctx context.Context, pt *model.Point, priority uint8) error {
	d.mu.RLock()
	dev := d.devs[pt.DevicePath]
	d.mu.RUnlock()
	if dev == nil {
		return fmt.Errorf("bacnet: device %q not registered", pt.DevicePath)
	}
	obj, prop, err := pointAddress(pt)
	if err != nil {
		return err
	}
	return d.client.WriteProperty(ctx, dev.addr, obj, prop, AppendNull(nil), priority, dev.route())
}

func encodeValue(v model.Value) ([]byte, error) {
	if v.Raw == nil {
		return AppendNull(nil), nil
	}
	switch val := v.Raw.(type) {
	case float32:
		return AppendReal(nil, val), nil
	case float64:
		return AppendReal(nil, float32(val)), nil
	case bool:
		return AppendBool(nil, val), nil
	case uint32:
		return AppendUint(nil, val), nil
	case int:
		return AppendUint(nil, uint32(val)), nil
	case int32:
		return AppendUint(nil, uint32(val)), nil
	case string:
		return AppendCharString(nil, val), nil
	default:
		return nil, fmt.Errorf("bacnet: cannot encode %T", v.Raw)
	}
}
