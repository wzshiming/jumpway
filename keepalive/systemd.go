package keepalive

import (
	"strconv"
	"time"
)

// systemdDropInName is the file name of the drop-in, in the unit's <unit>.d directory.
const systemdDropInName = "jumpway-keepalive.conf"

// systemdDropIn is the drop-in that Apply writes for a systemd unit. StartLimitIntervalSec=0 lets systemd keep
// restarting a service that keeps failing, as after a network that is down at boot, which Begin backs off from.
// It sets no WatchdogSec: package watchdog itself ends a process whose checks fail, which systemd then restarts.
var systemdDropIn = "# Written by JumpWay: restart the service after it fails or crashes, not after a clean stop.\n" +
	"[Unit]\n" +
	"StartLimitIntervalSec=0\n" +
	"\n" +
	"[Service]\n" +
	"Restart=on-failure\n" +
	"RestartSec=" + strconv.Itoa(int(RestartDelay/time.Second)) + "\n"
