//go:build !windows

package sysrestart

import "errors"

// SetRecoveryEnabled is a no-op on non-Windows platforms — there is no
// equivalent OS-level service-recovery mechanism wired up yet.
func SetRecoveryEnabled(serviceName string, enabled bool) error {
	return errors.New("sysrestart: not supported on this platform")
}
