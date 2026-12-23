//go:build e2e && !windows

package bored

import "testing"

// serviceDir is a directory for the service of this user.
func serviceDir(t *testing.T) string {
	t.Helper()
	if isElevated() {
		t.Fatal("run it as a user without administrator privileges")
	}
	return t.TempDir()
}
