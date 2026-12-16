package tunproxy

import (
	"context"
	"crypto/tls"
	"net"
	"net/netip"
	"time"

	"github.com/wzshiming/netflow"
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
	// NoIPv4 keeps IPv4 out, so that clients connect over IPv6 alone: the DNS replies, over DNS over TCP or, with
	// DNS.AsUDP, as the datagrams and TCP messages from port 53 they pass through, come without IPv4 addresses, and the
	// flows to IPv4 addresses but those to port 53 are refused at once, see relay.RefuseFamilies.
	NoIPv4 bool
	// NoIPv6 keeps IPv6 out, so that clients connect over IPv4 alone: the DNS replies, over DNS over TCP or, with
	// DNS.AsUDP, as the datagrams and TCP messages from port 53 they pass through, come without IPv6 addresses, and the
	// flows to IPv6 addresses but those to port 53 are refused at once, see relay.RefuseFamilies.
	NoIPv6 bool
	// WrapConn, unless nil, wraps the conn of every flow a handler accepts.
	WrapConn func(net.Conn) net.Conn
	// DNSReply, unless nil, is called with every datagram a UDP flow's client receives from port 53, in either DNS
	// mode.
	DNSReply func(reply []byte)
}

// DNS configures the flows to port 53, over UDP and TCP; the zero value relays them as DNS over TCP through the Dialer.
type DNS struct {
	// AsUDP serves port 53 like any other port, over UDP and TCP, instead of relaying it as DNS over TCP.
	AsUDP bool
	// Servers, unless empty, are asked every query instead of the addressed server, in their order: a query goes on to
	// the next when one cannot be reached, does not answer in time or answers SERVFAIL, see dns.Handler.Upstreams;
	// a query sent to a server of Direct goes on to that server when they answer NXDOMAIN or fail, see directFallback.
	Servers []DNSServer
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
}

// DNS server protocols.
const (
	DNSOverUDP = "udp"
	DNSOverTCP = "tcp"
	DNSOverTLS = "tls"
)

// DNSServer is a server of DNS.Servers.
type DNSServer struct {
	// Address is the host:port asked; a server asked over UDP is an IP.
	Address string
	// Protocol is DNSOverUDP, DNSOverTCP or DNSOverTLS; empty means DNSOverTCP.
	Protocol string
	// ServerName, over TLS, is the name the certificate of the server is verified for and sent as SNI; empty means the
	// host of Address.
	ServerName string
}
