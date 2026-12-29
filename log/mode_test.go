package log

import (
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"testing"
	"time"
)

// The files of a log directory are for their owner alone, those an earlier JumpWay left included.
func TestLogFilesAreForTheirOwnerAlone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no Unix permission bits")
	}
	dir := t.TempDir()
	t.Cleanup(func() {
		_ = Close()
		_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
	})
	for _, name := range []string{"2026_01_01_00_00_00.log", crashFile, "JumpWay.err.log"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("left"), 0o644); err != nil {
			t.Fatal(err)
		}
		// Whatever the umask.
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := RedirectDir(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := CaptureCrashes(dir); err != nil {
		t.Fatal(err)
	}
	// One it moves on to.
	r := file.(*rotatingFile)
	r.now = func() time.Time { return time.Now().Add(time.Hour) }
	before := r.path
	if r.rotate(); r.path == before {
		t.Fatal("the log did not move on")
	}

	files, _ := filepath.Glob(filepath.Join(dir, "*.log"))
	if len(files) != 6 {
		t.Fatalf("files = %q, want the three left, one of them renamed, two logs and crash.log", files)
	}
	for _, path := range files {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v, %v, want the mode 600", path, info.Mode(), err)
		}
	}
}
