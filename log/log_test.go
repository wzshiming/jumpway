package log

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Redirect closes the file it logged to before, and Close the one it logs to, so that the directory of the log can
// be removed, as Windows refuses for a file still open.
func TestRedirectAndCloseCloseTheLogFile(t *testing.T) {
	dir := t.TempDir()
	if err := Redirect(filepath.Join(dir, "first.log")); err != nil {
		t.Fatal(err)
	}
	first := file
	if err := Redirect(filepath.Join(dir, "second.log")); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("closing the first log file after the second Redirect = %v, want it closed already", err)
	}
	second := file
	if err := Close(); err != nil {
		t.Fatal(err)
	}
	if err := second.Close(); !errors.Is(err, os.ErrClosed) || file != nil {
		t.Fatalf("closing the second log file after Close = %v, file = %v; want it closed and none", err, file)
	}
	Info("logged to stderr after Close")
	if err := Close(); err != nil {
		t.Fatalf("Close without a log file = %v", err)
	}
}

func TestRedirectDirKeepsTheLatestLogs(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { _ = Close() })
	for _, name := range []string{"2026_01_01_00_00_00.log", "2026_01_01_00_00_01.log", "crash.log", "crash_2026_01_01_00_00_00.log", "JumpWay.err.log"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i := range keepLogs - 1 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("2026_01_02_00_00_%02d.log", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	current, err := RedirectDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	logs, _ := filepath.Glob(filepath.Join(dir, logPattern))
	if len(logs) != keepLogs || !slices.Contains(logs, current) || slices.Contains(logs, filepath.Join(dir, "2026_01_01_00_00_01.log")) {
		t.Fatalf("logs = %q", logs)
	}
	for _, other := range []string{"crash.log", "crash_2026_01_01_00_00_00.log", "JumpWay.err.log"} {
		if _, err := os.Stat(filepath.Join(dir, other)); err != nil {
			t.Errorf("%s removed: %v", other, err)
		}
	}
}

func TestLogPatternMatchesTheStamp(t *testing.T) {
	name := time.Date(2026, 12, 31, 23, 59, 58, 0, time.Local).Format(stampLayout) + ".log"
	if matched, err := filepath.Match(logPattern, name); err != nil || !matched {
		t.Fatalf("%s does not match %s: %v", name, logPattern, err)
	}
}
