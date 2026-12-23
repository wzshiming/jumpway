package asuser

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wzshiming/permuteproxy/protocols/command"
)

// tell is the argument that has the test binary tell who runs it, and its variable of the user's environment.
const tell = "tell-the-user"

func TestMain(m *testing.M) {
	switch {
	case len(os.Args) > 1 && os.Args[1] == Command:
		os.Exit(Main(os.Args[2:]))
	case len(os.Args) > 2 && os.Args[1] == tell:
		groups, _ := os.Getgroups()
		slices.Sort(groups)
		fmt.Printf("%d %v %s %q", os.Getuid(), groups, os.Getenv("OF_THE_USER"), os.Args[2])
		_, _ = io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// useUser has the commands of cmd: hops run as u for the test.
func useUser(t *testing.T, u *User) {
	t.Helper()
	if err := u.RunCommands([]string{"PATH=" + os.Getenv("PATH"), "OF_THE_USER=yes", "=C:=C:\\"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		command.Network.Command = nil
		os.Unsetenv(userEnviron)
	})
}

// told is what the test binary tells of whom a cmd: hop runs it as.
func told(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	conn, err := command.Network.DialContext(context.Background(), "cmd", "'"+exe+"' "+tell+` "it's \"quoted\""`)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	buffer := make([]byte, 1<<10)
	n, err := conn.Read(buffer)
	if err != nil {
		t.Fatalf("the command told nothing: %v", err)
	}
	return string(buffer[:n])
}

func TestOfAPeerWithTheSamePrivilegesIsNobody(t *testing.T) {
	dir, err := os.MkdirTemp("", "asuser")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	listener, err := net.Listen("unix", filepath.Join(dir, "s"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	conn, err := net.Dial("unix", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if user, err := Of(conn); user != nil || err != nil {
		t.Errorf("Of = %v, %v; want nobody to become", user, err)
	}
}

func TestMainWantsAUserAndAProgram(t *testing.T) {
	for _, args := range [][]string{nil, {"1000"}, {"root", "program"}} {
		if code := Main(args); code != 2 {
			t.Errorf("Main(%q) = %d, want 2", args, code)
		}
	}
}

const wantQuoted = `yes "it's \"quoted\""`

func checkQuoted(t *testing.T, text string) {
	t.Helper()
	if !strings.HasSuffix(text, wantQuoted) {
		t.Errorf("the command told %q, want it to end in %q", text, wantQuoted)
	}
}
