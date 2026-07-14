// Package virtual implements an in-memory protocol driver for soft points
// with no physical device. It is not a user-creatable network protocol —
// the engine uses it internally to back points created by wire sheet
// "point" nodes (see Engine.EnsurePoint). Each point behaves like a real
// BACnet commandable object: a 16-level priority array plus a relinquish
// default, with the wire sheet's continuously-computed value landing at
// the lowest priority (16) so it can be manually overridden at a higher
// priority and later released back to automatic control. Subscribe is
// fully supported, so writes propagate to the bus instantly without
// waiting for a poll tick.
package virtual

import (
	"bas-supervisor/internal/model"
	"bas-supervisor/internal/protocol"
	"context"
	"fmt"
	"log"
	"sync"
	"time"
)

const (
	numPriorities = 16
	// defaultPriority is where plain WritePoint calls land — the wire sheet's
	// "auto" value. Anything written at a higher priority (lower number) via
	// WritePointAtPriority overrides it until released.
	defaultPriority = 16
)

// pointState holds one point's 16-slot priority array. Slot index 0 is unused;
// slots are 1 (highest) to 16 (lowest), matching BACnet priority numbering.
type pointState struct {
	slots             [numPriorities + 1]*model.Value
	relinquishDefault model.Value
}

// effective returns the highest-priority active slot, or the relinquish
// default if every slot is relinquished (nil). A slot active at any priority
// other than the default (16, "auto") is reported as overridden.
func (s *pointState) effective() model.Value {
	for p := 1; p <= numPriorities; p++ {
		if s.slots[p] != nil {
			v := *s.slots[p]
			if p != defaultPriority {
				v.Status |= model.StatusOverride
			}
			return v
		}
	}
	return s.relinquishDefault
}

// PersistenceStore is the subset of store.Store the virtual driver needs to
// durably persist manual priority-array overrides across restarts. Plain
// "auto" (priority 16) writes are the wire sheet's own continuously-recomputed
// value, recovered every wave, so they are never passed here — only operator
// overrides at priorities 1-15, which would otherwise be silently dropped on
// restart, leaving a point stuck in manual override with no way to tell.
type PersistenceStore interface {
	SaveOverride(pointPath string, priority uint8, raw any) error
	DeleteOverride(pointPath string, priority uint8) error
	LoadOverrides() (map[string]map[uint8]any, error)
}

// Driver is a zero-configuration, in-memory protocol driver.
type Driver struct {
	mu      sync.RWMutex
	states  map[string]*pointState       // point path -> priority array state
	subs    map[string]chan<- model.Value // point path -> COV subscriber channel
	persist PersistenceStore              // optional — nil disables override persistence
}

// NewDriver creates a Driver. persist may be nil, in which case priority
// overrides are in-memory only and do not survive a restart.
func NewDriver(persist PersistenceStore) *Driver {
	d := &Driver{
		states:  make(map[string]*pointState),
		subs:    make(map[string]chan<- model.Value),
		persist: persist,
	}
	d.loadPersistedOverrides()
	return d
}

// loadPersistedOverrides replays saved priority-array slots into in-memory
// state at construction time, before the driver is reachable by any caller.
func (d *Driver) loadPersistedOverrides() {
	if d.persist == nil {
		return
	}
	overrides, err := d.persist.LoadOverrides()
	if err != nil {
		log.Printf("virtual: load persisted overrides: %v", err)
		return
	}
	for path, byPriority := range overrides {
		st := d.state(path)
		for priority, raw := range byPriority {
			if priority < 1 || priority > numPriorities {
				continue
			}
			v := model.NewValue(raw)
			st.slots[priority] = &v
		}
	}
}

// Connect is a no-op — virtual networks need no transport.
func (d *Driver) Connect(_ context.Context, _ *model.Network) error { return nil }

// Close is a no-op.
func (d *Driver) Close() error { return nil }

// AddDevice is a no-op — virtual devices need no driver registration.
func (d *Driver) AddDevice(_ *model.Device) error { return nil }

// RemoveDevice cleans up stored state for all points on the device, including
// any persisted overrides — otherwise their rows would linger in the store
// forever, orphaned from a point that no longer exists.
func (d *Driver) RemoveDevice(devicePath string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for path, st := range d.states {
		if !isUnder(path, devicePath) {
			continue
		}
		if d.persist != nil {
			for p := 1; p <= numPriorities; p++ {
				if st.slots[p] == nil || uint8(p) == defaultPriority {
					continue
				}
				if err := d.persist.DeleteOverride(path, uint8(p)); err != nil {
					log.Printf("virtual: delete persisted override %s@%d: %v", path, p, err)
				}
			}
		}
		delete(d.states, path)
		delete(d.subs, path)
	}
	return nil
}

// state returns (creating if necessary) the priority-array state for path.
// Callers must hold d.mu.
func (d *Driver) state(path string) *pointState {
	st, ok := d.states[path]
	if !ok {
		st = &pointState{}
		d.states[path] = st
	}
	return st
}

// ReadPoints returns the current effective value for each point.
func (d *Driver) ReadPoints(_ context.Context, points []*model.Point) ([]model.Value, error) {
	out := make([]model.Value, len(points))
	d.mu.RLock()
	for i, pt := range points {
		if st, ok := d.states[pt.Path]; ok {
			out[i] = st.effective()
		} else {
			out[i] = model.NewValue(nil)
		}
	}
	d.mu.RUnlock()
	return out, nil
}

// WritePoint writes at the default (lowest, "auto") priority — this is what
// wire sheet "point" nodes use to push their continuously-computed value.
func (d *Driver) WritePoint(_ context.Context, pt *model.Point, v model.Value) error {
	return d.writeAt(pt.Path, v, defaultPriority)
}

// WritePointAtPriority writes a value at a specific priority level (1–16),
// e.g. a manual operator override.
func (d *Driver) WritePointAtPriority(_ context.Context, pt *model.Point, v model.Value, priority uint8) error {
	if priority < 1 || priority > numPriorities {
		return fmt.Errorf("virtual: priority %d out of range (1-%d)", priority, numPriorities)
	}
	return d.writeAt(pt.Path, v, priority)
}

func (d *Driver) writeAt(path string, v model.Value, priority uint8) error {
	if v.Timestamp.IsZero() {
		v.Timestamp = time.Now()
	}
	d.mu.Lock()
	st := d.state(path)
	st.slots[priority] = &v
	eff := st.effective()
	ch := d.subs[path]
	d.mu.Unlock()

	if d.persist != nil && priority != defaultPriority {
		if err := d.persist.SaveOverride(path, priority, v.Raw); err != nil {
			log.Printf("virtual: persist override %s@%d: %v", path, priority, err)
		}
	}

	notify(ch, eff)
	return nil
}

// ReleasePoint writes NULL at the given priority, relinquishing that level's
// override. If no other priority is active, the relinquish default (or the
// next-lower active priority) takes effect — e.g. releasing a priority-8
// manual override returns control to the priority-16 "auto" value.
func (d *Driver) ReleasePoint(_ context.Context, pt *model.Point, priority uint8) error {
	if priority < 1 || priority > numPriorities {
		return fmt.Errorf("virtual: priority %d out of range (1-%d)", priority, numPriorities)
	}
	d.mu.Lock()
	st := d.state(pt.Path)
	st.slots[priority] = nil
	eff := st.effective()
	ch := d.subs[pt.Path]
	d.mu.Unlock()

	if d.persist != nil && priority != defaultPriority {
		if err := d.persist.DeleteOverride(pt.Path, priority); err != nil {
			log.Printf("virtual: delete persisted override %s@%d: %v", pt.Path, priority, err)
		}
	}

	notify(ch, eff)
	return nil
}

// ReadPriorityArray reads all 16 priority slots and the relinquish default.
func (d *Driver) ReadPriorityArray(_ context.Context, pt *model.Point) (*protocol.PriorityArrayResult, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	st, ok := d.states[pt.Path]
	result := &protocol.PriorityArrayResult{Slots: make([]protocol.PrioritySlot, numPriorities)}
	for p := 1; p <= numPriorities; p++ {
		slot := protocol.PrioritySlot{Priority: uint8(p)}
		if ok && st.slots[p] != nil {
			slot.Active = true
			slot.Value = st.slots[p].Raw
		}
		result.Slots[p-1] = slot
	}
	if ok {
		result.RelinquishDefault = st.relinquishDefault.Raw
	}
	return result, nil
}

// Subscribe registers a COV channel for the point (scan_rate_ms == 0).
// The first notification is sent immediately with the current effective value.
func (d *Driver) Subscribe(_ context.Context, pt *model.Point, ch chan<- model.Value) error {
	d.mu.Lock()
	d.subs[pt.Path] = ch
	current := d.state(pt.Path).effective()
	d.mu.Unlock()

	if current.Raw != nil {
		notify(ch, current)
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

func notify(ch chan<- model.Value, v model.Value) {
	if ch == nil {
		return
	}
	select {
	case ch <- v:
	default:
	}
}

// isUnder returns true if path is a child of parent in the path hierarchy.
func isUnder(path, parent string) bool {
	if len(path) <= len(parent) {
		return false
	}
	return path[:len(parent)] == parent && path[len(parent)] == '/'
}
