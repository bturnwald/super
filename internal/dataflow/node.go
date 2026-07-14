package dataflow

import (
	"bas-supervisor/internal/bus"
	"bas-supervisor/internal/model"
	"context"
)

// SlotType is the data type carried by a slot.
type SlotType uint8

const (
	SlotFloat  SlotType = iota // float64
	SlotBool                   // bool
	SlotInt                    // int64
	SlotString                 // string
	SlotAny                    // accepts any comparable value
)

// SlotDef describes one input or output slot on a node.
type SlotDef struct {
	Name    string
	Type    SlotType
	Default any // value used when no link feeds this slot
}

// Node is the interface every wire sheet function block implements.
// Execute must be a pure function of its inputs — side effects belong in Starter.
type Node interface {
	// ID returns the unique instance identifier within a sheet.
	ID() string
	// Type returns the registered type name used for serialization (e.g. "add").
	Type() string
	// InputDefs describes this node's input slots.
	InputDefs() []SlotDef
	// OutputDefs describes this node's output slots.
	OutputDefs() []SlotDef
	// Execute computes output values from current input values.
	Execute(inputs map[string]any) map[string]any
	// Config returns serializable configuration for this node instance.
	Config() map[string]any
}

// PointWriter is satisfied by the engine, injected into I/O nodes to avoid
// a circular import between dataflow and engine.
type PointWriter interface {
	WritePoint(ctx context.Context, path string, v model.Value) error
	// WritePointAtPriority writes at a specific BACnet priority level (1-16),
	// used by the "point" node so its incoming link can target a priority
	// other than the default 16 ("auto").
	WritePointAtPriority(ctx context.Context, path string, v model.Value, priority uint8) error
}

// PointRegistrar is satisfied by the engine. It lets a "point" node ensure its
// dedicated, fully-internal backing point exists (creating the hidden network/
// device/point on first use), returning the canonical path. key is a stable
// per-node identity (not shown to the user); name is the user-facing label
// stored on the point for display purposes only.
type PointRegistrar interface {
	EnsurePoint(key, name string, valueType model.ValueType, enumSet []string, units string) (path string, err error)
}

// StartContext carries everything a Starter node might need to wire itself up.
type StartContext struct {
	// Inject pushes a new output slot value into the executor, triggering propagation.
	Inject func(slotName string, value any)
	// Bus is used by PointRead to subscribe to live point values.
	Bus *bus.Bus
	// Writer is used by PointWrite to send values back to devices.
	Writer PointWriter
	// CurrentValue returns the current raw value of a point by path.
	// Used by PointRead to seed its initial output without waiting for a bus event.
	CurrentValue func(path string) (any, bool)
	// Registrar is used by the "point" node to create/look up its dedicated point.
	Registrar PointRegistrar
	// SheetID is the ID of the sheet being started — combined with a node's ID to
	// build a deterministic, globally-unique identity for its backing point.
	SheetID string
}

// Starter is implemented by nodes that need to set up subscriptions or goroutines
// when a sheet starts (e.g. PointRead, PointWrite, timers).
type Starter interface {
	Start(ctx context.Context, sc StartContext) error
	Stop()
}
