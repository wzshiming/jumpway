package privileged

import "path/filepath"

// installDir is the directory, only root can write to, of what the service keeps: its socket, and the copy of jumpway of earlier builds.
func installDir() (string, error) { return "/Library/PrivilegedHelperTools/JumpWayHelper", nil }

// socketPath is where launchd listens for the service: in its install directory, which lasts across boots, unlike
// /var/run, and which nobody but root can write to.
func socketPath() (string, error) {
	dir, err := installDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "helper.sock"), nil
}

// legacySocketDir is the directory of the socket of the service of earlier builds, which listened itself.
const legacySocketDir = "/var/run/jumpway-helper"

// logDirectory is where launchd writes the service's output.
func logDirectory() string { return "/var/log" }

// crashDirectory is empty: a crash report goes to the output launchd writes.
func crashDirectory() string { return "" }
