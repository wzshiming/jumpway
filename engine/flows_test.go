package engine

import (
	"net"
	"net/netip"
	"sync"
	"sync/atomic"

	"golang.org/x/net/dns/dnsmessage"
)

// ttFlowClient is the source every fake flow comes from, which a handler never rejects.
type ttFlowClient struct{}

func (ttFlowClient) Client() netip.AddrPort { return netip.MustParseAddrPort("198.18.0.2:50000") }
func (ttFlowClient) Reject()                {}

// ttDNSFlow is a TUN's UDP flow to a DNS server whose session sends one query, then waits until closed.
type ttDNSFlow struct {
	ttFlowClient
	target netip.AddrPort
	sent   atomic.Bool
	closed chan struct{}
	once   sync.Once
	net.Conn
}

func ttNewDNSFlow(target string) *ttDNSFlow {
	return &ttDNSFlow{target: netip.MustParseAddrPort(target), closed: make(chan struct{})}
}

func (flow *ttDNSFlow) Network() string           { return "udp" }
func (flow *ttDNSFlow) Target() netip.AddrPort    { return flow.target }
func (flow *ttDNSFlow) Accept() (net.Conn, error) { return flow, nil }

func (flow *ttDNSFlow) ReadFrom(p []byte) (int, net.Addr, error) {
	if !flow.sent.Swap(true) {
		return copy(p, ttDNSQuery()), net.UDPAddrFromAddrPort(flow.target), nil
	}
	<-flow.closed
	return 0, nil, net.ErrClosed
}

func (flow *ttDNSFlow) Close() error {
	flow.once.Do(func() { close(flow.closed) })
	return nil
}

func (flow *ttDNSFlow) WriteTo(p []byte, _ net.Addr) (int, error) { return len(p), nil }

// ttTCPFlow is a TUN's TCP flow from 198.18.0.2:50000 to target, which Accept answers with conn.
type ttTCPFlow struct {
	ttFlowClient
	target netip.AddrPort
	conn   net.Conn
}

func (flow *ttTCPFlow) Network() string           { return "tcp" }
func (flow *ttTCPFlow) Target() netip.AddrPort    { return flow.target }
func (flow *ttTCPFlow) Accept() (net.Conn, error) { return flow.conn, nil }

// ttUDPFlow is a TUN's UDP session from 198.18.0.2:50000 sending a datagram to each target, then waiting until closed; replies gets each reply's source.
type ttUDPFlow struct {
	ttFlowClient
	net.Conn
	targets []netip.AddrPort
	sent    atomic.Int32
	replies chan net.Addr
	closed  chan struct{}
	once    sync.Once
}

func ttNewUDPFlow(targets ...string) *ttUDPFlow {
	flow := &ttUDPFlow{replies: make(chan net.Addr, len(targets)), closed: make(chan struct{})}
	for _, target := range targets {
		flow.targets = append(flow.targets, netip.MustParseAddrPort(target))
	}
	return flow
}

func (flow *ttUDPFlow) Network() string           { return "udp" }
func (flow *ttUDPFlow) Target() netip.AddrPort    { return flow.targets[0] }
func (flow *ttUDPFlow) Accept() (net.Conn, error) { return flow, nil }

func (flow *ttUDPFlow) ReadFrom(p []byte) (int, net.Addr, error) {
	if index := int(flow.sent.Add(1)) - 1; index < len(flow.targets) {
		return copy(p, "datagram"), net.UDPAddrFromAddrPort(flow.targets[index]), nil
	}
	<-flow.closed
	return 0, nil, net.ErrClosed
}

func (flow *ttUDPFlow) Close() error {
	flow.once.Do(func() { close(flow.closed) })
	return nil
}

func (flow *ttUDPFlow) WriteTo(p []byte, addr net.Addr) (int, error) {
	select {
	case flow.replies <- addr:
		return len(p), nil
	case <-flow.closed:
		return 0, net.ErrClosed
	}
}

// ttDNSQuery is a well-formed DNS query for example.com A, which the DNS handler asks upstream; one that does not parse it answers itself.
func ttDNSQuery() []byte {
	question := dnsmessage.Question{Name: dnsmessage.MustNewName("example.com."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}
	query, err := (&dnsmessage.Message{Header: dnsmessage.Header{ID: 0x4242, RecursionDesired: true}, Questions: []dnsmessage.Question{question}}).Pack()
	if err != nil {
		panic(err)
	}
	return query
}
