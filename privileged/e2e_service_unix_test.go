//go:build e2e && (darwin || linux)

package privileged

import (
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// serviceProcesses counts the processes of the test binary, which the service runs where it is, but this one: the
// service, also one that waits to go on after a failure.
func serviceProcesses(t *testing.T) int {
	t.Helper()
	// The command line, as the name of a process is cut short, to 15 characters on Linux.
	out, err := exec.Command("pgrep", "-f", "^"+regexp.QuoteMeta(testExecutable(t))+"( |$)").Output()
	if ee, ok := errors.AsType[*exec.ExitError](err); ok && ee.ExitCode() == 1 {
		return 0
	}
	if err != nil {
		t.Fatalf("pgrep: %v", err)
	}
	n := 0
	for _, pid := range strings.Fields(string(out)) {
		if pid != strconv.Itoa(os.Getpid()) {
			n++
		}
	}
	return n
}

// checkUserMayStart does nothing: the service manager starts the service when the user connects to its socket.
func checkUserMayStart(*testing.T) {}
