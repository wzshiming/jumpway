package privileged

// installDir is the directory, only root can write to, of what the service records, and the copy of jumpway of earlier builds.
func installDir() (string, error) { return "/usr/local/libexec/jumpway-helper", nil }

// socketPath is where the service listens.
func socketPath() (string, error) { return "/run/jumpway-helper.sock", nil }

// stateDir is where the service keeps its state; it is gone after each boot.
func stateDir() (string, error) { return "/run/jumpway-helper", nil }

// logDirectory is empty: the service's output goes to the journal.
func logDirectory() string { return "" }

// crashDirectory is empty: a crash report goes to the journal with the rest of the output.
func crashDirectory() string { return "" }

// privateDir is where the service keeps what is of a user, across boots, in a directory for each.
func privateDir() (string, error) { return "/var/lib/jumpway-helper", nil }

// socketDir is where the runtime of the service listens for JumpWay, see Host.SocketDir.
func socketDir() (string, error) { return "/run/jumpway-helper/sockets", nil }
