package bored

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, file, text string) {
	t.Helper()
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// asUser has the package take this process for one without administrator privileges, or with them.
func asUser(t *testing.T, elevated bool) {
	t.Helper()
	before := isElevated
	isElevated = func() bool { return elevated }
	t.Cleanup(func() { isElevated = before })
}

func address(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().String()
}

func listens(address string) bool {
	connection, err := net.DialTimeout("tcp", address, time.Second)
	if err == nil {
		connection.Close()
	}
	return err == nil
}

// TestRunFollowsTheFile runs a proxy as the service manager has it, and another once the file is read again.
func TestRunFollowsTheFile(t *testing.T) {
	asUser(t, false)
	dir := t.TempDir()
	at := target{dir: dir, file: filepath.Join(dir, "config.yaml")}
	first, second := address(t), address(t)
	proxy := func(address string) string { return "proxies:\n- {name: a, listen: '" + address + "'}\n" }
	write(t, at.file, proxy(first))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reloads, done := make(chan struct{}), make(chan error, 1)
	go func() { done <- run(ctx, at, reloads, io.Discard) }()
	eventually := func(what string, ok func() bool) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("never %s", what)
			}
		}
	}
	eventually("listens at the first address", func() bool { return listens(first) })
	write(t, at.file, "proxies:\n- {name: a}\n")
	reloads <- struct{}{}
	write(t, at.file, proxy(second))
	reloads <- struct{}{}
	eventually("moves to the second address", func() bool { return listens(second) && !listens(first) })
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("run did not end with its context")
	}
	if listens(second) {
		t.Fatal("the proxy still listens")
	}
}

func TestExecuteRefuses(t *testing.T) {
	asUser(t, false)
	dir := t.TempDir()
	write(t, filepath.Join(dir, "config.yaml"), "tray: false\n")
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"-d", dir}, "refused"},
		{[]string{"-d", dir, "reboot"}, `no such command: "reboot"`},
		{[]string{"start", "-d", dir}, "flags go before the command"},
		{[]string{"-none"}, "not defined: -none"},
	} {
		if err := execute(test.args, io.Discard); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%q = %v, want %q", test.args, err, test.want)
		}
	}
}

// With administrator privileges nothing runs, nor is installed, that somebody without them can change.
func TestElevatedRefusesWhatOthersCanChange(t *testing.T) {
	asUser(t, true)
	dir := t.TempDir()
	at := target{dir: dir, file: filepath.Join(dir, "config.yaml")}
	write(t, at.file, "{}\n")
	openToOthers(t, at.file)
	const want = "administrator privileges what others can change"
	for name, do := range map[string]func() error{
		"run":     func() error { return run(t.Context(), at, nil, io.Discard) },
		"service": func() error { return runAsService(t.Context(), at, nil, new(bytes.Buffer)) },
		"install": func() error { return manage("install", at) },
	} {
		if err := do(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s = %v, want %q", name, err, want)
		}
	}
	asUser(t, false)
	if err := at.check(); err != nil {
		t.Errorf("without the privileges = %v, want it taken", err)
	}
}
