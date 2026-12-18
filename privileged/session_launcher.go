package privileged

import (
	"context"
	"errors"
	"net"
	"sync"

	"github.com/wzshiming/elevate"
	"github.com/wzshiming/elevate/helper"

	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/appimage"
)

// sessionLauncher starts helpers through a session with administrator privileges that it starts, behind the prompt,
// the first time it is asked to and again only once that session ended: an elevate.Launcher, with Launch.
type sessionLauncher struct {
	// start starts a session and returns the connection to it.
	start func(ctx context.Context) (net.Conn, error)

	mu       sync.Mutex
	current  *session
	starting *sessionStart
}

// sessionStart is a start of a session underway, which the Launch calls that come meanwhile wait for.
type sessionStart struct {
	done chan struct{}
	s    *session
	err  error
}

// defaultSession is the sessionLauncher: one per JumpWay, behind the prompt of elevate.Prompt.
var defaultSession = &sessionLauncher{start: startSession}

// startSession launches this executable as SessionCommand behind the administrator prompt and returns its connection:
// the AppImage it runs from, if any, which root can run where it cannot read this process's mount of it.
func startSession(ctx context.Context) (net.Conn, error) {
	l := helper.Launcher{
		Launch: elevate.Prompt(elevate.WithPrompt(jumpway.AppName + " needs administrator privileges for the TUN and TPROXY entries; it asks once until it quits.")),
		// Empty, outside an AppImage, is this process's own executable.
		Executable: appimage.File(),
	}
	h, err := l.Start(ctx, SessionCommand, nil)
	if err != nil {
		return nil, err
	}
	return h.Conn(), nil
}

// Launch starts exe with args through the session, starting one first when none runs: the prompt the first time, and
// nothing after. It returns elevate.ErrDenied when the prompt was declined, and the errors of elevate.Launch when the
// session could not be started.
func (l *sessionLauncher) Launch(ctx context.Context, exe string, args []string) (elevate.Proc, error) {
	// The session names this executable by the AppImage it runs from, if any, as it cannot read this process's mount.
	exe = elevatable(exe)
	// A session that ends between getting it and asking it is started again, once.
	for retried := false; ; retried = true {
		s, err := l.session(ctx)
		if err != nil {
			return nil, err
		}
		p, err := s.launch(ctx, exe, args)
		if errors.Is(err, errSessionLost) && !retried && ctx.Err() == nil {
			continue
		}
		return p, err
	}
}

// session returns the running session, starting one when there is none. Calls that come while one starts wait for it,
// and share its outcome, a declined prompt among them, but for a start that its own ctx ended.
func (l *sessionLauncher) session(ctx context.Context) (*session, error) {
	for {
		l.mu.Lock()
		if s := l.current; s != nil && s.alive() {
			l.mu.Unlock()
			return s, nil
		}
		if st := l.starting; st != nil {
			l.mu.Unlock()
			select {
			case <-st.done:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			if st.err != nil && isContextError(st.err) && ctx.Err() == nil {
				// The ctx of the call that started it ended, not this one's.
				continue
			}
			return st.s, st.err
		}
		st := &sessionStart{done: make(chan struct{})}
		l.starting = st
		l.mu.Unlock()

		conn, err := l.start(ctx)
		if err == nil {
			st.s = newSession(conn)
		}
		st.err = err
		l.mu.Lock()
		l.starting = nil
		if err == nil {
			l.current = st.s
		}
		l.mu.Unlock()
		close(st.done)
		return st.s, st.err
	}
}

// Close ends the running session, which ends with JumpWay otherwise; the helpers it started keep running.
func (l *sessionLauncher) Close() error {
	l.mu.Lock()
	s := l.current
	l.current = nil
	l.mu.Unlock()
	if s == nil {
		return nil
	}
	return s.close()
}

// isContextError reports whether err is the end of a context: its cancellation or its deadline.
func isContextError(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}
