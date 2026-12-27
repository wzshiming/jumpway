//go:build e2e

package privileged

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if code, ok := Dispatch(os.Args[1:], standIn); ok {
		os.Exit(code)
	}
	os.Exit(m.Run())
}

// answer is what standIn answers.
type answer struct {
	PID      int
	Elevated bool
	// Resumed tells that it goes on after a failure.
	Resumed bool
}

// standIn stands in for the runtime: it takes commands from connections, "begin" to have something to do until "end",
// and "crash" to fail.
func standIn(ctx context.Context, host Host) error {
	context.AfterFunc(ctx, func() { _ = host.Listener.Close() })
	state := filepath.Join(host.StateDir, StateFile)
	_, err := os.Stat(state)
	a := answer{PID: os.Getpid(), Elevated: isElevated(), Resumed: err == nil}
	idle := time.AfterFunc(host.Idle, func() { _ = host.Listener.Close() })
	if a.Resumed || host.Idle == 0 {
		idle.Stop()
	}
	for {
		conn, err := host.Listener.Accept()
		if err != nil {
			return nil
		}
		var command string
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		if json.NewDecoder(conn).Decode(&command) == nil {
			switch command {
			case "begin":
				idle.Stop()
				err = os.WriteFile(state, []byte("{}"), 0o600)
			case "crash":
				return errors.New("told to fail")
			case "end":
				err = os.Remove(state)
			}
			if err != nil {
				return err
			}
			_ = json.NewEncoder(conn).Encode(a)
		}
		_ = conn.Close()
		if command == "end" {
			return nil
		}
	}
}

// The e2e tests of the privileged service install it on this machine as JumpWay does, with the test binary as the jumpway
// it runs and standIn as the runtime, use it as the user it was installed for, and remove it. They run in three steps, each a
// run of the test binary of its own with JUMPWAY_SERVICE_E2E=1: TestE2EServiceInstall and then TestE2EServiceRemove with
// administrator privileges, and between them TestE2EServiceUse as the user, the one sudo names on Unix.
//
// Each step checks what this build is for: that the service manager starts a service again that failed, and that no process of it is left once it is done.

// e2eStopWait bounds how long the service may take to stop once it is done.
const e2eStopWait = idleTimeout + 20*time.Second

func requireServiceE2E(t *testing.T, elevated bool) {
	t.Helper()
	if os.Getenv("JUMPWAY_SERVICE_E2E") == "" {
		t.Skip("set JUMPWAY_SERVICE_E2E=1 to install the privileged service on this machine")
	}
	if elevated && !isElevated() {
		t.Fatal("needs administrator privileges")
	}
}

// e2eQuiet is how long no process of the service may run for it to count as stopped: systemd and launchd accept a
// connection on the socket they listen on before the service they start for it runs.
const e2eQuiet = 3 * time.Second

// testExecutable is the test binary.
func testExecutable(t *testing.T) string {
	t.Helper()
	exe, err := selfExecutable()
	if err != nil {
		t.Fatal(err)
	}
	return exe
}

// waitNoServiceProcess fails t unless no process of the service is left within e2eStopWait, for e2eQuiet.
func waitNoServiceProcess(t *testing.T) {
	t.Helper()
	start := time.Now()
	deadline, quiet := start.Add(e2eStopWait), start
	for {
		n := serviceProcesses(t)
		now := time.Now()
		if n != 0 {
			quiet = now
		}
		if n == 0 && now.Sub(quiet) >= e2eQuiet {
			t.Logf("no process of the service left %s after it was done", quiet.Sub(start).Round(time.Second))
			return
		}
		if now.After(deadline) {
			t.Fatalf("%d processes of the service left %s after it was done", n, e2eStopWait)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func TestE2EServiceInstall(t *testing.T) {
	requireServiceE2E(t, true)
	user, err := invokingUser()
	if err != nil {
		t.Fatal(err)
	}
	if err := installHere(user); err != nil {
		t.Fatalf("install: %v", err)
	}
	if st := Status(); !st.Installed || !st.Ready {
		t.Fatalf("status %+v, want installed and ready", st)
	}
	// installHere waited for the service to answer, which started it: it stops once idle.
	waitNoServiceProcess(t)
	if st := Status(); !st.Ready {
		t.Fatalf("status %+v once the service stopped, want ready", st)
	}
}

// ask connects to the service, starting it, and returns what it answers command, see standIn.
func ask(t *testing.T, command string) (a answer, err error) {
	t.Helper()
	conn, err := Service{}.Dial(t.Context())
	if err != nil {
		return a, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	if err := json.NewEncoder(conn).Encode(command); err != nil {
		return a, err
	}
	return a, json.NewDecoder(conn).Decode(&a)
}

func TestE2EServiceUse(t *testing.T) {
	requireServiceE2E(t, false)
	if st := Status(); !st.Installed || !st.Ready {
		t.Fatalf("status %+v, want installed and ready", st)
	}
	checkUserMayStart(t)
	if n := serviceProcesses(t); n != 0 {
		t.Fatalf("%d processes of the service run with nothing to do", n)
	}
	// Twice, as it starts again for the next one.
	for range 2 {
		first, err := ask(t, "begin")
		if err != nil {
			t.Fatalf("the service did not begin: %v", err)
		}
		if !first.Elevated || first.Resumed || !(Service{}).Pending() {
			t.Fatalf("answer %+v, pending %v; want it to begin with administrator privileges", first, Service{}.Pending())
		}
		// The service manager starts it again, with nobody connecting.
		_, _ = ask(t, "crash")
		deadline := time.Now().Add(30 * time.Second)
		for start := time.Now(); serviceProcesses(t) == 0 || time.Since(start) < e2eQuiet; time.Sleep(100 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("the service was not started again after it failed")
			}
		}
		second, err := ask(t, "begin")
		if err != nil || !second.Resumed || second.PID == first.PID {
			t.Fatalf("answer %+v, %v after %+v failed; want another process that goes on", second, err, first)
		}
		if _, err := ask(t, "end"); err != nil {
			t.Fatal(err)
		}
		waitNoServiceProcess(t)
		if (Service{}).Pending() {
			t.Error("the service is pending once it is done")
		}
	}
}

func TestE2EServiceRemove(t *testing.T) {
	requireServiceE2E(t, true)
	if err := removeHere(); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if st := Status(); st.Installed || st.Ready {
		t.Fatalf("status %+v, want neither installed nor ready", st)
	}
	if n := serviceProcesses(t); n != 0 {
		t.Fatalf("%d processes of the service left once it was removed", n)
	}
}
