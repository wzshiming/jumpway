//go:build e2e && windows

package bored

import (
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

// serviceDir is a directory only administrators can change, on a way there nobody else can replace.
func serviceDir(t *testing.T) string {
	t.Helper()
	base, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(base, "JumpWayBoredE2E")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	setAccess(t, dir, "D:P(A;OICI;FA;;;BA)(A;OICI;FA;;;SY)")
	return dir
}
