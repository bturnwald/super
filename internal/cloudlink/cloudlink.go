// Package cloudlink tracks whether this supervisor can currently reach the
// Stratum cloud.
//
// It exists so the UI can say so out loud. With local accounts in the picture,
// a supervisor keeps working through a WAN outage — but an operator signing in
// during one is on a degraded path: no cloud sign-ins, no fresh revocations,
// and whatever changed in the console since the link dropped has not arrived.
// Being in that state silently is the failure worth avoiding.
package cloudlink

import (
	"sync"
	"time"
)

// Status is the last known state of the cloud connection, written by the
// heartbeat and access-sync loops and read by the health endpoint.
type Status struct {
	mu         sync.RWMutex
	lastOK     time.Time
	lastTry    time.Time
	lastErr    string
	everTried  bool
	consecFail int
}

func New() *Status { return &Status{} }

// Success records a completed cloud call. A nil Status is a no-op, so callers
// that do not track reachability need no special case.
func (s *Status) Success() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.lastOK, s.lastTry = now, now
	s.lastErr = ""
	s.everTried = true
	s.consecFail = 0
}

// Failure records a cloud call that did not complete. A nil Status is a no-op.
func (s *Status) Failure(reason string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastTry = time.Now()
	s.lastErr = reason
	s.everTried = true
	s.consecFail++
}

// Snapshot is a point-in-time copy for serialisation.
type Snapshot struct {
	// Reachable is true until a call actually fails. Before the first attempt
	// it reports true rather than false: an unlicensed or just-booted
	// supervisor has not found a problem yet, and warning about one it has not
	// observed would train operators to ignore the banner.
	Reachable bool `json:"reachable"`
	// Pointers, not time.Time: omitempty does not fire on a zero struct, so a
	// value type here serialises as "0001-01-01T00:00:00Z" before the first
	// cloud call and reads like a real timestamp from 2000 years ago.
	LastSuccess *time.Time `json:"last_success,omitempty"`
	LastAttempt *time.Time `json:"last_attempt,omitempty"`
	LastError   string     `json:"last_error,omitempty"`
	Failures    int        `json:"consecutive_failures,omitempty"`
}

// Get returns the current status.
func (s *Status) Get() Snapshot {
	if s == nil {
		return Snapshot{Reachable: true}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return Snapshot{
		Reachable:   !s.everTried || s.consecFail == 0,
		LastSuccess: nonZero(s.lastOK),
		LastAttempt: nonZero(s.lastTry),
		LastError:   s.lastErr,
		Failures:    s.consecFail,
	}
}

func nonZero(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}
