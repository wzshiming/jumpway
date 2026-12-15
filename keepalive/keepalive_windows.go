package keepalive

import (
	"slices"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc/mgr"
)

func recoveryActions() []mgr.RecoveryAction {
	actions := make([]mgr.RecoveryAction, 0, len(windowsDelays))
	for _, delay := range windowsDelays {
		actions = append(actions, mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: delay})
	}
	return actions
}

// openService opens the service name with access. The service control manager is opened with the least access, so
// that a user without administrator privileges can still read the service's configuration.
func openService(name string, access uint32) (*mgr.Service, func(), error) {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return nil, nil, err
	}
	namep, err := windows.UTF16PtrFromString(name)
	if err != nil {
		_ = windows.CloseServiceHandle(scm)
		return nil, nil, err
	}
	h, err := windows.OpenService(scm, namep, access)
	if err != nil {
		_ = windows.CloseServiceHandle(scm)
		return nil, nil, err
	}
	return &mgr.Service{Name: name, Handle: h}, func() {
		_ = windows.CloseServiceHandle(h)
		_ = windows.CloseServiceHandle(scm)
	}, nil
}

// upToDate tells whether s restarts as Apply has it.
func upToDate(s *mgr.Service) bool {
	actions, err := s.RecoveryActions()
	if err != nil || !slices.Equal(actions, recoveryActions()) {
		return false
	}
	period, err := s.ResetPeriod()
	if err != nil || period != windowsResetPeriod {
		return false
	}
	nonCrash, err := s.RecoveryActionsOnNonCrashFailures()
	return err == nil && nonCrash
}

// Apply has the installed service name restart its program after a crash, or after it stops with an error, and
// reports whether it changed the service's recovery actions. Changing them needs administrator privileges.
func Apply(name string, _ bool) (bool, error) {
	s, done, err := openService(name, windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		return false, err
	}
	current := upToDate(s)
	done()
	if current {
		return false, nil
	}
	// SERVICE_START is needed to set an action that restarts the service.
	s, done, err = openService(name, windows.SERVICE_QUERY_CONFIG|windows.SERVICE_CHANGE_CONFIG|windows.SERVICE_START)
	if err != nil {
		return false, err
	}
	defer done()
	if err := s.SetRecoveryActions(recoveryActions(), windowsResetPeriod); err != nil {
		return false, err
	}
	// Without this flag, Windows runs the actions only when the process ends without reporting that it stopped, and
	// not when JumpWay stops with an error, as when it cannot start.
	if err := s.SetRecoveryActionsOnNonCrashFailures(true); err != nil {
		return false, err
	}
	return true, nil
}

// Remove removes what Apply keeps outside the service's definition: nothing on Windows, where the recovery actions
// go with the service.
func Remove(string) error { return nil }
