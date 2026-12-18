package privileged

import (
	"net"
	"testing"
	"time"
)

func TestIdleListenerIsIdleOnceItsConnectionsClose(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l := newIdleListener(ln)
	l.last, l.now = now, func() time.Time { return now }

	now = now.Add(time.Minute)
	if got := l.idleFor(); got != time.Minute {
		t.Fatalf("idle for %v before any connection, want 1m", got)
	}

	client, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	conn, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	if got := l.idleFor(); got != 0 {
		t.Fatalf("idle for %v while a connection is open, want 0", got)
	}

	// The client closing its end leaves the listener busy: the broker closes the connection once the helper exited.
	_ = client.Close()
	if got := l.idleFor(); got != 0 {
		t.Fatalf("idle for %v while the broker holds the connection, want 0", got)
	}
	_ = conn.Close()
	if got := l.idleFor(); got != time.Hour {
		t.Fatalf("idle for %v once the connection closed, want 1h since it was accepted", got)
	}
}
