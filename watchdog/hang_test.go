package watchdog

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/log"
)

func TestMain(m *testing.M) {
	// The hanging child of TestAHangEndsWithTheStacksInTheCrashReport.
	if dir := os.Getenv("JUMPWAY_TEST_HANG_DIR"); dir != "" {
		if _, err := log.CaptureCrashes(dir); err != nil {
			os.Exit(3)
		}
		w := watchdog{interval: time.Millisecond, timeout: 10 * time.Millisecond, failures: 2, hung: panicHung, alive: func() {}}
		w.run(context.Background(), []Probe{{Name: "actions worker", Check: func(context.Context) error {
			stuckInADeadlock()
			return nil
		}}})
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// stuckInADeadlock blocks forever, as a part of the process that hangs.
func stuckInADeadlock() { select {} }

func TestAHangEndsWithTheStacksInTheCrashReport(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), "JUMPWAY_TEST_HANG_DIR="+dir)
	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("the hanging child was not ended")
	}
	if code := cmd.ProcessState.ExitCode(); code == 0 || code == 3 {
		t.Fatalf("exit code %d, want a crash", code)
	}
	report, err := os.ReadFile(filepath.Join(dir, "crash.log"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"panic: watchdog: actions worker failed 2 checks in a row", "stuckInADeadlock"} {
		if !strings.Contains(string(report), want) {
			t.Fatalf("crash report lacks %q:\n%s", want, report)
		}
	}
}
