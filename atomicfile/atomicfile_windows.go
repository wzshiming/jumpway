//go:build windows

package atomicfile

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

var (
	retryAttempts = 20
	retryBackoff  = 50 * time.Millisecond
)

// rename retries while a handle opened without FILE_SHARE_DELETE, as os.Open does, blocks the rename.
func rename(from, to string) error {
	return retry(func() error { return os.Rename(from, to) })
}

// Read reads the file at path; it retries while a concurrent Write is replacing the file.
func Read(path string) ([]byte, error) {
	var data []byte
	err := retry(func() error {
		var err error
		data, err = os.ReadFile(path)
		return err
	})
	return data, err
}

// Remove removes the file at path; it retries while a concurrent Read holds it.
func Remove(path string) error {
	return retry(func() error { return os.Remove(path) })
}

// retry calls op up to retryAttempts times, retryBackoff apart, while it fails because another handle holds the file.
func retry(op func() error) error {
	err := op()
	for range retryAttempts - 1 {
		if !errors.Is(err, windows.ERROR_ACCESS_DENIED) && !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			break
		}
		time.Sleep(retryBackoff)
		err = op()
	}
	return err
}
