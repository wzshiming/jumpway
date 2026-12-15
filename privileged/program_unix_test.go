//go:build darwin || linux

package privileged

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wzshiming/elevate/broker"
)

func newProgram(t *testing.T) *program {
	// Under /tmp rather than t.TempDir: the path of a Unix socket is limited to 104 bytes on macOS, which its long
	// $TMPDIR exceeds.
	dir, err := os.MkdirTemp("/tmp", "jw")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return &program{
		server: &broker.Server{Executable: exe, Commands: helperCommands, Users: []string{"0"}},
		socket: filepath.Join(dir, "s"),
		runDir: dir,
	}
}

func TestProgramListensAndRecordsTheCleanExit(t *testing.T) {
	p := newProgram(t)
	if err := p.Start(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p.socket); err != nil {
		t.Fatalf("not listening: %v", err)
	}
	if _, err := os.Stat(filepath.Join(p.runDir, "run.json")); err != nil {
		t.Fatalf("no record of the run: %v", err)
	}
	if err := p.Stop(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(p.runDir, "run.json")); !os.IsNotExist(err) {
		t.Fatalf("the record of a clean stop is left: %v", err)
	}
}

func TestProgramWaitsAfterFailuresInARow(t *testing.T) {
	p := newProgram(t)
	state := fmt.Sprintf(`{"started":%q,"failures":5}`, time.Now().Format(time.RFC3339Nano))
	if err := os.WriteFile(filepath.Join(p.runDir, "run.json"), []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := p.Start(nil); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if _, err := os.Stat(p.socket); !os.IsNotExist(err) {
		t.Fatalf("listening during the wait: %v", err)
	}
	stopped := make(chan error, 1)
	go func() { stopped <- p.Stop(nil) }()
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Stop waits for the wait to end")
	}
	if _, err := os.Stat(filepath.Join(p.runDir, "run.json")); !os.IsNotExist(err) {
		t.Fatalf("the record of a clean stop is left: %v", err)
	}
}

func TestProgramMakesTheDirectoryOfTheSocket(t *testing.T) {
	p := newProgram(t)
	// As on macOS, where /var/run/jumpway-helper is gone after each boot.
	p.socket = filepath.Join(p.runDir, "run", "s")
	if err := p.Start(nil); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.Stop(nil) }()
	if !answers(p.socket) {
		t.Fatal("not listening")
	}
	info, err := os.Stat(filepath.Dir(p.socket))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o022 != 0 {
		t.Fatalf("the directory of the socket is writable by others: %v", info.Mode().Perm())
	}
}

func TestAnswersOnlyWhileSomethingListens(t *testing.T) {
	socket := filepath.Join(newProgram(t).runDir, "s")
	if answers(socket) {
		t.Fatal("answers with no socket")
	}
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	if !answers(socket) {
		t.Fatal("does not answer while listening")
	}
	// A socket a service that ended left behind refuses the connection.
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	_ = ln.Close()
	if _, err := os.Lstat(socket); err != nil {
		t.Fatal(err)
	}
	if answers(socket) {
		t.Fatal("answers on a socket left behind")
	}
}
