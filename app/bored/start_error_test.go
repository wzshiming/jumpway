package bored

import (
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wzshiming/bored"
)

// TestStartErrorIsThatOfTheRuntime pins how the bored of go.mod tells what failed to start.
func TestStartErrorIsThatOfTheRuntime(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	start := func(listen string) error {
		t.Helper()
		dir := t.TempDir()
		file := filepath.Join(dir, "config.yaml")
		text := fmt.Sprintf("proxies:\n- name: alpha\n  listen: %s\nmetrics:\n  listen: %s\n", listen, listen)
		if listen != "127.0.0.1:0" {
			text = fmt.Sprintf("proxies:\n- name: alpha\n  listen: %s\n", listen)
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		handler := WithStartError(slog.NewTextHandler(io.Discard, nil))
		runtime, err := bored.Start(bored.Options{Dir: dir, Config: file, Log: handler})
		if err != nil {
			t.Fatal(err)
		}
		defer runtime.Stop()
		return handler.Err()
	}
	if err := start(taken.Addr().String()); err == nil || !strings.HasPrefix(err.Error(), "alpha: listen tcp") {
		t.Errorf("Err = %v for a port that is taken, want that of alpha", err)
	}
	if err := start("127.0.0.1:0"); err != nil {
		t.Errorf("Err = %v, want none", err)
	}
}
