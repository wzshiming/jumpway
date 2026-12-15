package privileged

const executableName = "jumpway"

// installDir is the directory, only root can write to, of the service's copy of jumpway.
func installDir() (string, error) { return "/usr/local/libexec/jumpway-helper", nil }

// socketPath is where the service listens.
func socketPath() (string, error) { return "/run/jumpway-helper.sock", nil }

// logDirectory is empty: the service's output goes to the journal.
func logDirectory() string { return "" }

// crashDirectory is empty: a crash report goes to the journal with the rest of the output.
func crashDirectory() string { return "" }
