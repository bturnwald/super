package bus

import (
	"bas-supervisor/internal/model"
	"sync"
)

// Event is published whenever a point value changes.
type Event struct {
	Path  string
	Value model.Value
}

// HandlerFunc is a callback invoked on the subscriber's goroutine.
type HandlerFunc func(Event)

type subscription struct {
	ch chan Event
}

// Bus is a thread-safe pub/sub event bus keyed by point path.
// Publishers call Publish; consumers either Subscribe (channel-based)
// or use a background goroutine started with Listen.
type Bus struct {
	mu   sync.RWMutex
	subs map[string][]*subscription
}

func New() *Bus {
	return &Bus{subs: make(map[string][]*subscription)}
}

// Publish sends a value-change event to all subscribers of path.
// Slow subscribers are dropped (non-blocking send).
func (b *Bus) Publish(path string, v model.Value) {
	b.deliver(path, Event{Path: path, Value: v})
}

// deliver sends e to every subscriber registered under subKey. subKey is
// purely a routing key (a real point path, or the special "*" wildcard
// key) — it is deliberately never written into the delivered Event, so
// wildcard subscribers still see each event's true original path rather
// than the literal "*" they're registered under. See PublishAll.
func (b *Bus) deliver(subKey string, e Event) {
	// Copy the slice under the read lock so concurrent Unsubscribe calls that
	// modify the backing array (via append(list[:i], list[i+1:]...)) cannot
	// race with our iteration below.
	b.mu.RLock()
	orig := b.subs[subKey]
	subs := make([]*subscription, len(orig))
	copy(subs, orig)
	b.mu.RUnlock()

	for _, s := range subs {
		select {
		case s.ch <- e:
		default:
			// subscriber too slow — drop rather than block the publisher
		}
	}
}

// Subscribe returns a channel that receives events for path and an
// unsubscribe func that must be called when the consumer is done.
func (b *Bus) Subscribe(path string) (<-chan Event, func()) {
	s := &subscription{ch: make(chan Event, 64)}

	b.mu.Lock()
	b.subs[path] = append(b.subs[path], s)
	b.mu.Unlock()

	unsub := func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		list := b.subs[path]
		for i, sub := range list {
			if sub == s {
				b.subs[path] = append(list[:i], list[i+1:]...)
				close(s.ch)
				return
			}
		}
	}

	return s.ch, unsub
}

// SubscribeAll returns a channel that receives events for every path.
// Useful for the historian and WebSocket hub.
func (b *Bus) SubscribeAll() (<-chan Event, func()) {
	return b.Subscribe("*")
}

// PublishAll is called by any publisher that wants to also notify wildcard subscribers.
// Wildcard subscribers receive the event with its real path intact — "*" is
// only the routing key used to find them, never the delivered Event's Path.
func (b *Bus) PublishAll(path string, v model.Value) {
	e := Event{Path: path, Value: v}
	b.deliver(path, e)
	b.deliver("*", e)
}
