package keepalive

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBackoff(t *testing.T) {
	for failures, want := range []time.Duration{0, 0, time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second} {
		if got := backoff(failures); got != want {
			t.Errorf("backoff(%d) = %v, want %v", failures, got, want)
		}
	}
	if got := backoff(100); got != MaxBackoff {
		t.Errorf("backoff(100) = %v, want %v", got, MaxBackoff)
	}
}

func TestBeginBacksOffFromQuickFailuresInARow(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	// A first run, then runs that fail two seconds after they start their work.
	var waits []time.Duration
	for range 5 {
		wait, err := begin(dir, now)
		if err != nil {
			t.Fatal(err)
		}
		waits = append(waits, wait)
		now = now.Add(wait + 2*time.Second)
	}
	want := []time.Duration{0, 0, time.Second, 2 * time.Second, 4 * time.Second}
	for i := range want {
		if waits[i] != want[i] {
			t.Fatalf("waits = %v, want %v", waits, want)
		}
	}

	// A run that lasts longer than a minute before it fails starts the count over.
	now = now.Add(4*time.Second + 2*time.Minute)
	if wait, err := begin(dir, now); err != nil || wait != 0 {
		t.Fatalf("after a long run: wait %v, %v", wait, err)
	}
	if wait, _ := begin(dir, now.Add(time.Second)); wait != time.Second {
		t.Fatalf("after a long run then a quick failure: wait %v", wait)
	}

	// A clean exit starts the count over too.
	if err := End(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, runFile)); !os.IsNotExist(err) {
		t.Fatalf("End left %s: %v", runFile, err)
	}
	if wait, err := begin(dir, now.Add(2*time.Second)); err != nil || wait != 0 {
		t.Fatalf("after a clean exit: wait %v, %v", wait, err)
	}
	if err := End(dir); err != nil || End(dir) != nil {
		t.Fatalf("End twice: %v", err)
	}
}

func TestBeginCountsARunKilledDuringItsWait(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for range 3 {
		_, _ = begin(dir, now)
	}
	// The third run waits a second; it is killed before it starts its work.
	if wait, _ := begin(dir, now.Add(500*time.Millisecond)); wait != 2*time.Second {
		t.Fatalf("wait = %v, want 2s", wait)
	}
}

func TestBeginReadsAnUnreadableStateAsOneFailure(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, runFile), []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	if wait, err := Begin(dir); err != nil || wait != 0 {
		t.Fatalf("Begin = %v, %v", wait, err)
	}
	if wait, _ := Begin(dir); wait != time.Second {
		t.Fatalf("Begin after it = %v, want 1s", wait)
	}
}
