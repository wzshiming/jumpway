package log

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestRotatingFileMovesOnPastMax(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)
	first := filepath.Join(dir, now.Format(stampLayout)+".log")
	f, err := os.Create(first)
	if err != nil {
		t.Fatal(err)
	}
	r := &rotatingFile{dir: dir, path: first, file: f, max: 100, now: func() time.Time { return now }}
	defer r.Close()
	line := []byte(fmt.Sprintf("%039d\n", 0)) // 40 bytes
	write := func() {
		t.Helper()
		if n, err := r.Write(line); err != nil || n != len(line) {
			t.Fatalf("Write = %d, %v", n, err)
		}
	}

	write()
	write()
	// A third line would take the file to 120 bytes, past 100, but a file named after this second exists: the line
	// goes to the current file.
	write()
	if r.current() != first {
		t.Fatalf("current = %s, want %s while no new name is free", r.current(), first)
	}
	now = now.Add(time.Second)
	write()
	second := filepath.Join(dir, now.Format(stampLayout)+".log")
	if r.current() != second {
		t.Fatalf("current = %s, want %s", r.current(), second)
	}
	for path, lines := range map[string]int{first: 3, second: 1} {
		data, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(data, bytes.Repeat(line, lines)) {
			t.Fatalf("%s = %q, %v; want %d whole lines", path, data, err, lines)
		}
	}
}

func TestRotatingFileKeepsTheLatestLogs(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)
	first := filepath.Join(dir, now.Format(stampLayout)+".log")
	f, err := os.Create(first)
	if err != nil {
		t.Fatal(err)
	}
	r := &rotatingFile{dir: dir, path: first, file: f, max: 1, now: func() time.Time { return now }}
	defer r.Close()
	for range 2 * keepLogs {
		now = now.Add(time.Second)
		if _, err := r.Write([]byte("line\n")); err != nil {
			t.Fatal(err)
		}
	}
	logs, _ := filepath.Glob(filepath.Join(dir, logPattern))
	if len(logs) != keepLogs || !slices.Contains(logs, r.current()) || slices.Contains(logs, first) {
		t.Fatalf("logs = %q, want the latest %d, %s among them", logs, keepLogs, r.current())
	}
}

func TestPathFollowsTheLogFile(t *testing.T) {
	t.Cleanup(func() { _ = Close() })
	dir := t.TempDir()
	if err := Redirect(filepath.Join(dir, "plain.log")); err != nil {
		t.Fatal(err)
	}
	if got := Path(); got != filepath.Join(dir, "plain.log") {
		t.Fatalf("Path after Redirect = %s", got)
	}
	current, err := RedirectDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := Path(); got != current {
		t.Fatalf("Path after RedirectDir = %s, want %s", got, current)
	}
	if err := Close(); err != nil {
		t.Fatal(err)
	}
	if got := Path(); got != "" {
		t.Fatalf("Path after Close = %s, want empty", got)
	}
}
