package log

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	// The crashing child of TestCaptureCrashesKeepsTheReport.
	if dir := os.Getenv("JUMPWAY_TEST_CRASH_DIR"); dir != "" {
		if _, err := CaptureCrashes(dir); err != nil {
			os.Exit(3)
		}
		panic("tt crash for the report")
	}
	os.Exit(m.Run())
}

func TestCaptureCrashesKeepsTheReport(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), "JUMPWAY_TEST_CRASH_DIR="+dir)
	if err := cmd.Run(); err == nil || cmd.ProcessState.ExitCode() == 3 || cmd.ProcessState.ExitCode() == 0 {
		t.Fatalf("child = %v, exit code %d, want a crash", err, cmd.ProcessState.ExitCode())
	}
	report, err := os.ReadFile(filepath.Join(dir, crashFile))
	if err != nil || !strings.Contains(string(report), "panic: tt crash for the report") || !strings.Contains(string(report), "goroutine ") {
		t.Fatalf("crash.log = %q, %v", report, err)
	}

	previous, err := CaptureCrashes(dir)
	t.Cleanup(func() { _ = debug.SetCrashOutput(nil, debug.CrashOptions{}) })
	if err != nil || filepath.Dir(previous) != dir || !strings.HasPrefix(filepath.Base(previous), crashPrefix) {
		t.Fatalf("CaptureCrashes = %q, %v", previous, err)
	}
	if kept, _ := os.ReadFile(previous); string(kept) != string(report) {
		t.Fatalf("kept report = %q", kept)
	}
	if info, err := os.Stat(filepath.Join(dir, crashFile)); err != nil || info.Size() != 0 {
		t.Fatalf("new crash.log: %v, %v", info, err)
	}
	// A run that did not crash leaves an empty crash.log, which is no report.
	if previous, err := CaptureCrashes(dir); err != nil || previous != "" {
		t.Fatalf("CaptureCrashes after a clean run = %q, %v", previous, err)
	}
}

func TestCaptureCrashesKeepsTheLatestReports(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { _ = debug.SetCrashOutput(nil, debug.CrashOptions{}) })
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)
	for i := range keepCrashes + 2 {
		path := filepath.Join(dir, crashFile)
		if err := os.WriteFile(path, []byte("panic"), 0o644); err != nil {
			t.Fatal(err)
		}
		when := start.Add(time.Duration(i) * time.Hour)
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
		if _, err := CaptureCrashes(dir); err != nil {
			t.Fatal(err)
		}
	}
	reports, _ := filepath.Glob(filepath.Join(dir, crashPrefix+"*.log"))
	if len(reports) != keepCrashes || filepath.Base(reports[0]) != crashPrefix+"2026_01_01_02_00_00.log" {
		t.Fatalf("reports = %q", reports)
	}
}
