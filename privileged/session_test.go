package privileged

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/elevate"
	"github.com/wzshiming/elevate/helper"
)

// testHelperCommand is the command of the helpers the tests have the session start: the test binary itself, which exits
// with the code of its next argument after writing the one after to its standard error, or after a while with "wait".
const testHelperCommand = "privileged-test-helper"

func TestMain(m *testing.M) {
	if len(os.Args) >= 3 && os.Args[1] == testHelperCommand {
		if os.Args[2] == "wait" {
			time.Sleep(5 * time.Second)
			os.Exit(0)
		}
		if len(os.Args) >= 4 {
			_, _ = fmt.Fprintln(os.Stderr, os.Args[3])
		}
		code, _ := strconv.Atoi(os.Args[2])
		os.Exit(code)
	}
	if len(os.Args) >= 2 && os.Args[1] == SessionCommand {
		// The session, as JumpWay starts it, but without administrator privileges and for the helpers above.
		isElevated = func() bool { return true }
		sessionCommands = []string{testHelperCommand}
		os.Exit(RunSession(os.Args[2:]))
	}
	os.Exit(m.Run())
}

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

// testExecutable is the path of the test binary, as the session runs it.
func testExecutable(t *testing.T) string {
	t.Helper()
	exe, err := selfExecutable()
	if err != nil {
		t.Fatal(err)
	}
	return exe
}

// serveTestSession returns the connection to a session that serves on the other end of a pipe, for the test binary.
func serveTestSession(t *testing.T) net.Conn {
	t.Helper()
	client, server := net.Pipe()
	exe := testExecutable(t)
	done := make(chan error, 1)
	go func() { done <- serveSession(server, exe, []string{testHelperCommand}) }()
	t.Cleanup(func() {
		_ = client.Close()
		_ = server.Close()
		<-done
	})
	return client
}

func TestSessionReportsHowTheHelperExited(t *testing.T) {
	s := newSession(serveTestSession(t))
	exe := testExecutable(t)

	p, err := s.launch(t.Context(), exe, []string{testHelperCommand, "0"})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	if err := p.Wait(); err != nil {
		t.Errorf("Wait = %v, want nil", err)
	}

	p, err = s.launch(t.Context(), exe, []string{testHelperCommand, "3", "it failed"})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	exit, ok := errors.AsType[*elevate.ExitError](p.Wait())
	if !ok || exit.Code != 3 || exit.Stderr != "it failed" {
		t.Errorf("Wait = %v, want exit 3 saying it failed", p.Wait())
	}
	if again := p.Wait(); again != p.Wait() {
		t.Errorf("Wait again = %v", again)
	}
}

func TestSessionStartsHelpersSideBySide(t *testing.T) {
	s := newSession(serveTestSession(t))
	exe := testExecutable(t)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			p, err := s.launch(t.Context(), exe, []string{testHelperCommand, strconv.Itoa(i)})
			if err != nil {
				t.Errorf("launch %d: %v", i, err)
				return
			}
			err = p.Wait()
			if i == 0 && err != nil {
				t.Errorf("Wait %d = %v, want nil", i, err)
			}
			if exit, ok := errors.AsType[*elevate.ExitError](err); i != 0 && (!ok || exit.Code != i) {
				t.Errorf("Wait %d = %v, want exit %d", i, err, i)
			}
		})
	}
	wg.Wait()
}

func TestSessionRefusesOtherCommands(t *testing.T) {
	s := newSession(serveTestSession(t))
	_, err := s.launch(t.Context(), testExecutable(t), []string{"bogus"})
	if err == nil {
		t.Fatal("launch of another command succeeded")
	}
	if !s.alive() {
		t.Error("a refusal ended the session")
	}
}

func TestSessionRefusesOtherExecutables(t *testing.T) {
	s := newSession(serveTestSession(t))
	other := filepath.Join(t.TempDir(), "other")
	if err := os.WriteFile(other, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := s.launch(t.Context(), other, []string{testHelperCommand, "0"}); err == nil {
		t.Fatal("launch of another executable succeeded")
	}
}

func TestSessionLostFailsTheHelpersItStarted(t *testing.T) {
	conn := serveTestSession(t)
	s := newSession(conn)
	p, err := s.launch(t.Context(), testExecutable(t), []string{testHelperCommand, "wait"})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	_ = conn.Close()
	if err := p.Wait(); !errors.Is(err, errSessionLost) {
		t.Errorf("Wait = %v, want the session lost", err)
	}
	if s.alive() {
		t.Error("the session is alive after its connection closed")
	}
	if _, err := s.launch(t.Context(), testExecutable(t), []string{testHelperCommand, "0"}); !errors.Is(err, errSessionLost) {
		t.Errorf("launch on a lost session = %v, want the session lost", err)
	}
}

func TestSessionWaitEndsWithItsContext(t *testing.T) {
	s := newSession(serveTestSession(t))
	ctx, cancel := context.WithCancel(t.Context())
	p, err := s.launch(ctx, testExecutable(t), []string{testHelperCommand, "wait"})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	cancel()
	if err := p.Wait(); !errors.Is(err, context.Canceled) {
		t.Errorf("Wait = %v, want context.Canceled", err)
	}
}

// testLauncher is a sessionLauncher whose sessions serve the test binary, and counts how many it started.
func testLauncher(t *testing.T, start func(ctx context.Context) error) (*sessionLauncher, *atomic.Int32) {
	t.Helper()
	var starts atomic.Int32
	l := &sessionLauncher{start: func(ctx context.Context) (net.Conn, error) {
		starts.Add(1)
		if start != nil {
			if err := start(ctx); err != nil {
				return nil, err
			}
		}
		return serveTestSession(t), nil
	}}
	t.Cleanup(func() { _ = l.Close() })
	return l, &starts
}

func TestLauncherStartsOneSessionForEveryHelper(t *testing.T) {
	l, starts := testLauncher(t, nil)
	exe := testExecutable(t)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			p, err := l.Launch(t.Context(), exe, []string{testHelperCommand, "0"})
			if err != nil {
				t.Errorf("Launch: %v", err)
				return
			}
			if err := p.Wait(); err != nil {
				t.Errorf("Wait: %v", err)
			}
		})
	}
	wg.Wait()
	p, err := l.Launch(t.Context(), exe, []string{testHelperCommand, "0"})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	_ = p.Wait()
	if n := starts.Load(); n != 1 {
		t.Errorf("started %d sessions, want 1", n)
	}
}

func TestLauncherAsksAgainAfterADeclinedPrompt(t *testing.T) {
	var declined atomic.Bool
	l, starts := testLauncher(t, func(context.Context) error {
		if !declined.Swap(true) {
			return elevate.ErrDenied
		}
		return nil
	})
	exe := testExecutable(t)
	if _, err := l.Launch(t.Context(), exe, []string{testHelperCommand, "0"}); !errors.Is(err, elevate.ErrDenied) {
		t.Fatalf("Launch = %v, want ErrDenied", err)
	}
	p, err := l.Launch(t.Context(), exe, []string{testHelperCommand, "0"})
	if err != nil {
		t.Fatalf("Launch after the prompt was declined: %v", err)
	}
	if err := p.Wait(); err != nil {
		t.Errorf("Wait: %v", err)
	}
	if n := starts.Load(); n != 2 {
		t.Errorf("started %d sessions, want 2", n)
	}
}

func TestLauncherSharesTheOutcomeOfAStartUnderway(t *testing.T) {
	release := make(chan struct{})
	l, starts := testLauncher(t, func(context.Context) error {
		<-release
		return elevate.ErrDenied
	})
	exe := testExecutable(t)
	errs := make(chan error, 3)
	for range 3 {
		go func() {
			_, err := l.Launch(t.Context(), exe, []string{testHelperCommand, "0"})
			errs <- err
		}()
	}
	// Every call is in before the prompt is answered.
	for deadline := time.Now().Add(5 * time.Second); starts.Load() == 0 && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	for range 3 {
		if err := <-errs; !errors.Is(err, elevate.ErrDenied) {
			t.Errorf("Launch = %v, want ErrDenied", err)
		}
	}
	if n := starts.Load(); n != 1 {
		t.Errorf("put up %d prompts, want 1", n)
	}
}

func TestLauncherStartsAnotherSessionOnceOneEnded(t *testing.T) {
	l, starts := testLauncher(t, nil)
	exe := testExecutable(t)
	p, err := l.Launch(t.Context(), exe, []string{testHelperCommand, "0"})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	_ = p.Wait()
	_ = l.Close()
	p, err = l.Launch(t.Context(), exe, []string{testHelperCommand, "0"})
	if err != nil {
		t.Fatalf("Launch after the session ended: %v", err)
	}
	if err := p.Wait(); err != nil {
		t.Errorf("Wait: %v", err)
	}
	if n := starts.Load(); n != 2 {
		t.Errorf("started %d sessions, want 2", n)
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

func TestDispatchLeavesOtherCommandsAlone(t *testing.T) {
	for _, args := range [][]string{nil, {"start"}, {"install"}} {
		if _, ok := Dispatch(args); ok {
			t.Errorf("Dispatch(%q) ran it", args)
		}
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

// fakeLauncher is an elevate.Launcher that fails with err, or starts a helper that exits at once, and counts its calls.
func fakeLauncher(calls *atomic.Int32, err error) elevate.Launcher {
	return func(context.Context, string, []string) (elevate.Proc, error) {
		calls.Add(1)
		if err != nil {
			return nil, err
		}
		return doneProc{}, nil
	}
}

type doneProc struct{}

func (doneProc) Wait() error { return nil }

func TestLauncherInstallsTheServiceOnceTheSessionStartedAHelper(t *testing.T) {
	var service, session atomic.Int32
	installed := make(chan struct{}, 4)
	l := &launcher{
		service: fakeLauncher(&service, errors.New("not installed")),
		session: fakeLauncher(&session, nil),
		install: func() { installed <- struct{}{} },
	}
	for range 3 {
		if _, err := l.Launch(t.Context(), "jumpway", []string{"tun-helper"}); err != nil {
			t.Fatalf("Launch: %v", err)
		}
	}
	select {
	case <-installed:
	case <-time.After(5 * time.Second):
		t.Fatal("the service was not installed")
	}
	time.Sleep(50 * time.Millisecond)
	if n := len(installed); n != 0 {
		t.Errorf("installed the service %d more times, want once", n)
	}
	if service.Load() != 3 || session.Load() != 3 {
		t.Errorf("asked the service %d times and the session %d, want 3 each", service.Load(), session.Load())
	}
}

func TestLauncherInstallsNothingWithoutTheSession(t *testing.T) {
	for _, tc := range []struct {
		name             string
		service, session error
	}{
		{"the service started the helper", nil, nil},
		{"the prompt was declined", errors.New("not installed"), elevate.ErrDenied},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var service, session atomic.Int32
			var installs atomic.Int32
			l := &launcher{
				service: fakeLauncher(&service, tc.service),
				session: fakeLauncher(&session, tc.session),
				install: func() { installs.Add(1) },
			}
			_, err := l.Launch(t.Context(), "jumpway", []string{"tun-helper"})
			if !errors.Is(err, tc.session) && tc.service != nil {
				t.Errorf("Launch = %v, want %v", err, tc.session)
			}
			time.Sleep(50 * time.Millisecond)
			if n := installs.Load(); n != 0 {
				t.Errorf("installed the service %d times, want none", n)
			}
		})
	}
}
