//go:build !darwin && !linux && !windows

package privileged

import (
	"errors"
	"fmt"
	"runtime"
)

const executableName = "jumpway"

var errUnsupported = fmt.Errorf("privileged service on %s: %w", runtime.GOOS, errors.ErrUnsupported)

func installDir() (string, error) { return "", errUnsupported }

func socketPath() (string, error) { return "", errUnsupported }

func logDirectory() string { return "" }

// crashDirectory is empty: a crash report goes to the service's output.
func crashDirectory() string { return "" }
