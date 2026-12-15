//go:build !windows

package privileged

import (
	"errors"
	"os"
	"strconv"
)

// currentUser is the user ID this process runs as.
func currentUser() (string, error) {
	return strconv.Itoa(os.Getuid()), nil
}

// invokingUser is the user who had this process run as root: the one sudo or pkexec names, or, with neither, the one it
// runs as.
func invokingUser() (string, error) {
	for _, name := range []string{"PKEXEC_UID", "SUDO_UID"} {
		if v := os.Getenv(name); v != "" {
			if _, err := strconv.ParseUint(v, 10, 32); err != nil {
				return "", errors.New(name + " is not a user ID")
			}
			return v, nil
		}
	}
	return currentUser()
}
