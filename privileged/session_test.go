package privileged

import (
	"fmt"
	"net"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"
)

// testHelperCommand is the command of the helpers the tests have the session start: the test binary itself, which exits
// with the code of its next argument after writing the one after to its standard error, or, with "wait", after the
// duration that follows, 5s without one.
const testHelperCommand = "privileged-test-helper"

func TestMain(m *testing.M) {
	switch {
	case len(os.Args) >= 3 && (os.Args[1] == testHelperCommand || slices.Contains(helperCommands, os.Args[1])):
		// A helper, as the session starts it, or the service in the e2e tests, in place of the TUN and TPROXY helpers.
		os.Exit(runTestHelper(os.Args[2:]))
	case len(os.Args) >= 2 && os.Args[1] == SessionCommand:
		// The session, as JumpWay starts it, but without administrator privileges and for the helpers above.
		isElevated = func() bool { return true }
		sessionCommands = []string{testHelperCommand}
		os.Exit(RunSession(os.Args[2:]))
	case len(os.Args) >= 2 && os.Args[1] == Command:
		// The privileged service, which the e2e tests install with the test binary as the jumpway it runs.
		os.Exit(Main(os.Args[2:]))
	}
	os.Exit(m.Run())
}

// runTestHelper runs the test helper with args, its arguments past its command, and returns its exit code.
func runTestHelper(args []string) int {
	if args[0] == "wait" {
		d := 5 * time.Second
		if len(args) >= 2 {
			if v, err := time.ParseDuration(args[1]); err == nil {
				d = v
			}
		}
		time.Sleep(d)
		return 0
	}
	if len(args) >= 2 {
		_, _ = fmt.Fprintln(os.Stderr, args[1])
	}
	code, _ := strconv.Atoi(args[0])
	return code
}

// testExecutable is the path of the test binary, as the session runs it.
func testExecutable(t *testing.T) string {
	t.Helper()
	exe, err := selfExecutable()
	if err != nil {
		t.Fatal(err)
	}
	return exe
}

// serveTestSession returns the connection to a session that serves on the other end of a pipe, for the test binary.
func serveTestSession(t *testing.T) net.Conn {
	t.Helper()
	client, server := net.Pipe()
	exe := testExecutable(t)
	done := make(chan error, 1)
	go func() { done <- serveSession(server, exe, []string{testHelperCommand}, startHelper) }()
	t.Cleanup(func() {
		_ = client.Close()
		_ = server.Close()
		<-done
	})
	return client
}
