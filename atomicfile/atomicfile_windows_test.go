//go:build windows

package atomicfile

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func lockExclusive(t *testing.T, path string) windows.Handle {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatalf("CreateFile(%s) failed: %v", path, err)
	}
	return h
}

func TestReadRetriesSharingViolation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	want := []byte("proxies: {}\n")
	if err := Write(path, want, 0o600); err != nil {
		t.Fatal(err)
	}

	h := lockExclusive(t, path)
	type result struct {
		data []byte
		err  error
	}
	done := make(chan result, 1)
	go func() {
		data, err := Read(path)
		done <- result{data, err}
	}()
	time.Sleep(150 * time.Millisecond)
	if err := windows.CloseHandle(h); err != nil {
		t.Fatal(err)
	}

	r := <-done
	if r.err != nil {
		t.Fatalf("Read() failed after the exclusive handle was released: %v", r.err)
	}
	if !bytes.Equal(r.data, want) {
		t.Fatalf("Read() = %q, want %q", r.data, want)
	}
}

func TestReadGivesUpAfterRetryBudget(t *testing.T) {
	attempts, backoff := retryAttempts, retryBackoff
	t.Cleanup(func() { retryAttempts, retryBackoff = attempts, backoff })
	retryAttempts, retryBackoff = 3, 10*time.Millisecond

	path := filepath.Join(t.TempDir(), "file")
	if err := Write(path, []byte("proxies: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := lockExclusive(t, path)
	defer windows.CloseHandle(h)

	_, err := Read(path)
	if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		t.Fatalf("Read() error = %v, want ERROR_SHARING_VIOLATION", err)
	}
}
