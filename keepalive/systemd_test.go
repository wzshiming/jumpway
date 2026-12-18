package keepalive

import (
	"strings"
	"testing"
)

func TestSystemdDropIn(t *testing.T) {
	for _, line := range []string{"[Unit]\nStartLimitIntervalSec=0\n", "[Service]\nRestart=on-failure\nRestartSec=1\n"} {
		if !strings.Contains(systemdDropIn, line) {
			t.Errorf("drop-in lacks %q:\n%s", line, systemdDropIn)
		}
	}
	// systemd would end a service that does not tell it that it is alive, which no JumpWay does.
	for _, key := range []string{"WatchdogSec=", "NotifyAccess="} {
		if strings.Contains(systemdDropIn, key) {
			t.Errorf("drop-in sets %s:\n%s", key, systemdDropIn)
		}
	}
}
