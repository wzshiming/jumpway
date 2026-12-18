package privileged

import (
	"net"
	"slices"
	"sync"
	"syscall"
	"time"
)

// idleTimeout is how long a service started on demand runs with no helper running and no connection coming before it
// stops: the service manager, or JumpWay on Windows, starts it again for the next helper.
const idleTimeout = 10 * time.Second

// idleCheck is how often a service started on demand checks whether it is idle; tests shorten it.
var idleCheck = time.Second

// idleListener is a listener that tells how long it has been idle: since it accepted its last connection, once every
// connection it accepted is closed. The broker keeps the connection of a helper open until the helper exits, so a
// listener that is idle has no helper running.
type idleListener struct {
	net.Listener

	mu sync.Mutex
	// open are the connections accepted that may still be open.
	open []syscall.RawConn
	// last is when the last connection was accepted, or when the listener was made before any.
	last time.Time
	now  func() time.Time
}

func newIdleListener(ln net.Listener) *idleListener {
	return &idleListener{Listener: ln, last: time.Now(), now: time.Now}
}

// Accept accepts a connection and keeps track of it. The connection itself is returned, not one wrapping it: the
// broker reads the credentials of the peer from it.
func (l *idleListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return c, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.last = l.now()
	if sc, ok := c.(syscall.Conn); ok {
		if rc, err := sc.SyscallConn(); err == nil {
			l.open = append(l.open, rc)
		}
	}
	return c, nil
}

// idleFor returns how long the listener has been idle, zero while a connection is open.
func (l *idleListener) idleFor() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.open = slices.DeleteFunc(l.open, isClosed)
	if len(l.open) != 0 {
		return 0
	}
	return l.now().Sub(l.last)
}

// isClosed reports whether the connection of rc was closed: a closed connection refuses to run anything on its
// descriptor.
func isClosed(rc syscall.RawConn) bool {
	return rc.Control(func(uintptr) {}) != nil
}
