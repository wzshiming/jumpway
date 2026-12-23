//go:build !windows

package bored

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func openToOthers(t *testing.T, path string) {
	t.Helper()
	if err := os.Chmod(path, 0o666); err != nil {
		t.Fatal(err)
	}
}

func TestGuard(t *testing.T) {
	owner := uint32(os.Getuid())
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// For the test, the directories above are as they are.
	if err := guardFor(base, owner); err != nil {
		t.Skipf("the directory of the tests is not guarded itself: %v", err)
	}
	directory := func(name string, mode os.FileMode) {
		t.Helper()
		path := filepath.Join(base, name)
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(path, "file"), "")
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	link := func(to, name string) {
		t.Helper()
		if err := os.Symlink(to, filepath.Join(base, name)); err != nil {
			t.Fatal(err)
		}
	}
	directory("safe", 0o755)
	directory("group", 0o775)
	directory("others", 0o757)
	directory("sticky", os.ModeSticky|0o777)
	write(t, filepath.Join(base, "safe", "open"), "")
	openToOthers(t, filepath.Join(base, "safe", "open"))
	link("safe", "relative")
	link(filepath.Join(base, "group"), "absolute")
	link("loop", "loop")
	for path, want := range map[string]string{
		"safe":          "",
		"safe/file":     "",
		"relative/file": "",
		"sticky/file":   "",
		"sticky":        "can be written by others",
		"safe/open":     "can be written by others",
		"group/file":    "can be written by others",
		"others/file":   "can be written by others",
		"absolute/file": "can be written by others",
		"loop":          "too many links",
		"none":          "no such file",
	} {
		err := guardFor(filepath.Join(base, path), owner)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s = %v, want %q", path, err, want)
		}
	}
	if owner != 0 {
		if err := Guard(filepath.Join(base, "safe", "file")); err == nil || !strings.Contains(err.Error(), "not of root") {
			t.Errorf("a file of the user = %v, want it refused", err)
		}
	}
}
