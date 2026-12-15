package tunproxy

import (
	"net"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/handler/dns"
	"github.com/wzshiming/netflow/handler/tcp"
	"github.com/wzshiming/netflow/handler/udp"
	"github.com/wzshiming/netflow/relay"
)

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
	m.Handle("tcp", "", &tcp.Handler{DialContext: dial})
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
			listen = udp.Split(listen, opts.TunnelUDP, isTunnelDatagram)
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
