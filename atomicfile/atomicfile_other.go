//go:build !windows

package atomicfile

import "os"

func rename(from, to string) error {
	return os.Rename(from, to)
}

// Read reads the file at path, which Write may be replacing.
func Read(path string) ([]byte, error) {
	return os.ReadFile(path)
}

// Remove removes the file at path.
func Remove(path string) error { return os.Remove(path) }
