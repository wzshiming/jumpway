// Package asuser does things as the user who had JumpWay start this process with administrator privileges, without
// those: the runtime runs with them for its captures, but what its configuration has it do with a path, or run, is only
// what the user may do.
//
// The user is whoever runs the process at the other end of the connection that told the runtime what to run, as the system
// tells, or, once that runtime failed and another goes on for it, the one it was.
package asuser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"
	"strings"

	"github.com/wzshiming/permuteproxy/protocols/command"
)

// Command is the subcommand of jumpway that runs a program as the user: `jumpway run-as-user <user> <program>
// <arguments>...`. This process starts it, with administrator privileges, which it gives up.
const Command = "run-as-user"

// standIn is the only argument of Command in a process that does nothing but be one of the user, see User.outlive.
const standIn = "stand-in"

// Of is the user of the process at the other end of conn, a Unix socket; nil when that has administrator privileges
// itself, or this process has none, as there is then nothing to do otherwise.
func Of(conn net.Conn) (*User, error) {
	unix, ok := conn.(*net.UnixConn)
	if !ok {
		return nil, errors.New("asuser: not a Unix socket")
	}
	user, err := of(unix)
	if err != nil {
		return nil, fmt.Errorf("asuser: %w", err)
	}
	return user, nil
}

// Peer is the ID of the user of the process at the other end of conn, a Unix socket: a user ID, or a SID on Windows.
func Peer(conn net.Conn) (string, error) {
	unix, ok := conn.(*net.UnixConn)
	if !ok {
		return "", errors.New("asuser: not a Unix socket")
	}
	id, err := peerID(unix)
	if err != nil {
		return "", fmt.Errorf("asuser: %w", err)
	}
	return id, nil
}

// Again is the user that a process before this one had from Of, by its String and the ID of the user, as Peer has it.
func Again(text, id string) (*User, error) {
	user, err := again(text, id)
	if err != nil {
		return nil, fmt.Errorf("asuser: %w", err)
	}
	return user, nil
}

// Do calls f as the user, on a thread of its own. What f starts, a goroutine for one, does not run as the user.
func (u *User) Do(f func()) error {
	failed := make(chan error, 1)
	go func() {
		// The thread is the user's from here on, and ends with the goroutine, which never unlocks it.
		runtime.LockOSThread()
		err := u.become()
		if err == nil {
			f()
		}
		failed <- err
	}()
	if err := <-failed; err != nil {
		return fmt.Errorf("asuser: become the user: %w", err)
	}
	return nil
}

// Do is f done as u, or as this process runs for nil.
func Do[T any](u *User, f func() (T, error)) (T, error) {
	if u == nil {
		return f()
	}
	var (
		result T
		err    error
	)
	if failed := u.Do(func() { result, err = f() }); failed != nil {
		var none T
		return none, failed
	}
	return result, err
}

// userEnviron names the variable that holds the environment of the user's programs, as a JSON list. The process that
// starts them must not have it for its own, which would have it load what the user likes with administrator privileges.
const userEnviron = "JUMPWAY_USER_ENVIRON"

// RunCommands has the commands of cmd: hops, and of what is built on them, run as the user, with environ. The process
// the user was told by may be gone by the time they do.
func (u *User) RunCommands(environ []string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if err := u.outlive(self); err != nil {
		return err
	}
	text, err := json.Marshal(environ)
	if err != nil {
		return err
	}
	if err := os.Setenv(userEnviron, string(text)); err != nil {
		return err
	}
	direct := &command.Runner{WaitDelay: command.Network.WaitDelay}
	command.Network.Command = func(ctx context.Context, name string, args ...string) (net.Conn, error) {
		// A program that is not there is told here: later the error would be lost.
		if err := u.find(environ, name); err != nil {
			return nil, err
		}
		line := append([]string{self, Command, u.String(), name}, args...)
		for i, word := range line {
			line[i] = "'" + strings.ReplaceAll(word, "'", `'"'"'`) + "'"
		}
		return direct.DialContext(ctx, "cmd", strings.Join(line, " "))
	}
	return nil
}

// takeEnviron makes the environment of the user's programs that of this process, which runs as the user by now or
// starts nothing else.
func takeEnviron() error {
	var environ []string
	if err := json.Unmarshal([]byte(os.Getenv(userEnviron)), &environ); err != nil {
		return fmt.Errorf("%s: %w", userEnviron, err)
	}
	os.Clearenv()
	for _, variable := range environ {
		// Windows has some whose name begins with "=".
		if name, value, ok := strings.Cut(variable, "="); ok && name != "" {
			if err := os.Setenv(name, value); err != nil {
				return err
			}
		}
	}
	return nil
}

// Main runs the subcommand Command with args, those past it, and returns its exit code; on Unix it only returns on
// failure.
func Main(args []string) int {
	if len(args) == 1 && args[0] == standIn {
		// It ends with the process that started it.
		_, _ = io.Copy(io.Discard, os.Stdin)
		return 0
	}
	if len(args) < 2 {
		_, _ = fmt.Fprintln(os.Stderr, "usage: jumpway "+Command+" <user> <program> <arguments>...")
		return 2
	}
	code, err := run(args[0], args[1:])
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, Command+":", err)
	}
	return code
}
