package privileged

import (
	"context"
	"errors"
	"net"
	"os/exec"
	"strconv"
	"testing"

	"github.com/wzshiming/elevate"
	"github.com/wzshiming/elevate/helper"
)

// execProc is an elevate.Proc of a command started without the prompt.
type execProc struct{ cmd *exec.Cmd }

func (p execProc) Wait() error {
	err := p.cmd.Wait()
	if ee, ok := errors.AsType[*exec.ExitError](err); ok {
		return &elevate.ExitError{Code: ee.ExitCode()}
	}
	return err
}

func TestSessionRunsAsJumpWayStartsIt(t *testing.T) {
	exe := testExecutable(t)
	l := &sessionLauncher{start: func(ctx context.Context) (net.Conn, error) {
		hl := helper.Launcher{Executable: exe, Launch: func(ctx context.Context, exe string, args []string) (elevate.Proc, error) {
			cmd := exec.CommandContext(ctx, exe, args...)
			if err := cmd.Start(); err != nil {
				return nil, err
			}
			return execProc{cmd}, nil
		}}
		h, err := hl.Start(ctx, SessionCommand, nil)
		if err != nil {
			return nil, err
		}
		return h.Conn(), nil
	}}
	t.Cleanup(func() { _ = l.Close() })
	for _, code := range []int{0, 4} {
		p, err := l.Launch(t.Context(), exe, []string{testHelperCommand, strconv.Itoa(code), "said"})
		if err != nil {
			t.Fatalf("Launch: %v", err)
		}
		err = p.Wait()
		if exit, ok := errors.AsType[*elevate.ExitError](err); code == 0 && err != nil || code != 0 && (!ok || exit.Code != code || exit.Stderr != "said") {
			t.Errorf("Wait = %v, want exit %d", err, code)
		}
	}
	if _, err := l.Launch(t.Context(), exe, []string{"tun-helper"}); err == nil {
		t.Error("the session started a command it does not allow")
	}
}

func TestRunSessionNeedsAdministratorPrivileges(t *testing.T) {
	prev := isElevated
	t.Cleanup(func() { isElevated = prev })
	isElevated = func() bool { return false }
	if code := RunSession(nil); code != 2 {
		t.Errorf("RunSession = %d, want 2", code)
	}
}

func TestSessionCommandsAreTheHelpersAndTheService(t *testing.T) {
	want := map[string]bool{"tun-helper": true, "tproxy-elevated": true, Command: true}
	if len(sessionCommands) != len(want) {
		t.Fatalf("sessionCommands = %q", sessionCommands)
	}
	for _, c := range sessionCommands {
		if !want[c] {
			t.Errorf("sessionCommands has %q", c)
		}
	}
}
