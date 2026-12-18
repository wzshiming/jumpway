// Package keepalive has an OS service restart its program after the program fails or crashes, and leaves it stopped
// after a clean exit, such as a Quit from the tray or a stop from the service manager.
//
// github.com/kardianos/service writes the service's definition; Apply then adjusts it for the service manager of
// this system:
//   - launchd (macOS): the plist's KeepAlive becomes {SuccessfulExit: false}, with a ThrottleInterval of a second.
//   - systemd (Linux): a drop-in sets Restart=on-failure a second after a failure, and never gives up, in place of the
//     Restart=always and RestartSec=120 of the unit kardianos writes; with Apply, also WatchdogSec, for a program that
//     runs package watchdog, which ApplyWithoutWatchdog leaves out.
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
