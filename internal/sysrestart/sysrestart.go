// Package sysrestart configures OS-level crash recovery for the supervisor
// service, so an unrecovered panic or hard crash brings the process back up
// without a human in the loop. On Windows this drives the Service Control
// Manager's recovery actions; other platforms currently have no equivalent
// wired up (see recovery_other.go).
package sysrestart

import (
	"bas-supervisor/internal/store"
	"strconv"
	"time"
)

// ServiceName is the Windows service name the supervisor registers under —
// shared between cmd/supervisor (install) and this package (recovery config).
const ServiceName = "bas-supervisor"

// RestartDelay is how long the OS waits after a crash before restarting the service.
const RestartDelay = 5 * time.Second

// ResetPeriod is how long the service must run without crashing before the
// OS's failure counter resets, in seconds. A day is long enough that a
// crash-looping service still keeps restarting (Windows does not stop
// retrying — later failure actions just repeat the last configured action)
// while still recovering from one-off crashes promptly.
const ResetPeriod = 86400

const metaKey = "auto_restart_enabled"

// Enabled reports the user's stored auto-restart preference (Settings page
// toggle), defaulting to true (on) when never explicitly set.
func Enabled(st *store.Store) bool {
	if st == nil {
		return true
	}
	v, ok := st.GetMeta(metaKey)
	if !ok {
		return true
	}
	return v == "true"
}

// SetEnabled persists the user's auto-restart preference.
func SetEnabled(st *store.Store, enabled bool) error {
	if st == nil {
		return nil
	}
	return st.SetMeta(metaKey, strconv.FormatBool(enabled))
}
