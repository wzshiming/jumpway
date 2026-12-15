package keepalive

import (
	"os"
	"path/filepath"
)

// plistPath is where kardianos/service writes the plist of the service name: a launch agent of the user for a user
// service, a launch daemon otherwise.
func plistPath(name string, userService bool) (string, error) {
	if !userService {
		return filepath.Join("/Library/LaunchDaemons", name+".plist"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", name+".plist"), nil
}

// Apply has the installed service name restart its program after a failure or crash, and reports whether it changed
// the service's plist. launchd reads the change at the job's next load.
func Apply(name string, userService bool) (bool, error) {
	path, err := plistPath(name, userService)
	if err != nil {
		return false, err
	}
	return applyPlist(path)
}

func applyPlist(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	patched, changed, err := patchPlist(string(data))
	if err != nil || !changed {
		return false, err
	}
	if err := os.WriteFile(path, []byte(patched), info.Mode().Perm()); err != nil {
		return false, err
	}
	return true, nil
}

// Remove removes what Apply keeps outside the service's definition: nothing on macOS.
func Remove(string) error { return nil }
