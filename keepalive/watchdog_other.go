//go:build !linux

package keepalive

// ApplyWithoutWatchdog is Apply: only systemd watches whether a service is alive.
func ApplyWithoutWatchdog(name string, userService bool) (bool, error) {
	return Apply(name, userService)
}
