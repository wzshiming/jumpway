//go:build !windows

package bored

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// Guard refuses path unless only root can change it: what it is, and each directory on the way there, is of root, and
// nobody else may write to it, but to a directory whose files only their owners can replace, as /tmp.
func Guard(path string) error { return guardFor(path, 0) }

// guardFor is guard for the user owner, whom, beside root, the files may be of.
func guardFor(path string, owner uint32) error {
	// The links on the way are checked as well: whoever can change one chooses the file.
	for links := 0; ; links++ {
		if links > 40 {
			return fmt.Errorf("%s: too many links", path)
		}
		next, err := guardOnce(path, owner)
		if err != nil || next == "" {
			return err
		}
		path = next
	}
}

// guardOnce checks path from the root on, up to the first link, and returns the path with what that points to in place.
func guardOnce(path string, owner uint32) (string, error) {
	var parts []string
	for at := filepath.Clean(path); ; at = filepath.Dir(at) {
		parts = append(parts, at)
		if at == filepath.Dir(at) {
			break
		}
	}
	for i := len(parts) - 1; i >= 0; i-- {
		at := parts[i]
		info, err := os.Lstat(at)
		if err != nil {
			return "", err
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			return "", fmt.Errorf("%s: its owner is not known", at)
		}
		if stat.Uid != 0 && stat.Uid != owner {
			return "", fmt.Errorf("%s is of the user %d, not of root", at, stat.Uid)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			to, err := os.Readlink(at)
			if err != nil {
				return "", err
			}
			if !filepath.IsAbs(to) {
				to = filepath.Join(filepath.Dir(at), to)
			}
			rest, err := filepath.Rel(at, filepath.Clean(path))
			return filepath.Join(to, rest), err
		}
		if info.Mode().Perm()&0o022 != 0 && (!info.IsDir() || info.Mode()&os.ModeSticky == 0 || i == 0) {
			return "", fmt.Errorf("%s can be written by others than root (%s)", at, info.Mode())
		}
	}
	return "", nil
}
