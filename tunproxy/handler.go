package tunproxy

import (
	"net"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/handler/dns"
	"github.com/wzshiming/netflow/handler/tcp"
	"github.com/wzshiming/netflow/handler/udp"
	"github.com/wzshiming/netflow/relay"
)

// DirectHandler relays each TCP connection with dialer and each UDP flow from a socket of listen, as the flows the
// rules let through are, see Options.Direct.
func DirectHandler(dialer netflow.Dialer, listen netflow.PacketListener) netflow.Handler {
	m := netflow.NewServeMux()
	m.Handle("tcp", "", &tcp.Handler{DialContext: dialer.DialContext})
	m.Handle("udp", "", &udp.Handler{ListenPacket: listen.ListenPacket})
	return m
}

// Handler relays flows as opts says: TCP and DNS through Dialer, other UDP via ListenConfig if set. It reads neither
// the fields only Serve reads, Config, Rules, Sets, Direct, Open, Up, Started, Reconfigure and Stack.
func Handler(opts Options) netflow.Handler {
	// A nil dial is the zero net.Dialer to every handler.
	var dial netflow.DialFunc
	if opts.Dialer != nil {
		dial = opts.Dialer.DialContext
	}
	m := netflow.NewServeMux()
	m.Handle("tcp", "", &tcp.Handler{DialContext: dial})
	if !opts.DNS.Pass {
		handler := newDNSHandler(opts)
		// Over TCP as well: a client that gets no answer over UDP, or a truncated one, asks again over TCP, which
		// would otherwise reach the server unfiltered.
		m.Handle("udp", ":53", handler)
		m.Handle("tcp", ":53", handler)
	}
	handler := &udp.Handler{DialContext: dial, IdleTimeout: opts.UDPIdle}
	if listen := udpListen(opts); listen != nil {
		handler.ListenPacket = listen.ListenPacket
	}
	m.Handle("udp", "", handler)
	served := wrapConns(opts, m)
	if opts.NoIPv4 || opts.NoIPv6 {
		served = relay.RefuseFamilies(served, opts.NoIPv4, opts.NoIPv6)
	}
	return served
}

// newDNSHandler is the handler that answers the queries of the flows to port 53, unless DNS.Pass.
func newDNSHandler(opts Options) *dns.Handler {
	upstreams := newDNSDialer(opts)
	handler := &dns.Handler{DialContext: upstreams.DialContext, ListenPacket: upstreams.ListenPacket, IdleTimeout: opts.DNS.Idle, TLSConfig: opts.DNS.TLS}
	for _, server := range opts.DNS.Servers {
		handler.Upstreams = append(handler.Upstreams, server.String())
	}
	handler.Middleware = append(handler.Middleware, familyMiddleware(opts.NoIPv4, opts.NoIPv6)...)
	if len(opts.DNS.Servers) != 0 && opts.DNS.Direct != nil {
		// Inside the filters, so that they see the reply it settles on.
		handler.Middleware = append(handler.Middleware, directFallback(opts.DNS.Direct))
	}
	if opts.DNS.UDP {
		// Innermost, so that the server a query goes on to with directFallback is asked over UDP as well.
		handler.Middleware = append(handler.Middleware, addressedOverUDP)
	}
	return handler
}

// udpListen opens the sockets of the UDP sessions: ListenConfig, with the sessions of the datagrams Tunnel reports
// split off to TunnelUDP if both are set,
// or nil without ListenConfig, which dials each destination through Dialer.
func udpListen(opts Options) netflow.PacketListener {
	if opts.ListenConfig == nil {
		return nil
	}
	if opts.Tunnel != nil && opts.TunnelUDP != nil {
		return udp.Split(opts.ListenConfig, opts.TunnelUDP, opts.Tunnel)
	}
	return opts.ListenConfig
}

// wrapConns wraps the conn of every flow m accepts with WrapConn, DNSReply and, with DNS.Pass, the family filter of
// the DNS replies, or returns m as it is when there is nothing to wrap.
func wrapConns(opts Options, m netflow.Handler) netflow.Handler {
	// With DNS.Pass the DNS replies pass through as any other datagram or stream, so the addresses of a family left
	// out are taken out of them on their way to the client, as the dns.Handler that answers the queries does.
	var filter func([]byte) []byte
	if opts.DNS.Pass {
		filter = familyFilter(opts.NoIPv4, opts.NoIPv6)
	}
	if opts.WrapConn == nil && opts.DNSReply == nil && filter == nil {
		return m
	}
	return netflow.WrapConnHandler(m, func(f netflow.Flow, conn net.Conn) net.Conn {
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
