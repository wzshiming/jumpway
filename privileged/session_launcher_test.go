package privileged

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/elevate"
)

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
