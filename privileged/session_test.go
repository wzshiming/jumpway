package privileged

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"testing"
	"time"
)

// testHelperCommand is the command of the helpers the tests have the session start: the test binary itself, which exits
// with the code of its next argument after writing the one after to its standard error, or after a while with "wait".
const testHelperCommand = "privileged-test-helper"

func TestMain(m *testing.M) {
	if len(os.Args) >= 3 && os.Args[1] == testHelperCommand {
		if os.Args[2] == "wait" {
			time.Sleep(5 * time.Second)
			os.Exit(0)
		}
		if len(os.Args) >= 4 {
			_, _ = fmt.Fprintln(os.Stderr, os.Args[3])
		}
		code, _ := strconv.Atoi(os.Args[2])
		os.Exit(code)
	}
	if len(os.Args) >= 2 && os.Args[1] == SessionCommand {
		// The session, as JumpWay starts it, but without administrator privileges and for the helpers above.
		isElevated = func() bool { return true }
		sessionCommands = []string{testHelperCommand}
		os.Exit(RunSession(os.Args[2:]))
	}
	os.Exit(m.Run())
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
	return serveTestSessionFrom(t, "")
}

// serveTestSessionFrom is serveTestSession for a session that runs from the AppImage image, unless it is empty.
func serveTestSessionFrom(t *testing.T, image string) net.Conn {
	t.Helper()
	client, server := net.Pipe()
	exe := testExecutable(t)
	done := make(chan error, 1)
	go func() { done <- serveSession(server, exe, image, []string{testHelperCommand}) }()
	t.Cleanup(func() {
		_ = client.Close()
		_ = server.Close()
		<-done
	})
	return client
}
