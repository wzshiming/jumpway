package privileged

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// installDir is the directory, under Program Files, where only administrators can write, of what the service keeps,
// and the copy of jumpway of earlier builds.
func installDir() (string, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "JumpWay Helper"), nil
}

// socketPath is where the service listens, in a directory of the install directory whose access list it sets.
func socketPath() (string, error) {
	dir, err := installDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "run", "helper.sock"), nil
}

// stateDir is where the service keeps its state, in its install directory.
func stateDir() (string, error) {
	dir, err := installDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "state"), nil
}

// logDirectory is empty: Windows services have no output to keep.
func logDirectory() string { return "" }

// crashDirectory is where the report of a crash of the service is kept, in its install directory, as its output goes
// nowhere; it goes with the service when it is removed.
func crashDirectory() string {
	dir, err := installDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "logs")
}

// privateDir is where the service keeps what is of a user, in a directory for each: beside its state, which an install
// removes.
func privateDir() (string, error) {
	dir, err := installDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "private"), nil
}

// socketDir is where the runtime of the service listens for JumpWay, see Host.SocketDir: beside the socket of the service.
func socketDir() (string, error) {
	dir, err := installDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "run", "sockets"), nil
}
