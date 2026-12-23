//go:build unix

package supervisor

import (
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/app/api"
)

// within has the timing of a runtime that hangs be short for a test.
func within(t *testing.T, apply, status, silent, hung time.Duration) {
	t.Helper()
	previous := []time.Duration{applyTimeout, statusTimeout, hungTimeout, silentAfter, hungAfter}
	applyTimeout, statusTimeout, hungTimeout, silentAfter, hungAfter = apply, status, status, silent, hung
	// After the app is gone.
	t.Cleanup(func() {
		applyTimeout, statusTimeout, hungTimeout, silentAfter, hungAfter = previous[0], previous[1], previous[2], previous[3], previous[4]
	})
}

func (a *app) hang() (pid int) {
	a.t.Helper()
	pid = a.PID()
	if err := syscall.Kill(pid, syscall.SIGSTOP); err != nil {
		a.t.Fatal(err)
	}
	return pid
}

// waitReplaced waits for another runtime than pid, which has stopTimeout to end first.
func (a *app) waitReplaced(pid int) {
	a.t.Helper()
	for start := time.Now(); a.PID() == 0 || a.PID() == pid; time.Sleep(50 * time.Millisecond) {
		if time.Since(start) > stopTimeout+30*time.Second {
			a.t.Fatalf("process %d is not replaced", pid)
		}
	}
	a.waitRunning()
	if alive(pid) {
		a.t.Errorf("process %d is left", pid)
	}
}

func TestARuntimeThatHangsIsReplaced(t *testing.T) {
	within(t, applyTimeout, 200*time.Millisecond, time.Second, 6*time.Second)
	a := newApp(t, nil)
	a.apply(alpha)
	a.waitRunning()
	silent := func() bool {
		rule, _ := a.Snapshot().Rule("alpha")
		return !rule.Running && rule.Err != nil && strings.Contains(rule.Err.Error(), "does not answer")
	}
	pid := a.hang()
	waitFor(t, "alpha to be told not to answer", silent)
	// A test does not keep the rest from the runtime while it waits.
	a.work.Lock()
	start := time.Now()
	if _, waits, err := a.lease(api.ProbeVia{Rule: "alpha"}, false); err != nil || waits != "the runtime to answer" || time.Since(start) >= statusTimeout {
		t.Errorf("a test waits %s for %q, %v", time.Since(start), waits, err)
	}
	a.work.Unlock()
	// One that answers again goes on.
	if err := syscall.Kill(pid, syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	a.waitRunning()
	if a.PID() != pid {
		t.Fatalf("process %d serves, want %d as before", a.PID(), pid)
	}
	a.hang()
	waitFor(t, "alpha to be told not to answer again", silent)
	a.waitReplaced(pid)
}

// TestARuntimeThatHangsTakesNoConfiguration has one hang that the user changes the configuration of.
func TestARuntimeThatHangsTakesNoConfiguration(t *testing.T) {
	within(t, 500*time.Millisecond, 200*time.Millisecond, time.Second, 3*time.Second)
	a := newApp(t, nil)
	for a.Apply(parse(t, alpha)) != nil {
		// The first start may take longer.
		time.Sleep(100 * time.Millisecond)
	}
	a.waitRunning()
	pid := a.hang()
	if err := a.Apply(parse(t, alpha)); err == nil {
		t.Error("Apply succeeds with a runtime that hangs")
	}
	a.waitReplaced(pid)
}

// TestAConfigurationTakenLateIsShown has the runtime take one after the app gave it up.
func TestAConfigurationTakenLateIsShown(t *testing.T) {
	within(t, applyTimeout, 200*time.Millisecond, time.Second, time.Minute)
	a := newApp(t, nil)
	a.apply(alpha)
	a.waitRunning()
	// The first start may take longer.
	a.work.Lock()
	applyTimeout = 500 * time.Millisecond
	a.work.Unlock()
	pid := a.hang()
	if err := a.Apply(parse(t, alpha+"- name: beta\n  listen:\n    host: 127.0.0.1\n")); err == nil {
		t.Error("Apply succeeds with a runtime that hangs")
	}
	waitFor(t, "the runtime to be asked again", func() bool { return a.PID() == pid })
	if err := syscall.Kill(pid, syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "beta to be shown running", func() bool {
		rule, _ := a.Snapshot().Rule("beta")
		return rule.Running
	})
	if a.PID() != pid {
		t.Errorf("process %d serves, want %d as before", a.PID(), pid)
	}
}
