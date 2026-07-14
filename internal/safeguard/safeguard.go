// Package safeguard provides panic recovery for long-lived background work.
// An unrecovered panic in any goroutine — even one processing a single bad
// device response or WebSocket message — terminates the entire process. Every
// goroutine that runs for the life of the service, or that's spawned per
// event/per device, should route its risky work through Try or Go so a single
// malformed packet or buggy node can't take down the whole supervisor.
package safeguard

import (
	"log"
	"runtime/debug"
	"sync/atomic"
)

var recoveredCount atomic.Int64

// RecoveredCount returns the number of panics Try/Go have recovered from
// since process start. A nonzero value means something is misbehaving even
// though the process kept running — worth surfacing in diagnostics.
func RecoveredCount() int64 {
	return recoveredCount.Load()
}

// Try runs fn and recovers any panic, logging it with name and a stack trace.
// Use it inside an existing loop (e.g. wrapping the per-tick or per-event call)
// so the loop itself keeps running after a single iteration panics.
func Try(name string, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			recoveredCount.Add(1)
			log.Printf("safeguard: recovered panic in %s: %v\n%s", name, r, debug.Stack())
		}
	}()
	fn()
}

// Go runs fn in a new goroutine with the same recovery as Try.
func Go(name string, fn func()) {
	go Try(name, fn)
}
