// Package tunproxy serves the TCP and UDP flows a TUN device or a packet filter (tproxy) captures through a dialer and a UDP listen config.
package tunproxy

import (
	"cmp"
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/flags"
	"github.com/wzshiming/netflow/handler/dns"
	"github.com/wzshiming/netflow/handler/tcp"
	"github.com/wzshiming/netflow/handler/udp"
	"github.com/wzshiming/netflow/relay"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/netflow/sniff"
	"github.com/wzshiming/tun"
	"github.com/wzshiming/tun/bypass"
	"golang.org/x/net/dns/dnsmessage"
)

// BypassPrefixes keeps the entries of a NO_PROXY-style list that are IPs or CIDRs, as routes cannot match hostnames.
func BypassPrefixes(list []string) []netip.Prefix {
	var prefixes []netip.Prefix
	for _, entry := range list {
		if prefix, err := flags.ParsePrefix(entry); err == nil {
			prefixes = append(prefixes, prefix)
		}
	}
	return prefixes
}

// Options configure Serve.
type Options struct {
	// Config is the device to open; its MTU and Addresses also tune the stack.
	Config tun.Config
	// Rules, unless empty, decide in their order which flows of the device Handler serves, which are let through with Direct
	// and which are refused, the sets they name those of Sets, see tun.Options.Rules; Config.Routes are then those of
	// tun.RuleRoutes for them. Empty serves every flow. Serve alone reads Rules, Sets and Direct.
	Rules []rule.Rule
	// Sets are the sets of networks the Rules name.
	Sets rule.Sets
	// Direct serves the flows the Rules let through, off the device; nil relays them with package bypass, see tun.Options.Direct.
	Direct netflow.Handler
	// Open opens the device; nil means tun.Open.
	Open func(context.Context, tun.Config) (*tun.Device, error)
	// Dialer carries TCP flows, DNS and, without ListenConfig, UDP per destination.
	Dialer netflow.Dialer
	// ListenConfig, unless nil, opens each UDP session's socket.
	ListenConfig netflow.PacketListener
	// TunnelUDP, unless nil, opens the socket of a UDP session once it sends a datagram of a VPN tunnel, WireGuard or
	// the disco of Tailscale, in place of that of ListenConfig: the transport of a VPN leaves the machine as it is.
	// It is used only with ListenConfig.
	TunnelUDP netflow.PacketListener
	// Up, unless nil, is called once with the open device before it is served.
	Up func(*tun.Device)
	// Started, unless nil, is called once with the Capture of the open device, before Up: its Update changes the routes
	// and the Rules while the flows go on.
	Started func(*Capture)
	// Reconfigure changes the routes of the open device for Capture.Update; nil means (*tun.Device).Reconfigure, which
	// a device of package elevated has its helper carry out.
	Reconfigure func(context.Context, *tun.Device, tun.Config) ([]string, error)
	// Stack chooses what terminates the TCP connections of the device, see tun.Options.Stack; empty means tun.StackGVisor.
	Stack tun.Stack
	// UDPIdle ends a UDP session after this long without datagrams; 0 means 60s.
	UDPIdle time.Duration
	// DNS configures the flows to port 53, over UDP and TCP.
	DNS DNS
	// NoIPv4 keeps IPv4 out, so that clients connect over IPv6 alone: the DNS replies, over DNS over TCP or, with
	// DNS.AsUDP, as the datagrams and TCP messages from port 53 they pass through, come without
	// IPv4 addresses, and the flows to IPv4 addresses but those to port 53 are refused at once, see relay.RefuseFamilies.
	NoIPv4 bool
	// NoIPv6 keeps IPv6 out, so that clients connect over IPv4 alone: the DNS replies, over DNS over TCP or, with
	// DNS.AsUDP, as the datagrams and TCP messages from port 53 they pass through, come without
	// IPv6 addresses, and the flows to IPv6 addresses but those to port 53 are refused at once, see relay.RefuseFamilies.
	NoIPv6 bool
	// WrapConn, unless nil, wraps the conn of every flow a handler accepts.
	WrapConn func(net.Conn) net.Conn
	// DNSReply, unless nil, is called with every datagram a UDP flow's client receives from port 53, in either DNS mode.
	DNSReply func(reply []byte)
	// SniffDomains reads the first bytes of the TCP connections but DNS for the domain their client asks for, the server
	// name of TLS or the Host of HTTP, which the ctx of the Dialer then carries, see netflow.Domain, so that the routes
	// match it; a flow the capture rules sniffed already is not read again.
	SniffDomains bool
}

// DNS configures the flows to port 53, over UDP and TCP; the zero value relays them as DNS over TCP through the Dialer.
type DNS struct {
	// AsUDP serves port 53 like any other port, over UDP and TCP, instead of relaying it as DNS over TCP.
	AsUDP bool
	// Servers, unless empty, are asked every query instead of the addressed server, in their order: a query goes on to
	// the next when one cannot be reached, does not answer in time or answers SERVFAIL, see dns.Handler.Upstreams;
	// a query sent to a server of Direct goes on to that server when they answer NXDOMAIN or fail, see directFallback.
	Servers []DNSServer
	// Idle ends a DNS session after this long without queries or replies, and gives up a query unanswered for as long; 0 means 10s.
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
	// DirectListenConfig opens the sockets of the servers of Direct asked over UDP out of the capture; nil dials them with DirectDialer.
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
	// ServerName, over TLS, is the name the certificate of the server is verified for and sent as SNI; empty means the host of Address.
	ServerName string
}

// upstream is how a dns.Handler names s among its Upstreams, and dnsDial finds it: its Address over TCP, as the
// addressed servers are, and a URL otherwise.
func (s DNSServer) upstream() string {
	switch s.Protocol {
	case DNSOverUDP:
		return "udp://" + s.Address
	case DNSOverTLS:
		name := "tls://" + s.Address
		if s.ServerName != "" {
			name += "?sni=" + url.QueryEscape(s.ServerName)
		}
		return name
	}
	return s.Address
}

// tlsConfig is the TLS configuration of s, a server asked over TLS, on base unless nil.
func (s DNSServer) tlsConfig(base *tls.Config) *tls.Config {
	config := &tls.Config{MinVersion: tls.VersionTLS12}
	if base != nil {
		config = base.Clone()
	}
	config.ServerName = s.ServerName
	if config.ServerName == "" {
		config.ServerName, _, _ = net.SplitHostPort(s.Address)
	}
	return config
}

// Serve opens the device and serves Handler on it until ctx ends or the device fails.
// The Rules decide the flows as tun.Options.Rules says, but from the Capture handed to Started, whose Update changes them.
func Serve(ctx context.Context, opts Options) error {
	open := opts.Open
	if open == nil {
		open = tun.Open
	}
	dev, err := open(ctx, opts.Config)
	if err != nil {
		return err
	}
	c := &Capture{dev: dev, reconfigure: opts.Reconfigure}
	if err := c.setRules(opts.Rules, opts.Sets); err != nil {
		dev.Close()
		return err
	}
	direct := opts.Direct
	if direct == nil {
		// As tun.Serve does for the *Device of Open: package bypass, following its routes.
		direct = DirectHandler(bypass.NewDialer(dev.Routes), bypass.NewListenConfig(dev.Routes))
	}
	handler := &rule.Handler{Matcher: c.matcher.Load, Capture: Handler(opts), Pass: direct}
	if opts.Started != nil {
		opts.Started(c)
	}
	if opts.Up != nil {
		opts.Up(dev)
	}
	return tun.Serve(ctx, dev, handler, tun.Options{MTU: opts.Config.MTU, Stack: opts.Stack})
}

// Capture is the device Serve serves, whose routes and rules change while its flows go on, see Update.
type Capture struct {
	dev         *tun.Device
	reconfigure func(context.Context, *tun.Device, tun.Config) ([]string, error)
	// mu orders the calls of Update.
	mu sync.Mutex
	// matcher holds the rules the flows are decided by; nil serves every flow by the handler.
	matcher atomic.Pointer[rule.Matcher]
}

// Device is the device Serve opened.
func (c *Capture) Device() *tun.Device { return c.dev }

// Update reconfigures the device with cfg, whose name and platform settings have to be those it was opened with, see
// tun.Device.Reconfigure, and then decides the flows that come next by rules and sets; the flows already served go on.
// When it fails the rules stay those of before, while the device keeps what Reconfigure changed of it so far.
func (c *Capture) Update(ctx context.Context, cfg tun.Config, rules []rule.Rule, sets rule.Sets) (warnings []string, err error) {
	if len(rules) != 0 {
		if err := rule.Check(rules, sets); err != nil {
			return nil, fmt.Errorf("tun: %w", err)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	reconfigure := c.reconfigure
	if reconfigure == nil {
		reconfigure = func(ctx context.Context, dev *tun.Device, cfg tun.Config) ([]string, error) {
			return dev.Reconfigure(ctx, cfg)
		}
	}
	warnings, err = reconfigure(ctx, c.dev, cfg)
	if err != nil {
		return warnings, err
	}
	return warnings, c.setRules(rules, sets)
}

// setRules decides the flows by rules and sets, or hands every flow to the handler without rules, as tun.Serve does.
func (c *Capture) setRules(rules []rule.Rule, sets rule.Sets) error {
	if len(rules) == 0 {
		c.matcher.Store(nil)
		return nil
	}
	if err := rule.Check(rules, sets); err != nil {
		return fmt.Errorf("tun: %w", err)
	}
	c.matcher.Store(rule.NewMatcher(rules, sets))
	return nil
}

// DirectHandler relays each TCP connection with dialer and each UDP flow from a socket of listen, as the flows the rules let
// through are, see Options.Direct.
func DirectHandler(dialer netflow.Dialer, listen netflow.PacketListener) netflow.Handler {
	m := netflow.NewServeMux()
	m.Handle("tcp", "", &tcp.Handler{DialContext: dialer.DialContext})
	m.Handle("udp", "", &udp.Handler{ListenPacket: listen.ListenPacket})
	return m
}

// Handler relays flows as opts says: TCP and DNS through Dialer, other UDP via ListenConfig if set; Config, Open and Up are unused.
func Handler(opts Options) netflow.Handler {
	// A nil dial is the zero net.Dialer to every handler.
	var dial netflow.DialFunc
	if opts.Dialer != nil {
		dial = opts.Dialer.DialContext
	}
	m := netflow.NewServeMux()
	var tcpHandler netflow.Handler = &tcp.Handler{DialContext: dial}
	if opts.SniffDomains {
		tcpHandler = &sniff.Handler{Handler: tcpHandler}
	}
	m.Handle("tcp", "", tcpHandler)
	if !opts.DNS.AsUDP {
		handler := &dns.Handler{DialContext: dnsDial(opts), IdleTimeout: opts.DNS.Idle}
		for _, server := range opts.DNS.Servers {
			handler.Upstreams = append(handler.Upstreams, server.upstream())
		}
		if opts.NoIPv4 {
			handler.Middleware = append(handler.Middleware, dns.FilterA(nil))
		}
		if opts.NoIPv6 {
			handler.Middleware = append(handler.Middleware, dns.FilterAAAA(nil))
		}
		if len(opts.DNS.Servers) != 0 && opts.DNS.Direct != nil {
			// Innermost, so that the filters see the reply it settles on.
			handler.Middleware = append(handler.Middleware, directFallback(opts.DNS.Direct))
		}
		// Over TCP as well: a client that gets no answer over UDP, or a truncated one, asks again over TCP, which
		// would otherwise reach the server unfiltered.
		m.Handle("udp", ":53", handler)
		m.Handle("tcp", ":53", handler)
	}
	handler := &udp.Handler{DialContext: dial, IdleTimeout: opts.UDPIdle}
	if opts.ListenConfig != nil {
		listen := opts.ListenConfig
		if opts.TunnelUDP != nil {
			listen = udp.SplitTunnels(listen, opts.TunnelUDP)
		}
		handler.ListenPacket = listen.ListenPacket
	}
	m.Handle("udp", "", handler)
	var served netflow.Handler = m
	// In udp mode the DNS replies pass through as any other datagram or stream, so the addresses of a family left out
	// are taken out of them on their way to the client, as the dns.Handler of DNS over TCP does.
	var filter func([]byte) []byte
	if opts.DNS.AsUDP {
		filter = familyFilter(opts.NoIPv4, opts.NoIPv6)
	}
	if opts.WrapConn != nil || opts.DNSReply != nil || filter != nil {
		served = netflow.WrapConnHandler(m, func(f netflow.Flow, conn net.Conn) net.Conn {
			if opts.WrapConn != nil {
				conn = opts.WrapConn(conn)
			}
			if opts.DNSReply != nil && f.Network() == "udp" {
				if packet, ok := conn.(net.PacketConn); ok {
					conn = dnsReplyConn{Conn: conn, packet: packet, reply: opts.DNSReply}
				}
			}
			// Outermost, so that DNSReply sees the replies as the client gets them.
			if filter != nil {
				conn = filterDNSReplies(f, conn, filter)
			}
			return conn
		})
	}
	if opts.NoIPv4 || opts.NoIPv6 {
		served = relay.RefuseFamilies(served, opts.NoIPv4, opts.NoIPv6)
	}
	return served
}

// dnsReplyConn is a UDP session that hands reply each datagram it writes from port 53.
type dnsReplyConn struct {
	net.Conn
	packet net.PacketConn
	reply  func([]byte)
}

func (c dnsReplyConn) ReadFrom(p []byte) (int, net.Addr, error) {
	return c.packet.ReadFrom(p)
}

func (c dnsReplyConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	if addr != nil {
		if _, port, err := net.SplitHostPort(addr.String()); err == nil && port == "53" {
			c.reply(p)
		}
	}
	return c.packet.WriteTo(p, addr)
}

// directFallback asks the server a query was sent to, when direct names it, once the upstreams answered NXDOMAIN, gave
// no reply or failed: a server of the LAN, a VPN or the machine itself knows names the global server does not, such as
// those MagicDNS of Tailscale answers at 100.100.100.100, while every other name keeps the answer of the global server.
func directFallback(direct func(netip.AddrPort) bool) dns.Middleware {
	return func(next dns.Resolver) dns.Resolver {
		return dns.ResolverFunc(func(ctx context.Context, q *dns.Query) ([]byte, error) {
			server, err := netip.ParseAddrPort(q.Server)
			if err != nil || !direct(netip.AddrPortFrom(server.Addr().Unmap(), server.Port())) || slices.Equal(q.Upstreams, []string{q.Server}) {
				return next.Resolve(ctx, q)
			}
			reply, err := next.Resolve(ctx, q)
			if err == nil && reply != nil && !nxdomain(reply) {
				return reply, nil
			}
			if ctx.Err() != nil {
				return reply, err
			}
			addressed := *q
			addressed.Upstreams = []string{q.Server}
			if local, localErr := next.Resolve(ctx, &addressed); localErr == nil && local != nil {
				return local, nil
			}
			return reply, err
		})
	}
}

// nxdomain reports whether reply is a DNS reply of NXDOMAIN.
func nxdomain(reply []byte) bool {
	var p dnsmessage.Parser
	header, err := p.Start(reply)
	return err == nil && header.RCode == dnsmessage.RCodeNameError
}

// dnsDial dials the upstreams of the dns.Handler of opts, which it names as DNSServer.upstream does: over TCP through
// DNS.Dialer or else Dialer, over TLS so with the TLS handshake on within DNS.Idle, and over UDP from a socket of
// DNS.ListenConfig or else ListenConfig; a server DNS.Direct names goes through DNS.DirectDialer and DNS.DirectListenConfig.
func dnsDial(opts Options) netflow.DialFunc {
	options := opts.DNS
	through := cmp.Or(options.Dialer, opts.Dialer)
	direct := func(address string) bool {
		if options.Direct == nil || options.DirectDialer == nil {
			return false
		}
		server, err := netip.ParseAddrPort(address)
		return err == nil && options.Direct(server)
	}
	tcp := func(ctx context.Context, network, address string) (net.Conn, error) {
		switch {
		case direct(address):
			return options.DirectDialer.DialContext(ctx, network, address)
		case through != nil:
			return through.DialContext(ctx, network, address)
		}
		var dialer net.Dialer
		return dialer.DialContext(ctx, network, address)
	}
	idle := cmp.Or(options.Idle, 10*time.Second)
	servers := make(map[string]DNSServer)
	for _, server := range options.Servers {
		servers[server.upstream()] = server
	}
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		server, ok := servers[address]
		if !ok {
			// A server a query was sent to.
			return tcp(ctx, network, address)
		}
		switch server.Protocol {
		case DNSOverUDP:
			listen := cmp.Or(options.ListenConfig, opts.ListenConfig)
			if direct(server.Address) {
				listen = options.DirectListenConfig
			}
			retry := func(ctx context.Context, query []byte) ([]byte, error) {
				return exchangeTCP(ctx, tcp, server.Address, query, idle)
			}
			return dialUDP(ctx, listen, func(ctx context.Context, address string) (net.Conn, error) {
				return tcp(ctx, "udp", address)
			}, server.Address, retry)
		case DNSOverTLS:
			conn, err := tcp(ctx, network, server.Address)
			if err != nil {
				return nil, err
			}
			tlsConn := tls.Client(conn, server.tlsConfig(options.TLS))
			// The deadline bounds a handshake the server leaves hanging, which a conn may not end with ctx.
			conn.SetDeadline(time.Now().Add(idle))
			if err := tlsConn.HandshakeContext(ctx); err != nil {
				conn.Close()
				return nil, fmt.Errorf("dns over tls to %s: %w", server.Address, err)
			}
			conn.SetDeadline(time.Time{})
			return tlsConn, nil
		}
		return tcp(ctx, network, server.Address)
	}
}
