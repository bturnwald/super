// Package diag captures recent log output in memory so it can be inspected
// from the API without tailing files or shelling into the host. It's meant
// to back a lightweight admin/diagnostics view, not to replace real log
// shipping for production fleets.
package diag

import (
	"strings"
	"sync"
	"time"
)

// Entry is a single captured log line.
type Entry struct {
	Seq  uint64    `json:"seq"`
	Time time.Time `json:"time"`
	Line string    `json:"line"`
}

// RingBuffer is a fixed-capacity, thread-safe log line buffer. It implements
// io.Writer so it can be plugged into log.SetOutput (typically alongside the
// real output via io.MultiWriter).
type RingBuffer struct {
	mu      sync.Mutex
	entries []Entry
	cap     int
	next    int
	count   int
	seq     uint64
	started time.Time
}

// NewRingBuffer creates a RingBuffer holding at most capacity entries.
func NewRingBuffer(capacity int) *RingBuffer {
	return &RingBuffer{
		entries: make([]Entry, capacity),
		cap:     capacity,
		started: time.Now(),
	}
}

// Write implements io.Writer. Each call is treated as one log line; the
// standard library log package calls Write once per formatted record.
func (r *RingBuffer) Write(p []byte) (int, error) {
	line := strings.TrimRight(string(p), "\n")

	r.mu.Lock()
	r.seq++
	r.entries[r.next] = Entry{Seq: r.seq, Time: time.Now(), Line: line}
	r.next = (r.next + 1) % r.cap
	if r.count < r.cap {
		r.count++
	}
	r.mu.Unlock()

	return len(p), nil
}

// Snapshot returns up to limit of the most recently captured entries,
// oldest first. A limit <= 0 or greater than the buffered count returns
// everything currently buffered.
func (r *RingBuffer) Snapshot(limit int) []Entry {
	r.mu.Lock()
	defer r.mu.Unlock()

	if limit <= 0 || limit > r.count {
		limit = r.count
	}

	out := make([]Entry, limit)
	// Oldest retained entry is at r.next when the buffer has wrapped,
	// otherwise entries start at index 0.
	start := 0
	if r.count == r.cap {
		start = r.next
	}
	for i := 0; i < limit; i++ {
		srcIdx := (start + r.count - limit + i) % r.cap
		out[i] = r.entries[srcIdx]
	}
	return out
}

// StartTime returns when this RingBuffer (and, by convention, the process)
// started.
func (r *RingBuffer) StartTime() time.Time {
	return r.started
}
