//go:build e2e && (darwin || linux)

package privileged

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// serviceProcesses counts the processes of the service's copy of jumpway: the service and the helpers it started.
func serviceProcesses(t *testing.T) int {
	t.Helper()
	out, err := exec.Command("pgrep", "-x", executableName()).Output()
	if ee, ok := errors.AsType[*exec.ExitError](err); ok && ee.ExitCode() == 1 {
		return 0
	}
	if err != nil {
		t.Fatalf("pgrep: %v", err)
	}
	return len(strings.Fields(string(out)))
}

// checkUserMayStart does nothing: the service manager starts the service when the user connects to its socket.
func checkUserMayStart(*testing.T) {}
