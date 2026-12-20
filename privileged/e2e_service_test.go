//go:build e2e

package privileged

import (
	"os"
	"testing"
	"time"
)

// The e2e tests of the privileged service install it on this machine as JumpWay does, with the test binary as the jumpway
// it runs, start helpers through it as the user it was installed for, and remove it. They run in three steps, each a
// run of the test binary of its own with JUMPWAY_SERVICE_E2E=1: TestE2EServiceInstall and then TestE2EServiceRemove with
// administrator privileges, and between them TestE2EServiceUse as the user, the one sudo names on Unix.
//
// Each step checks what this build is for: that no process of the service is left once no helper runs.

// e2eStopWait bounds how long the service may take to stop once no helper runs.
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

// waitNoServiceProcess fails t unless no process of the service, nor helper, is left within e2eStopWait, for e2eQuiet.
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
			t.Logf("no process of the service left %s after the last helper exited", quiet.Sub(start).Round(time.Second))
			return
		}
		if now.After(deadline) {
			t.Fatalf("%d processes of the service left %s after the last helper exited", n, e2eStopWait)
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

func TestE2EServiceUse(t *testing.T) {
	requireServiceE2E(t, false)
	if st := Status(); !st.Installed || !st.Ready {
		t.Fatalf("status %+v, want installed and ready", st)
	}
	checkUserMayStart(t)
	if n := serviceProcesses(t); n != 0 {
		t.Fatalf("%d processes of the service run with no helper", n)
	}
	socket, err := socketPath()
	if err != nil {
		t.Fatal(err)
	}
	launch := serviceLauncher(socket)
	exe := testExecutable(t)

	// The test binary stands in for the helper, which waits a while.
	proc, err := launch(t.Context(), exe, []string{helperCommands[0], "wait", "3s"})
	if err != nil {
		t.Fatalf("the service did not start the helper: %v", err)
	}
	if n := serviceProcesses(t); n < 2 {
		t.Fatalf("%d processes of the service while its helper runs, want the service and the helper", n)
	}
	if err := proc.Wait(); err != nil {
		t.Fatalf("helper: %v", err)
	}
	waitNoServiceProcess(t)

	// The next helper starts it again.
	proc, err = launch(t.Context(), exe, []string{helperCommands[0], "wait", "0s"})
	if err != nil {
		t.Fatalf("the service did not start again for the next helper: %v", err)
	}
	if err := proc.Wait(); err != nil {
		t.Fatalf("helper: %v", err)
	}
	waitNoServiceProcess(t)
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
