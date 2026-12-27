//go:build !windows

package settings

import (
	"io/fs"
	"os"
)

// restrictMode takes the access of group and others away from the file at path of mode, keeping the owner's. It is
// best effort: a file it cannot change, as one of another user, is left as it is, and SaveRaw writes it with
// configMode anyway.
func restrictMode(path string, mode fs.FileMode) {
	if mode.Perm()&0o077 != 0 {
		_ = os.Chmod(path, mode.Perm()&^0o077)
	}
}
