//go:build !linux

package watchdog

// notifyAlive does nothing: only systemd watches a service this way.
func notifyAlive() {}
