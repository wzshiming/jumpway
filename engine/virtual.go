package engine

import (
	"context"
	"fmt"
	"net"
	"sync"

	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/config"
)

type virtualAddr string

func (virtualAddr) Network() string { return jumpway.VirtualNetwork }

func (a virtualAddr) String() string { return config.VirtualScheme + string(a) }

// virtualNetwork pairs the virtual listeners and dialers of one App by channel name.
type virtualNetwork struct {
	mu        sync.Mutex
	listeners map[string]*virtualListener
}

type virtualListener struct {
	network *virtualNetwork
	name    string
	conns   chan net.Conn
	done    chan struct{}
	once    sync.Once
}

type virtualConn struct {
	net.Conn
	addr virtualAddr
	// client, unless nil, is the remote address of the listener's end: the client the dial was made for, so that the
	// rule listening on the channel sees the client of the rule that forwards to it, for its routes and statistics.
	client net.Addr
	// local, unless nil, is the local address of the listener's end: the address the client reached the forwarding
	// rule at, which a SOCKS5 server answers a UDP ASSOCIATE with, so that the client's datagrams reach its relay.
	local net.Addr
}

func (c virtualConn) LocalAddr() net.Addr {
	if c.local != nil {
		return c.local
	}
	return c.addr
}

func (c virtualConn) RemoteAddr() net.Addr {
	if c.client != nil {
		return c.client
	}
	return c.addr
}

func (n *virtualNetwork) Listen(name string) (net.Listener, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if _, ok := n.listeners[name]; ok {
		return nil, fmt.Errorf("virtual channel %q is already listening", name)
	}
	if n.listeners == nil {
		n.listeners = make(map[string]*virtualListener)
	}
	listener := &virtualListener{network: n, name: name, conns: make(chan net.Conn), done: make(chan struct{})}
	n.listeners[name] = listener
	return listener, nil
}

// Dial connects to the listener of the channel name; the listener's end has the client of ctx, see jumpway.ClientAddr,
// as its remote address, and the address the client connected to, see jumpway.LocalAddr, as its local one.
func (n *virtualNetwork) Dial(ctx context.Context, name string) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	n.mu.Lock()
	listener, ok := n.listeners[name]
	n.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("virtual channel %q has no listener", name)
	}
	client, server := net.Pipe()
	addr := virtualAddr(name)
	select {
	case listener.conns <- virtualConn{Conn: server, addr: addr, client: jumpway.ClientAddr(ctx), local: jumpway.LocalAddr(ctx)}:
		return virtualConn{Conn: client, addr: addr}, nil
	case <-listener.done:
		_ = client.Close()
		return nil, fmt.Errorf("virtual channel %q has no listener", name)
	case <-ctx.Done():
		_ = client.Close()
		return nil, ctx.Err()
	}
}

func (l *virtualListener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.conns:
		return conn, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *virtualListener) Close() error {
	l.once.Do(func() {
		close(l.done)
		l.network.mu.Lock()
		if l.network.listeners[l.name] == l {
			delete(l.network.listeners, l.name)
		}
		l.network.mu.Unlock()
	})
	return nil
}

func (l *virtualListener) Addr() net.Addr { return virtualAddr(l.name) }

// virtualDialer is the fixed-target dialer of a rule whose forward side is a virtual channel.
type virtualDialer struct {
	network *virtualNetwork
	name    string
}

func (d virtualDialer) DialContext(ctx context.Context, _, _ string) (net.Conn, error) {
	return d.network.Dial(ctx, d.name)
}
