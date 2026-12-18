package keepalive

import (
	"strconv"
	"time"
)

// systemdDropInName is the file name of the drop-in, in the unit's <unit>.d directory.
const systemdDropInName = "jumpway-keepalive.conf"

// systemdRestartDropIn is the drop-in that ApplyWithoutWatchdog writes for a systemd unit. StartLimitIntervalSec=0
// lets systemd keep restarting a service that keeps failing, as after a network that is down at boot, which Begin
// backs off from.
var systemdRestartDropIn = "# Written by JumpWay: restart the service after it fails or crashes, not after a clean stop.\n" +
	"[Unit]\n" +
	"StartLimitIntervalSec=0\n" +
	"\n" +
	"[Service]\n" +
	"Restart=on-failure\n" +
	"RestartSec=" + strconv.Itoa(int(RestartDelay/time.Second)) + "\n"

// systemdDropIn is the drop-in that Apply writes for a systemd unit: systemdRestartDropIn, and WatchdogSec, which has
// systemd end the service when it no longer tells systemd that it is alive, as package watchdog does while its checks
// pass, and as it would not if it hung as a whole; it is longer than the watchdog takes to end a process whose checks
// fail, so that the report of the crash names what hung.
var systemdDropIn = systemdRestartDropIn +
	"WatchdogSec=" + strconv.Itoa(int(systemdWatchdog/time.Second)) + "\n" +
	"NotifyAccess=main\n"

// systemdWatchdog is how long systemd waits to be told that the service is alive. It must be longer than package
// watchdog takes to end a process with a probe that fails every check, as TestSystemdWatchdogOutlastsTheWatchdog
// checks.
const systemdWatchdog = 5 * time.Minute
