package privileged

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/elevate"
)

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
