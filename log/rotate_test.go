package log

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// here does f as this process runs.
func here(f func() error) error { return f() }

func TestRotatingFileMovesOnPastMax(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)
	first := filepath.Join(dir, now.Format(stampLayout)+".log")
	f, err := os.Create(first)
	if err != nil {
		t.Fatal(err)
	}
	r := &rotatingFile{dir: dir, path: first, file: f, max: 100, now: func() time.Time { return now }, do: here}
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
	r := &rotatingFile{dir: dir, path: first, file: f, max: 1, now: func() time.Time { return now }, do: here}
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

// TestRedirectDirAsTouchesTheDirectoryOnlyByDo has nothing done in the directory but by do, at first and as the log moves on.
func TestRedirectDirAsTouchesTheDirectoryOnlyByDo(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	// Before the directory goes, which Windows does not remove with the file open.
	t.Cleanup(func() { _ = Close() })
	refused := errors.New("refused")
	if _, err := RedirectDirAs(dir, func(func() error) error { return refused }); !errors.Is(err, refused) {
		t.Fatalf("RedirectDirAs = %v, want what do failed with", err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the directory is there without do: %v", err)
	}

	allowed, asked := true, 0
	first, err := RedirectDirAs(dir, func(f func() error) error {
		asked++
		if !allowed {
			return refused
		}
		return f()
	})
	if err != nil || asked < 2 {
		t.Fatalf("RedirectDirAs = %v after %d calls of do, want it opened and pruned by do", err, asked)
	}
	r := file.(*rotatingFile)
	r.max, r.now = 1, func() time.Time { return time.Now().Add(time.Hour) }
	allowed = false
	slog.New(Handler()).Info("one")
	slog.New(Handler()).Info("two")
	if Path() != first {
		t.Fatalf("Path = %s, want %s while do refuses", Path(), first)
	}
	allowed = true
	slog.New(Handler()).Info("three")
	if Path() == first {
		t.Fatal("the log did not move on")
	}
	files, _ := filepath.Glob(Pattern(dir))
	if len(files) != 2 || files[1] != Path() {
		t.Fatalf("Pattern finds %q, want both files, %s last", files, Path())
	}
	data, err := os.ReadFile(first)
	if err != nil || !bytes.Contains(data, []byte("msg=one\n")) || !bytes.Contains(data, []byte("msg=two\n")) {
		t.Fatalf("%s = %q, %v; want the lines of Handler", first, data, err)
	}
}
