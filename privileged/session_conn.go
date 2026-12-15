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
)

// errSessionLost reports that the session ended, or its connection broke, before it answered.
var errSessionLost = errors.New("privileged: lost the privileged session")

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
	_ = s.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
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
