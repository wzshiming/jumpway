package log

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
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
