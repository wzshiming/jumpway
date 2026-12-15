package keepalive

import (
	"strings"
	"testing"
)

func TestSystemdDropIn(t *testing.T) {
	for _, line := range []string{"[Unit]\nStartLimitIntervalSec=0\n", "[Service]\nRestart=on-failure\nRestartSec=1\nWatchdogSec=300\nNotifyAccess=main\n"} {
		if !strings.Contains(systemdDropIn, line) {
			t.Errorf("drop-in lacks %q:\n%s", line, systemdDropIn)
		}
	}
}
