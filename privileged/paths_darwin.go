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

// stateDir is where the service keeps its state, and earlier builds kept its socket; it is gone after each boot.
func stateDir() (string, error) { return "/var/run/jumpway-helper", nil }

// logDirectory is where launchd writes the service's output.
func logDirectory() string { return "/var/log" }

// crashDirectory is empty: a crash report goes to the output launchd writes.
func crashDirectory() string { return "" }

// privateDir is where the service keeps what is of a user, in a directory for each: below its install directory, as others
// than root may write to /Library/Application Support.
func privateDir() (string, error) {
	dir, err := installDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "private"), nil
}

// socketDir is where the runtime of the service listens for JumpWay, see Host.SocketDir.
func socketDir() (string, error) { return "/var/run/jumpway-helper/sockets", nil }
