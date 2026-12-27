package log

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
	"time"
)

// RedirectDir closes the file it logged to before, and Close the one it logs to, so that the directory of the log can
// be removed, as Windows refuses for a file still open.
func TestRedirectAndCloseCloseTheLogFile(t *testing.T) {
	dir := t.TempDir()
	if _, err := RedirectDir(filepath.Join(dir, "first")); err != nil {
		t.Fatal(err)
	}
	first := file
	if _, err := RedirectDir(filepath.Join(dir, "second")); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("closing the first log file after the second RedirectDir = %v, want it closed already", err)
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

// bufferFile is a log file in memory.
type bufferFile struct{ bytes.Buffer }

func (*bufferFile) Close() error { return nil }

// Info, Warn and Error write the lines slog.Logger would write, the time aside, whatever the arguments.
func TestLinesAsSlogWritesThem(t *testing.T) {
	got := &bufferFile{}
	install(got)
	mu.Lock()
	quiet := noAlerts
	noAlerts = true
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		noAlerts = quiet
		mu.Unlock()
		_ = Close()
	})
	var want bytes.Buffer
	reference := slog.New(slog.NewTextHandler(&want, nil))

	err := errors.New("refused")
	for _, args := range [][]any{
		nil,
		{"proxy", true, "address", "example.com:443", "rule", "a b"},
		{"lone"},
		{slog.Int("attempt", 2), slog.Group("route", "to", "direct"), "err", err},
		{"1", 1, "2", 2, "3", 3, "4", 4, "5", 5, "6", 6},
	} {
		Info("Connect", args...)
		reference.Info("Connect", args...)
		Warn("List", args...)
		reference.Warn("List", args...)
		Error(err, "Listen", args...)
		reference.Error("Listen", append([]any{"err", err}, args...)...)
		Error(nil, "Listen", args...)
		reference.Error("Listen", append([]any{"err", nil}, args...)...)
	}
	stamp := regexp.MustCompile(`(?m)^time=\S+ `)
	if g, w := stamp.ReplaceAllString(got.String(), ""), stamp.ReplaceAllString(want.String(), ""); g != w {
		t.Fatalf("lines =\n%s\nwant\n%s", g, w)
	}
}
