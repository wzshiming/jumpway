package privileged

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wzshiming/elevate"
	"github.com/wzshiming/elevate/helper"

	"github.com/wzshiming/jumpway"
)

// SessionCommand is the subcommand of jumpway that runs the session: `jumpway privileged-session <where to connect>`,
// which JumpWay starts behind the administrator prompt, once, the first time it needs the privileges.
const SessionCommand = "privileged-session"

// sessionCommands are what the session starts: the helpers of the TUN and TPROXY entries, and the privileged service's
// install and remove, so that ticking or unticking Keep Administrator Authorization asks for nothing more either.
var sessionCommands = append([]string{Command}, helperCommands...)

// errSessionLost reports that the session ended, or its connection broke, before it answered.
var errSessionLost = errors.New("privileged: lost the privileged session")

// sessionRequest asks the session to start its executable, which has to be Exe, with Args.
type sessionRequest struct {
	ID   uint64   `json:"id"`
	Exe  string   `json:"exe"`
	Args []string `json:"args"`
}

// sessionReply answers the sessionRequest of ID: first whether its helper Started, or the Error why not, then, once it
// started, that it Exited, with its Code and the end of its Stderr.
type sessionReply struct {
	ID      uint64 `json:"id"`
	Started bool   `json:"started,omitempty"`
	Error   string `json:"error,omitempty"`
	Exited  bool   `json:"exited,omitempty"`
	Code    int    `json:"code,omitempty"`
	Stderr  string `json:"stderr,omitempty"`
}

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

// startSession launches this executable as SessionCommand behind the administrator prompt and returns its connection.
func startSession(ctx context.Context) (net.Conn, error) {
	l := helper.Launcher{Launch: elevate.Prompt(elevate.WithPrompt(jumpway.AppName + " needs administrator privileges for the TUN and TPROXY entries; it asks once until it quits."))}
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

func isContextError(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// session is the connection to a running session, which starts a helper for each request sent on it.
type session struct {
	conn net.Conn

	wmu sync.Mutex
	enc *json.Encoder

	mu      sync.Mutex
	nextID  uint64
	pending map[uint64]*sessionProc
	// done closes once the connection broke; err then says why.
	done chan struct{}
	err  error
}

// newSession serves the replies of the session at the other end of conn.
func newSession(conn net.Conn) *session {
	s := &session{conn: conn, enc: json.NewEncoder(conn), pending: map[uint64]*sessionProc{}, done: make(chan struct{})}
	go s.read()
	return s
}

func (s *session) alive() bool {
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

func (s *session) close() error {
	err := s.conn.Close()
	<-s.done
	return err
}

// read dispatches each reply to the helper it is about until the connection breaks, then fails every helper waiting.
func (s *session) read() {
	dec := json.NewDecoder(s.conn)
	var err error
	for {
		var r sessionReply
		if err = dec.Decode(&r); err != nil {
			break
		}
		s.mu.Lock()
		p := s.pending[r.ID]
		if r.Exited || !r.Started {
			delete(s.pending, r.ID)
		}
		s.mu.Unlock()
		if p != nil {
			p.reply(r)
		}
	}
	if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
		err = errSessionLost
	} else {
		err = fmt.Errorf("%w: %w", errSessionLost, err)
	}
	s.mu.Lock()
	s.err = err
	pending := s.pending
	s.pending = nil
	s.mu.Unlock()
	close(s.done)
	for _, p := range pending {
		p.lost(err)
	}
}

// launch asks the session to start exe with args and returns once it started, as broker.Client.Launch does.
func (s *session) launch(ctx context.Context, exe string, args []string) (elevate.Proc, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p := &sessionProc{ctx: ctx, started: make(chan error, 1), done: make(chan struct{})}
	s.mu.Lock()
	if s.pending == nil {
		s.mu.Unlock()
		return nil, s.err
	}
	s.nextID++
	id := s.nextID
	s.pending[id] = p
	s.mu.Unlock()

	s.wmu.Lock()
	_ = s.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	err := s.enc.Encode(sessionRequest{ID: id, Exe: exe, Args: args})
	_ = s.conn.SetWriteDeadline(time.Time{})
	s.wmu.Unlock()
	if err != nil {
		// What the session got of the request is unknown: it is lost for good.
		_ = s.conn.Close()
		<-s.done
		return nil, s.err
	}

	select {
	case err := <-p.started:
		if err != nil {
			return nil, err
		}
		return p, nil
	case <-ctx.Done():
		// The helper may start all the same; it finds nobody to connect back to, and its exit is dropped.
		s.mu.Lock()
		if s.pending != nil {
			delete(s.pending, id)
		}
		s.mu.Unlock()
		return nil, ctx.Err()
	}
}

// sessionProc is a helper the session started.
type sessionProc struct {
	ctx     context.Context
	started chan error
	// running is set once the session said the helper started.
	running atomic.Bool
	// done closes once the session reported how the helper exited, or was lost; err then holds the outcome.
	done chan struct{}
	err  error
	once sync.Once
	res  error
}

// reply takes in a reply of the session about the helper.
func (p *sessionProc) reply(r sessionReply) {
	switch {
	case r.Exited:
		if r.Code != 0 {
			p.err = &elevate.ExitError{Code: r.Code, Stderr: r.Stderr}
		}
		close(p.done)
	case r.Started:
		p.running.Store(true)
		p.started <- nil
	default:
		p.started <- fmt.Errorf("privileged: the privileged session did not start the helper: %s", r.Error)
	}
}

// lost ends the helper's wait, or its start's, with err.
func (p *sessionProc) lost(err error) {
	if !p.running.Load() {
		p.started <- err
		return
	}
	p.err = fmt.Errorf("%w before the helper exited", err)
	close(p.done)
}

// Wait returns nil once the helper exited with code 0, an *elevate.ExitError for another code, and ctx.Err() as soon
// as the ctx of the launch is done before it exits; later calls return what the first one did.
func (p *sessionProc) Wait() error {
	p.once.Do(func() {
		select {
		case <-p.done:
			p.res = p.err
		case <-p.ctx.Done():
			select {
			case <-p.done:
				p.res = p.err
			default:
				p.res = p.ctx.Err()
			}
		}
	})
	return p.res
}
