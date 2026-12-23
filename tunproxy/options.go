package tunproxy

import (
	"context"
	"crypto/tls"
	"net"
	"net/netip"
	"time"

	"github.com/wzshiming/jumpway/fakeip"
	"github.com/wzshiming/jumpway/hosts"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/handler/dns"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/tun"
)

// Options configure Serve.
type Options struct {
	// Config is the device to open; its MTU and Addresses also tune the stack.
	Config tun.Config
	// Rules, unless empty, decide in their order which flows of the device Handler serves, which are let through with
	// Direct and which are refused, the sets they name those of Sets, see tun.Options.Rules; Config.Routes are then
	// those of tun.RuleRoutes for them. Empty serves every flow. Serve alone reads Rules, Sets and Direct.
	Rules []rule.Rule
	// Sets are the sets of networks the Rules name.
	Sets rule.Sets
	// Direct serves the flows the Rules let through, off the device; nil relays them with package bypass, see
	// tun.Options.Direct.
	Direct netflow.Handler
	// Open opens the device; nil means tun.Open.
	Open func(context.Context, tun.Config) (*tun.Device, error)
	// Dialer carries TCP flows, DNS and, without ListenConfig, UDP per destination.
	Dialer netflow.Dialer
	// ListenConfig, unless nil, opens each UDP session's socket.
	ListenConfig netflow.PacketListener
	// Tunnel, unless nil, reports a datagram of the transport of a VPN tunnel, given with its destination: a UDP
	// session that sends one has its socket opened by TunnelUDP from then on, in place of that of ListenConfig, so that
	// the transport of a VPN leaves the machine as it is, see udp.Split. Both are used only with ListenConfig.
	Tunnel    func(b []byte, addr net.Addr) bool
	TunnelUDP netflow.PacketListener
	// Up, unless nil, is called once with the open device before it is served.
	Up func(*tun.Device)
	// Started, unless nil, is called once with the Capture of the open device, before Up: its Update changes the routes
	// and the Rules while the flows go on.
	Started func(*Capture)
	// Reconfigure changes the routes of the open device for Capture.Update; nil means (*tun.Device).Reconfigure, which
	// a device of package elevated has its helper carry out.
	Reconfigure func(context.Context, *tun.Device, tun.Config) ([]string, error)
	// Stack chooses what terminates the TCP connections of the device, see tun.Options.Stack; empty means
	// tun.StackGVisor.
	Stack tun.Stack
	// UDPIdle ends a UDP session after this long without datagrams; 0 means 60s.
	UDPIdle time.Duration
	// DNS configures the flows to port 53, over UDP and TCP.
	DNS DNS
	// Sniff, unless nil, tells the TCP and UDP flows, but those to port 53, whose client is read before they are
	// dialled, for what it sends first to tell its protocol and the domain it asks for, see sniff.Handler: the dials of
	// such a flow have them in their ctx, as sniff.ProtocolOf and netflow.Domain read them. A flow to a fake address
	// keeps the domain of that address.
	Sniff func(ctx context.Context, f netflow.Flow) bool
	// NoIPv4 keeps IPv4 out, so that clients connect over IPv6 alone: the DNS replies come without IPv4 addresses,
	// and the flows to IPv4 addresses but those to port 53 are refused at once, see relay.RefuseFamilies.
	NoIPv4 bool
	// NoIPv6 keeps IPv6 out, so that clients connect over IPv4 alone: the DNS replies come without IPv6 addresses,
	// and the flows to IPv6 addresses but those to port 53 are refused at once, see relay.RefuseFamilies.
	NoIPv6 bool
	// WrapConn, unless nil, wraps the conn of every flow a handler accepts.
	WrapConn func(net.Conn) net.Conn
	// DNSReply, unless nil, is called with every datagram a UDP flow's client receives from port 53.
	DNSReply func(reply []byte)
	// FakeIP, with a Pool, answers the DNS queries with fake addresses and serves the flows to them, see FakeIP.
	FakeIP FakeIP
}

// FakeIP configures the fake addresses of the DNS replies, see package fakeip. The dns.Handler answers the A and AAAA
// queries with addresses of Pool, see fakeip.Pool.Middleware, after the filters of NoIPv4 and NoIPv6. The flows to
// them, which the capture is to hand to Handler whatever its rules, are decided by Rules by their domain: those of a
// capture rule go through Dialer and ListenConfig to the domain, see fakeip.DomainDialer and fakeip.PacketListener,
// those the rules let through out of the capture through Direct and DirectListenConfig to a real address of the
// domain, see fakeip.RealDialer, and those of a reject rule, or to an address no domain holds, are refused. A datagram of any UDP session to a fake address goes to a real address of its domain.
type FakeIP struct {
	Pool *fakeip.Pool
	// Rules returns the rules the flows to fake addresses are decided by, see fakeip.Rules; nil, or a nil
	// *rule.Matcher, captures them all.
	Rules func() *rule.Matcher
	// Next returns the rules of the capture the system hands on what this one lets through, the TUN behind a TPROXY
	// capture: a flow to a fake address the Rules let through is decided by them next, as it would be had it gone on,
	// for this capture took it first whatever its rules. nil, or a nil *rule.Matcher, lets it through out of the
	// capture.
	Next func() *rule.Matcher
	// Direct and DirectListenConfig relay the flows the Rules, and Next, let through out of the capture; without both
	// those flows are refused.
	Direct             netflow.Dialer
	DirectListenConfig netflow.PacketListener
	// SniffTimeout is how long a flow waits for its client to tell its protocol, when a rule matches by one; 0 means
	// 300ms.
	SniffTimeout time.Duration
}

// DNS configures the flows to port 53, over UDP and TCP, whose queries are answered; the zero value asks the server
// each was sent to over TCP through the Dialer.
type DNS struct {
	// Servers, unless empty, are asked every query instead of the addressed server, in their order: a query goes on to
	// the next when one cannot be reached, does not answer in time or answers SERVFAIL, see dns.Handler.Upstreams;
	// a query sent to a server of Direct goes on to that server when they answer NXDOMAIN or fail, see directFallback.
	Servers []dns.Upstream
	// Idle ends a DNS session after this long without queries or replies, and gives up a query unanswered for as long;
	// 0 means 10s.
	Idle time.Duration
	// Dialer, unless nil, carries the queries over TCP and TLS in place of Options.Dialer.
	Dialer netflow.Dialer
	// ListenConfig, unless nil, opens the sockets of the queries over UDP in place of Options.ListenConfig; without
	// either, they are dialled with network udp through Dialer or Options.Dialer.
	ListenConfig netflow.PacketListener
	// Direct, unless nil, tells the servers asked through DirectDialer and DirectListenConfig instead:
	// those of the local network or of the machine itself, which the far side of a way cannot reach.
	Direct func(server netip.AddrPort) bool
	// DirectDialer dials the servers of Direct out of the capture.
	DirectDialer netflow.Dialer
	// DirectListenConfig opens the sockets of the servers of Direct asked over UDP out of the capture; nil dials them
	// with DirectDialer.
	DirectListenConfig netflow.PacketListener
	// TLS, unless nil, is the base of the TLS configuration of the Servers asked over TLS, whose ServerName each sets.
	TLS *tls.Config
	// Hosts, unless nil, returns the hosts that answer the queries of the domains and the addresses they map, before
	// the fake addresses of FakeIP and the servers, see hosts.Middleware; it is called once per query, and a nil Source
	// it returns answers none.
	Hosts func() hosts.Source
}
