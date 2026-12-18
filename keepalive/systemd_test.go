package keepalive

import (
	"strings"
	"testing"

	"github.com/wzshiming/jumpway/watchdog"
)

func TestSystemdDropIn(t *testing.T) {
	for _, line := range []string{"[Unit]\nStartLimitIntervalSec=0\n", "[Service]\nRestart=on-failure\nRestartSec=1\nWatchdogSec=300\nNotifyAccess=main\n"} {
		if !strings.Contains(systemdDropIn, line) {
			t.Errorf("drop-in lacks %q:\n%s", line, systemdDropIn)
		}
	}
}

// The drop-in of a program that does not run package watchdog restarts it as the other does, and has systemd wait for
// nothing: systemd would end it every WatchdogSec.
func TestSystemdRestartDropIn(t *testing.T) {
	for _, line := range []string{"[Unit]\nStartLimitIntervalSec=0\n", "[Service]\nRestart=on-failure\nRestartSec=1\n"} {
		if !strings.Contains(systemdRestartDropIn, line) {
			t.Errorf("drop-in lacks %q:\n%s", line, systemdRestartDropIn)
		}
	}
	for _, key := range []string{"WatchdogSec=", "NotifyAccess="} {
		if strings.Contains(systemdRestartDropIn, key) {
			t.Errorf("drop-in sets %s:\n%s", key, systemdRestartDropIn)
		}
	}
}

// systemd must wait longer than package watchdog takes to end a process with a probe that fails every check, so that
// the watchdog's panic, whose report names what hung, comes first.
func TestSystemdWatchdogOutlastsTheWatchdog(t *testing.T) {
	// After the last round that passed told systemd that the process is alive, the watchdog checks Failures more
	// times, Interval apart, and the last check fails after Timeout at most.
	ends := watchdog.Interval*watchdog.Failures + watchdog.Timeout
	if systemdWatchdog <= ends {
		t.Fatalf("systemd watchdog %v, want longer than the %v the watchdog takes to end a hung process",
			systemdWatchdog, ends)
	}
}
