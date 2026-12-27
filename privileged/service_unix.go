//go:build !windows

package privileged

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"syscall"

	"github.com/wzshiming/jumpway/log"
)

// listen opens the socket at path, replacing one left there, and lets every user connect: whom it serves is told by
// their user ID. Nobody but root can write to its directory, and so replace it.
func listen(path, _ string) (net.Listener, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(path); err == nil {
		if info.Mode().Type() != fs.ModeSocket {
			return nil, fmt.Errorf("%s exists and is not a socket", path)
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o666); err != nil {
		_ = listener.Close()
		return nil, err
	}
	return listener, nil
}

// makeStateDir makes dir, whose files are to be made for root alone to read, but which everyone may look into.
func makeStateDir(dir string) error { return os.MkdirAll(dir, 0o755) }

// makePrivateDir makes dir for root alone.
func makePrivateDir(dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return os.Chmod(dir, 0o700)
}

// makeSocketDir makes dir, which everyone may go through and only root look into: its sockets are for their owners.
func makeSocketDir(dir, _ string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o711); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return os.Chmod(dir, 0o711)
}

// pending tells whether the service goes on by itself, or runs.
func pending() bool { return hasState() }

// beginAnew has this process begin again as exe, run as it was, which leaves nothing of the run before.
func beginAnew(exe string, environ []string) {
	err := syscall.Exec(exe, os.Args, environ)
	log.Error(err, "Begin the privileged service anew")
	os.Exit(1)
}
