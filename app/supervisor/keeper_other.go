//go:build !darwin && !linux

package supervisor

// systemKeeper is nil: the services of Windows need administrator privileges.
func systemKeeper(string, string) Keeper { return nil }
