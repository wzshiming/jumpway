//go:build !darwin && !linux && !windows

package keepalive

// Apply leaves the service's restart behaviour to the service manager of this system.
func Apply(string, bool) (bool, error) { return false, nil }

// Remove does nothing on this system.
func Remove(string) error { return nil }
