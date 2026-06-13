package protocol

import (
	"bas-supervisor/internal/model"
	"context"
)

// DiscoveredObject is returned by ObjectBrowser.
type DiscoveredObject struct {
	Type     uint16 `json:"type"`
	Instance uint32 `json:"instance"`
	Name     string `json:"name,omitempty"`
	Value    any    `json:"value,omitempty"`
}

// PrioritySlot represents one slot in a BACnet priority array (ASHRAE 135 §12.4).
// Priority 1 is the highest; 16 is the lowest. A nil/inactive slot means no override
// at that level — the next lower priority or the relinquish default takes effect.
type PrioritySlot struct {
	Priority uint8 `json:"priority"` // 1 (highest) to 16 (lowest)
	Active   bool  `json:"active"`
	Value    any   `json:"value,omitempty"`
}

// PriorityArrayResult holds all 16 priority slots and the relinquish default value.
type PriorityArrayResult struct {
	Slots             []PrioritySlot `json:"slots"`
	RelinquishDefault any            `json:"relinquish_default,omitempty"`
}

// PriorityController is an optional capability for protocols that support BACnet
// commandable objects and their 16-level priority arrays.
type PriorityController interface {
	// ReadPriorityArray reads the 16-slot priority array for a commandable point.
	ReadPriorityArray(ctx context.Context, pt *model.Point) (*PriorityArrayResult, error)
	// WritePointAtPriority writes a value at a specific priority level (1–16).
	WritePointAtPriority(ctx context.Context, pt *model.Point, v model.Value, priority uint8) error
	// ReleasePoint writes NULL at the given priority, relinquishing that override.
	ReleasePoint(ctx context.Context, pt *model.Point, priority uint8) error
}

// Driver manages one protocol network transport.
// A single Driver instance serves all devices on a Network.
// All methods must be safe to call concurrently.
type Driver interface {
	// Connect establishes the network transport.
	// Configuration is read from network.Protocol and network.Props.
	Connect(ctx context.Context, network *model.Network) error

	// Close tears down the transport cleanly.
	Close() error

	// AddDevice registers a device so the driver can route requests to it.
	// Addressing (host, unit_id, device_instance, etc.) comes from device.Props.
	AddDevice(device *model.Device) error

	// RemoveDevice deregisters a device.
	RemoveDevice(devicePath string) error

	// ReadPoints fetches current values for a batch of points.
	// All points must belong to the same device; the driver routes by point.DevicePath.
	ReadPoints(ctx context.Context, points []*model.Point) ([]model.Value, error)

	// WritePoint sets a value on the device.
	WritePoint(ctx context.Context, p *model.Point, v model.Value) error

	// Subscribe starts a COV / push-based subscription for a point.
	// The driver sends new values to ch whenever the device reports a change.
	Subscribe(ctx context.Context, p *model.Point, ch chan<- model.Value) error

	// Unsubscribe cancels a push subscription.
	Unsubscribe(ctx context.Context, p *model.Point) error
}

// Discoverer is an optional capability for protocols that support device discovery.
type Discoverer interface {
	Discover(ctx context.Context) ([]*model.Device, error)
}

// ObjectBrowser is an optional capability for listing objects/registers on a device.
type ObjectBrowser interface {
	BrowseObjects(ctx context.Context, devicePath string) ([]DiscoveredObject, error)
}
