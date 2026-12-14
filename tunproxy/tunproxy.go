// Package tunproxy serves the TCP and UDP flows a TUN device or a packet filter (tproxy) captures through a dialer and a UDP listen config.
package tunproxy

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"time"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/handler/dns"
	"github.com/wzshiming/netflow/handler/tcp"
	"github.com/wzshiming/netflow/handler/udp"
	"github.com/wzshiming/tun"
	"golang.org/x/net/dns/dnsmessage"
)

// BypassPrefixes keeps the entries of a NO_PROXY-style list that are IPs or CIDRs, as routes cannot match hostnames.
func BypassPrefixes(list []string) []netip.Prefix {
	var prefixes []netip.Prefix
	for _, entry := range list {
		if prefix, err := netip.ParsePrefix(entry); err == nil {
			prefixes = append(prefixes, prefix)
		} else if addr, err := netip.ParseAddr(entry); err == nil {
			prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
		}
	}
	return prefixes
}

// Options configure Serve.
type Options struct {
	// Config is the device to open; its MTU and Addresses also tune the stack.
	Config tun.Config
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
	// UDPIdle ends a UDP session after this long without datagrams; 0 means 60s.
	UDPIdle time.Duration
	// DNS configures the flows to port 53, over UDP and TCP.
	DNS DNS
	// NoIPv4 keeps IPv4 out, so that clients connect over IPv6 alone: the DNS queries, unless DNS.AsUDP, are answered
	// without IPv4 addresses, and the flows to IPv4 addresses but those to port 53 are refused at once, see refuseFamilies.
	NoIPv4 bool
	// NoIPv6 keeps IPv6 out, so that clients connect over IPv4 alone: the DNS queries, unless DNS.AsUDP, are answered
	// without IPv6 addresses, and the flows to IPv6 addresses but those to port 53 are refused at once, see refuseFamilies.
	NoIPv6 bool
	// WrapConn, unless nil, wraps the conn of every flow a handler accepts.
	WrapConn func(net.Conn) net.Conn
	// DNSReply, unless nil, is called with every datagram a UDP flow's client receives from port 53, in either DNS mode.
	DNSReply func(reply []byte)
}

// DNS configures the flows to port 53, over UDP and TCP; the zero value relays them as DNS over TCP through the Dialer.
type DNS struct {
	// AsUDP serves port 53 like any other port, over UDP and TCP, instead of relaying it as DNS over TCP.
	AsUDP bool
	// Server, unless empty, is the host:port every DNS-over-TCP connection dials instead of the addressed server;
	// a query sent to a server of Direct goes on to that server when Server answers NXDOMAIN or fails, see directFallback.
	Server string
	// Idle ends a DNS session after this long without queries or replies; 0 means 10s.
	Idle time.Duration
	// Direct, unless nil, tells the servers a DNS-over-TCP connection dials through DirectDialer instead of Dialer:
	// those of the local network or of the machine itself, which the far side of a way cannot reach.
	Direct func(server netip.AddrPort) bool
	// DirectDialer dials the servers of Direct out of the capture.
	DirectDialer netflow.Dialer
}

// Serve opens the device and serves Handler on it until ctx ends or the device fails.
func Serve(ctx context.Context, opts Options) error {
	open := opts.Open
	if open == nil {
		open = tun.Open
	}
	dev, err := open(ctx, opts.Config)
	if err != nil {
		return err
	}
	if opts.Up != nil {
		opts.Up(dev)
	}
	return tun.Serve(ctx, dev, Handler(opts), tun.Options{MTU: opts.Config.MTU})
}

// Handler relays flows as opts says: TCP and DNS through Dialer, other UDP via ListenConfig if set; Config, Open and Up are unused.
func Handler(opts Options) netflow.Handler {
	// A nil dial is the zero net.Dialer to every handler.
	var dial netflow.DialFunc
	if opts.Dialer != nil {
		dial = opts.Dialer.DialContext
	}
	m := netflow.NewServeMux()
	m.Handle("tcp", "", &tcp.Handler{DialContext: dial})
	if !opts.DNS.AsUDP {
		handler := &dns.Handler{DialContext: dnsDial(dial, opts.DNS), IdleTimeout: opts.DNS.Idle}
		if opts.DNS.Server != "" {
			handler.Upstreams = []string{opts.DNS.Server}
		}
		if opts.NoIPv4 {
			handler.Middleware = append(handler.Middleware, dns.FilterA(nil))
		}
		if opts.NoIPv6 {
			handler.Middleware = append(handler.Middleware, dns.FilterAAAA(nil))
		}
		if opts.DNS.Server != "" && opts.DNS.Direct != nil {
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
			listen = splitTunnels(listen, opts.TunnelUDP)
		}
		handler.ListenPacket = listen.ListenPacket
	}
	m.Handle("udp", "", handler)
	var served netflow.Handler = m
	if opts.NoIPv4 || opts.NoIPv6 {
		served = refuseFamilies(m, opts.NoIPv4, opts.NoIPv6)
	}
	if opts.WrapConn == nil && opts.DNSReply == nil {
		return served
	}
	return netflow.HandlerFunc(func(ctx context.Context, f netflow.Flow) {
		wrap := opts.WrapConn
		if opts.DNSReply != nil && f.Network() == "udp" {
			wrap = func(conn net.Conn) net.Conn {
				if opts.WrapConn != nil {
					conn = opts.WrapConn(conn)
				}
				if packet, ok := conn.(net.PacketConn); ok {
					return dnsReplyConn{Conn: conn, packet: packet, reply: opts.DNSReply}
				}
				return conn
			}
		}
		if wrap == nil {
			served.ServeFlow(ctx, f)
			return
		}
		served.ServeFlow(ctx, wrapFlow(f, wrap))
	})
}

// refuseFamilies serves the flows through next but those to an address of a family kept out, which it
// refuses at once, a TCP flow with a reset, without dialing them through the way: such an address comes from
// elsewhere, a literal or an answer cached before, and a way that has no route to it fails all the same, only later.
// Under a packet filter the client finds its connection open before the way is dialed, so a later failure keeps it on
// that address rather than on to one of the other family. The flows to port 53 are the DNS server's, served as ever.
func refuseFamilies(next netflow.Handler, noIPv4, noIPv6 bool) netflow.Handler {
	return netflow.HandlerFunc(func(ctx context.Context, f netflow.Flow) {
		target := f.Target()
		addr := target.Addr().Unmap()
		if target.Port() != 53 && (addr.Is4() && noIPv4 || addr.Is6() && noIPv6) {
			f.Reject()
			return
		}
		next.ServeFlow(ctx, f)
	})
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

// wrapFlow returns f, the conn it accepts passed through wrap: a flow of TCP, UDP or ICMP stays one, its conn keeping
// what the conn of its network does beyond net.Conn.
func wrapFlow(f netflow.Flow, wrap func(net.Conn) net.Conn) netflow.Flow {
	switch f := f.(type) {
	case netflow.TCPFlow:
		return wrappingTCPFlow{f, wrap}
	case netflow.UDPFlow:
		return wrappingUDPFlow{f, wrap}
	case netflow.ICMPFlow:
		return wrappingICMPFlow{f, wrap}
	}
	return f
}

type wrappingTCPFlow struct {
	netflow.TCPFlow
	wrap func(net.Conn) net.Conn
}

func (f wrappingTCPFlow) AcceptTCP() (netflow.TCPConn, error) {
	conn, err := f.TCPFlow.AcceptTCP()
	if err != nil {
		return nil, err
	}
	return wrappedTCPConn{Conn: f.wrap(conn), inner: conn}, nil
}

// wrappedTCPConn is the wrapped conn of a TCP flow; its half-close and reset are those of the conn it wraps.
type wrappedTCPConn struct {
	net.Conn
	inner netflow.TCPConn
}

func (c wrappedTCPConn) CloseWrite() error { return c.inner.CloseWrite() }

// Reset resets the client, then closes the wrapper, which then finds the conn closed already.
func (c wrappedTCPConn) Reset() error {
	err := c.inner.Reset()
	c.Conn.Close()
	return err
}

type wrappingUDPFlow struct {
	netflow.UDPFlow
	wrap func(net.Conn) net.Conn
}

func (f wrappingUDPFlow) AcceptUDP() (netflow.UDPConn, error) {
	conn, err := f.UDPFlow.AcceptUDP()
	if err != nil {
		return nil, err
	}
	wrapped := f.wrap(conn)
	packet, ok := wrapped.(net.PacketConn)
	if !ok {
		packet = conn
	}
	return wrappedUDPConn{Conn: wrapped, packet: packet, inner: conn}, nil
}

// wrappedUDPConn is the wrapped conn of a UDP flow: its datagrams pass through the wrapper, unless it is no
// net.PacketConn, and its ICMP errors go through the conn it wraps.
type wrappedUDPConn struct {
	net.Conn
	packet net.PacketConn
	inner  netflow.UDPConn
}

func (c wrappedUDPConn) ReadFrom(p []byte) (int, net.Addr, error) { return c.packet.ReadFrom(p) }
func (c wrappedUDPConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	return c.packet.WriteTo(p, addr)
}
func (c wrappedUDPConn) WriteICMPTo(e netflow.ICMPError, target netip.AddrPort) error {
	return c.inner.WriteICMPTo(e, target)
}

type wrappingICMPFlow struct {
	netflow.ICMPFlow
	wrap func(net.Conn) net.Conn
}

func (f wrappingICMPFlow) AcceptICMP() (netflow.ICMPConn, error) {
	conn, err := f.ICMPFlow.AcceptICMP()
	if err != nil {
		return nil, err
	}
	return wrappedICMPConn{Conn: f.wrap(conn), inner: conn}, nil
}

type wrappedICMPConn struct {
	net.Conn
	inner netflow.ICMPConn
}

func (c wrappedICMPConn) WriteICMP(e netflow.ICMPError) error { return c.inner.WriteICMP(e) }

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

// dnsDial is dial, but for the servers options.Direct names, which go through options.DirectDialer.
func dnsDial(dial netflow.DialFunc, options DNS) netflow.DialFunc {
	if options.Direct == nil || options.DirectDialer == nil {
		return dial
	}
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		if server, err := netip.ParseAddrPort(address); err == nil && options.Direct(server) {
			return options.DirectDialer.DialContext(ctx, network, address)
		}
		if dial == nil {
			var dialer net.Dialer
			return dialer.DialContext(ctx, network, address)
		}
		return dial(ctx, network, address)
	}
}
