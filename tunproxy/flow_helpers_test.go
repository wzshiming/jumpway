package tunproxy

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/internal/testutil"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/capture"
)

// ttServeFlow serves flow with handler until cancel or the end of the test; done is closed once ServeFlow returns.
func ttServeFlow(test *testing.T, handler netflow.Handler, flow *ttFlow) (cancel context.CancelFunc, done <-chan struct{}) {
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan struct{})
	go func() {
		defer close(served)
		handler.ServeFlow(ctx, flow.typed())
	}()
	test.Cleanup(func() {
		cancel()
		select {
		case <-served:
		case <-time.After(ttWait):
			test.Errorf("the flow of %v still served %v after its ctx ended", flow.client, ttWait)
		}
	})
	return cancel, served
}

// ttFlow is a captured flow recording its answer. Accept fails when refuse; else it sends to accepted, if any, and
// returns conn, or without conn a pipe for tcp, and for udp a session sending query to the target once and handing each
// datagram sent back to replies.
type ttFlow struct {
	network        string
	target, client netip.AddrPort
	refuse         bool
	conn           net.Conn
	query          []byte
	replies        chan []byte
	accepted       chan net.Conn
	rejected       atomic.Bool
}

func ttNewFlow(network, target string) *ttFlow {
	return &ttFlow{network: network, target: netip.MustParseAddrPort(target), client: ttClientAddr, query: testutil.DNSQuery()}
}

func (flow *ttFlow) accept() (net.Conn, error) {
	if flow.refuse {
		return nil, errors.ErrUnsupported
	}
	conn := flow.conn
	switch {
	case conn != nil:
	case flow.network == "tcp":
		conn, _ = net.Pipe()
	default:
		conn = &ttSessionConn{flow: flow, closed: make(chan struct{})}
	}
	select {
	case flow.accepted <- conn:
	default:
	}
	return conn, nil
}

// typed is the flow as the TCPFlow or UDPFlow of its network, which the handlers take a flow as.
func (flow *ttFlow) typed() netflow.Flow {
	return capture.NewFlow(flow.network, flow.target, flow.client, flow.accept, capture.Refuse{Reject: func() { flow.rejected.Store(true) }}).Served()
}

// ttSessionConn is the UDP session of a ttFlow: it reads the flow's query once, then blocks until closed.
type ttSessionConn struct {
	net.Conn
	flow      *ttFlow
	sent      atomic.Bool
	closed    chan struct{}
	closeOnce sync.Once
}

func (conn *ttSessionConn) ReadFrom(b []byte) (int, net.Addr, error) {
	if !conn.sent.Swap(true) {
		return copy(b, conn.flow.query), net.UDPAddrFromAddrPort(conn.flow.target), nil
	}
	<-conn.closed
	return 0, nil, net.ErrClosed
}

func (conn *ttSessionConn) WriteTo(b []byte, _ net.Addr) (int, error) {
	if conn.flow.replies == nil {
		return len(b), nil
	}
	select {
	case conn.flow.replies <- bytes.Clone(b):
		return len(b), nil
	case <-conn.closed:
		return 0, net.ErrClosed
	}
}

func (conn *ttSessionConn) Close() error {
	conn.closeOnce.Do(func() { close(conn.closed) })
	return nil
}

// ttWraps is a WrapConn recording each conn it wraps.
type ttWraps struct {
	mu      sync.Mutex
	wrapped []*ttWrappedConn
}

func (wraps *ttWraps) wrap(inner net.Conn) net.Conn {
	wraps.mu.Lock()
	defer wraps.mu.Unlock()
	wrapped := &ttWrappedConn{Conn: inner}
	wraps.wrapped = append(wraps.wrapped, wrapped)
	return wrapped
}

func (wraps *ttWraps) all() []*ttWrappedConn {
	wraps.mu.Lock()
	defer wraps.mu.Unlock()
	return slices.Clone(wraps.wrapped)
}

// ttWrappedConn is the conn ttWraps returns: the accepted conn with its datagram methods, recording Close.
type ttWrappedConn struct {
	net.Conn
	closed atomic.Bool
}

func (conn *ttWrappedConn) ReadFrom(b []byte) (int, net.Addr, error) {
	return conn.Conn.(net.PacketConn).ReadFrom(b)
}

func (conn *ttWrappedConn) WriteTo(b []byte, addr net.Addr) (int, error) {
	return conn.Conn.(net.PacketConn).WriteTo(b, addr)
}

func (conn *ttWrappedConn) Close() error {
	conn.closed.Store(true)
	return conn.Conn.Close()
}
