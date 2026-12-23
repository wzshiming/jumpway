package supervisor

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"

	"github.com/wzshiming/jumpway/privileged/asuser"
)

// open retries while a concurrent replacement holds the file, see package atomicfile.
func open(path string) (*os.File, error) {
	for try := 0; ; try++ {
		file, err := os.Open(path)
		if try == 20 || !errors.Is(err, windows.ERROR_ACCESS_DENIED) && !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			return file, err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// ownerOf is nil: what is made in a directory of the user is theirs by what it inherits.
func ownerOf(string) *asuser.User { return nil }

// temporary is where socketsOf makes a directory, which is of the user alone.
func temporary() string { return os.TempDir() }

// ownDir makes dir, which others have no more access to than to what it is in.
func ownDir(dir string) error { return os.MkdirAll(dir, 0o700) }

// openLock opens the lock file at path, which create makes.
func openLock(path string, create bool) (*os.File, error) {
	if create {
		return os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	}
	return os.Open(path)
}

// lockedByte is what is locked of the file, far past the process ID in it, which others can then read.
const lockedByte = 1 << 30

// tryLock locks file, for this process alone unless shared, and tells whether it did.
func tryLock(file *os.File, shared bool) (bool, error) {
	flags := uint32(windows.LOCKFILE_FAIL_IMMEDIATELY)
	if !shared {
		flags |= windows.LOCKFILE_EXCLUSIVE_LOCK
	}
	err := windows.LockFileEx(windows.Handle(file.Fd()), flags, 0, 1, 0, &windows.Overlapped{Offset: lockedByte})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) || errors.Is(err, windows.ERROR_IO_PENDING) {
		return false, nil
	}
	return err == nil, err
}
