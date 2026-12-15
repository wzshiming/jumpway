package privileged

const executableName = "jumpway"

// installDir is the directory, only root can write to, of the service's copy of jumpway.
func installDir() (string, error) { return "/Library/PrivilegedHelperTools/JumpWayHelper", nil }

// socketPath is where the service listens: in a directory of its own, which it makes, as the broker listens only in a
// directory that nobody but root can write to, and /var/run, /private/var/run, is writable by the daemon group too.
func socketPath() (string, error) { return "/var/run/jumpway-helper/helper.sock", nil }

// logDirectory is where launchd writes the service's output.
func logDirectory() string { return "/var/log" }

// crashDirectory is empty: a crash report goes to the output launchd writes.
func crashDirectory() string { return "" }
