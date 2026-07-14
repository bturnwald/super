//go:build windows

package sysrestart

import (
	"fmt"

	"golang.org/x/sys/windows/svc/mgr"
)

// SetRecoveryEnabled configures (enabled=true) or clears (enabled=false) the
// Windows Service Control Manager's crash-recovery action for serviceName.
// Safe to call repeatedly — it overwrites whatever recovery config is
// currently set. Returns an error if the service isn't installed, e.g. when
// running interactively during local development.
func SetRecoveryEnabled(serviceName string, enabled bool) error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("sysrestart: connect to service control manager: %w", err)
	}
	defer m.Disconnect()

	s, err := m.OpenService(serviceName)
	if err != nil {
		return fmt.Errorf("sysrestart: open service %q: %w", serviceName, err)
	}
	defer s.Close()

	actionType := mgr.NoAction
	if enabled {
		actionType = mgr.ServiceRestart
	}
	actions := []mgr.RecoveryAction{
		{Type: actionType, Delay: RestartDelay},
	}
	if err := s.SetRecoveryActions(actions, ResetPeriod); err != nil {
		return fmt.Errorf("sysrestart: set recovery actions: %w", err)
	}
	return nil
}
