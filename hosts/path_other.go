//go:build !windows

package hosts

// SystemPath is the path of the hosts file of the system.
func SystemPath() string { return "/etc/hosts" }
