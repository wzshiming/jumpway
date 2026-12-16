//go:build windows

package config

import (
	"errors"
	"io/fs"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

var (
	retryAttempts = 20
	retryBackoff  = 50 * time.Millisecond
)

// renameFile retries while a handle opened without FILE_SHARE_DELETE, as os.Open does, blocks the rename.
func renameFile(from, to string) error {
	return retry(func() error { return os.Rename(from, to) })
}

// readFile retries while a concurrent renameFile is replacing the file.
func readFile(path string) ([]byte, error) {
	var data []byte
	err := retry(func() error {
		var err error
		data, err = os.ReadFile(path)
		return err
	})
	return data, err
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

// restrictMode does nothing: Windows has no Unix permission bits, and the ACL a file inherits from the user's
// profile already keeps other users out.
func restrictMode(string, fs.FileMode) {}
