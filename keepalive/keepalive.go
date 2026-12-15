// Package keepalive has an OS service restart its program after the program fails or crashes, and leaves it stopped
// after a clean exit, such as a Quit from the tray or a stop from the service manager.
//
// github.com/kardianos/service writes the service's definition; Apply then adjusts it for the service manager of
// this system:
//   - launchd (macOS): the plist's KeepAlive becomes {SuccessfulExit: false}, with a ThrottleInterval of a second.
//   - systemd (Linux): a drop-in sets Restart=on-failure a second after a failure, and never gives up, in place of the
//     Restart=always and RestartSec=120 of the unit kardianos writes.
//   - Windows: recovery actions restart the service a second after a crash, and after it stops with an error.
//
// The service manager restarts at once, as it cannot back off on every system; Begin and End have the program
// itself wait before it starts its work after failures in a row.
//
// Apply changes only what differs, so that it can be called on every start to bring a service installed by an
// earlier JumpWay up to date. Where the service manager reads the definition only when it loads the service, as
// launchd does, the change takes effect at the next load: the next login for a login item, the next boot for a
// daemon.
package keepalive

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// RestartDelay is how long the service manager waits before it restarts a failed service.
	RestartDelay = time.Second
	// MaxBackoff is the longest that a run waits, after failures in a row, before it starts its work; see Begin.
	MaxBackoff = 5 * time.Minute
)

// launchdThrottle is the least time launchd lets pass between two starts of the job, in seconds.
const launchdThrottle = int(RestartDelay / time.Second)

// launchdKeepAlive is the part of a launchd plist that Apply writes.
var launchdKeepAlive = "<key>KeepAlive</key>\n" +
	"\t<dict>\n" +
	"\t\t<key>SuccessfulExit</key>\n" +
	"\t\t<false/>\n" +
	"\t</dict>\n" +
	"\t<key>ThrottleInterval</key>\n" +
	"\t<integer>" + strconv.Itoa(launchdThrottle) + "</integer>"

// plistKeepAlive matches the KeepAlive of a plist, with the ThrottleInterval that follows it if any.
var plistKeepAlive = regexp.MustCompile(`<key>KeepAlive</key>\s*(?:<true/>|<false/>|<dict>[\s\S]*?</dict>)` +
	`(?:\s*<key>ThrottleInterval</key>\s*<integer>\d+</integer>)?`)

var errNoKeepAlive = errors.New("no KeepAlive key in the launchd plist")

// patchPlist returns plist with its KeepAlive replaced by launchdKeepAlive, and whether that changed it.
func patchPlist(plist string) (string, bool, error) {
	if strings.Contains(plist, launchdKeepAlive) {
		return plist, false, nil
	}
	loc := plistKeepAlive.FindStringIndex(plist)
	if loc == nil {
		return plist, false, errNoKeepAlive
	}
	return plist[:loc[0]] + launchdKeepAlive + plist[loc[1]:], true, nil
}

// systemdDropInName is the file name of the drop-in, in the unit's <unit>.d directory.
const systemdDropInName = "jumpway-keepalive.conf"

// systemdDropIn is the drop-in that Apply writes for a systemd unit. StartLimitIntervalSec=0 lets systemd keep
// restarting a service that keeps failing, as after a network that is down at boot, which Begin backs off from.
// WatchdogSec has systemd end the service when it no longer tells systemd that it is alive, as package watchdog does
// while its checks pass, and as it would not if it hung as a whole; it is longer than the watchdog takes to end a
// process whose checks fail, so that the report of the crash names what hung.
var systemdDropIn = "# Written by JumpWay: restart the service after it fails or crashes, not after a clean stop.\n" +
	"[Unit]\n" +
	"StartLimitIntervalSec=0\n" +
	"\n" +
	"[Service]\n" +
	"Restart=on-failure\n" +
	"RestartSec=" + strconv.Itoa(int(RestartDelay/time.Second)) + "\n" +
	"WatchdogSec=" + strconv.Itoa(int(systemdWatchdog/time.Second)) + "\n" +
	"NotifyAccess=main\n"

// systemdWatchdog is how long systemd waits to be told that the service is alive.
const systemdWatchdog = 5 * time.Minute

// windowsDelays are the delays of the restart actions of a Windows service; Windows repeats the last one for every
// later failure.
var windowsDelays = []time.Duration{RestartDelay}

// windowsResetPeriod is how long, in seconds, a Windows service runs without failing before its failure count resets.
const windowsResetPeriod = 24 * 60 * 60
