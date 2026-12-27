//go:build darwin || linux

package asuser

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/permuteproxy/protocols/command"

	_ "github.com/wzshiming/permuteproxy/protocols/local"
)

// TestRootDoesThingsAsTheUser needs root, which becomes a user that has no account.
func TestRootDoesThingsAsTheUser(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root")
	}
	const uid = 54321
	u := &User{uid: uid, gid: uid, groups: []int{uid}}
	useUser(t, u)
	dir, err := os.MkdirTemp("", "asuser")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	secret, open := filepath.Join(dir, "secret"), filepath.Join(dir, "open")
	for path, mode := range map[string]os.FileMode{secret: 0o600, open: 0o644} {
		if err := os.WriteFile(path, []byte("text"), mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Do(u, func() ([]byte, error) { return os.ReadFile(secret) }); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("reading a file of root = %v, want it refused", err)
	}
	if data, err := Do(u, func() ([]byte, error) { return os.ReadFile(open) }); err != nil || string(data) != "text" {
		t.Errorf("reading a file for everyone = %q, %v", data, err)
	}
	// This process keeps its privileges.
	if data, err := os.ReadFile(secret); err != nil || string(data) != "text" || os.Geteuid() != 0 {
		t.Errorf("root reads %q, %v as %d", data, err, os.Geteuid())
	}

	// A socket of root is out of reach, and one of its own the user makes where it may alone.
	socket := filepath.Join(dir, "s")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if err := os.Chmod(socket, 0o600); err != nil {
		t.Fatal(err)
	}
	dial := func(path string) (net.Conn, error) {
		return Do(u, func() (net.Conn, error) { return chain.Local.DialContext(context.Background(), "unix", path) })
	}
	listen := func(path string) (net.Listener, error) {
		return Do(u, func() (net.Listener, error) { return chain.Local.Listen(context.Background(), "unix", path) })
	}
	if conn, err := dial(socket); !errors.Is(err, fs.ErrPermission) {
		if err == nil {
			conn.Close()
		}
		t.Errorf("dialing a socket of root = %v, want it refused", err)
	}
	if mine, err := listen(filepath.Join(dir, "mine")); !errors.Is(err, fs.ErrPermission) {
		if err == nil {
			mine.Close()
		}
		t.Errorf("listening in a directory of root = %v, want it refused", err)
	}
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	mine, err := listen(filepath.Join(dir, "mine"))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "mine"))
	if err != nil {
		t.Fatal(err)
	}
	if owner := info.Sys().(*syscall.Stat_t).Uid; owner != uid {
		t.Errorf("the socket is of user %d, want %d", owner, uid)
	}
	mine.Close()

	if _, err := command.Network.DialContext(context.Background(), "cmd", "no-such-program-here"); !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("running a program that is not there = %v", err)
	}
	// The test binary is in a directory of root, which go test makes for root alone.
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Do(u, func() (*os.File, error) { return os.Open(exe) }); err != nil {
		t.Skipf("the user cannot run the test binary: %v", err)
	}
	text := told(t)
	checkQuoted(t, text)
	if !strings.HasPrefix(text, "54321 [54321] ") {
		t.Errorf("the command told %q, want to run as the user with its groups alone", text)
	}
}
