package privileged

const executableName = "jumpway"

// installDir is the directory, only root can write to, of the service's copy of jumpway.
func installDir() (string, error) { return "/Library/PrivilegedHelperTools/JumpWayHelper", nil }

// socketPath is where the service listens.
func socketPath() (string, error) { return "/var/run/jumpway-helper.sock", nil }

// logDirectory is where launchd writes the service's output.
func logDirectory() string { return "/var/log" }

// crashDirectory is empty: a crash report goes to the output launchd writes.
func crashDirectory() string { return "" }
