//go:build !darwin && !linux && !windows

// The privileged service exists only on macOS, Linux and Windows. Elsewhere it has no paths: Status
// reports it unsupported, and installing it fails with errUnsupported.

package privileged

import (
	"errors"
	"fmt"
	"runtime"
)

// errUnsupported reports that this system has no privileged service.
var errUnsupported = fmt.Errorf("privileged service on %s: %w", runtime.GOOS, errors.ErrUnsupported)

// installDir fails: there is no service to install.
func installDir() (string, error) { return "", errUnsupported }

// socketPath fails: there is no service to listen.
func socketPath() (string, error) { return "", errUnsupported }

// stateDir fails: there is no service to keep the state of.
func stateDir() (string, error) { return "", errUnsupported }

// logDirectory is empty: there is no service to keep the output of.
func logDirectory() string { return "" }

// crashDirectory is empty: a crash report goes to the service's output.
func crashDirectory() string { return "" }

// privateDir fails: there is no service to keep anything.
func privateDir() (string, error) { return "", errUnsupported }

// socketDir fails: there is no service to listen.
func socketDir() (string, error) { return "", errUnsupported }
