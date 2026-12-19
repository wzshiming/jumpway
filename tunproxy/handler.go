package tunproxy

import (
	"context"
	"net"

	"github.com/wzshiming/jumpway/fakeip"
	"github.com/wzshiming/jumpway/hosts"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/handler/dns"
	"github.com/wzshiming/netflow/handler/tcp"
	"github.com/wzshiming/netflow/handler/udp"
	"github.com/wzshiming/netflow/relay"
	"github.com/wzshiming/netflow/sniff"
)

// DirectHandler relays each TCP connection with dialer and each UDP flow from a socket of listen, as the flows the
// rules let through are, see Options.Direct.
func DirectHandler(dialer netflow.Dialer, listen netflow.PacketListener) netflow.Handler {
	m := netflow.NewServeMux()
	m.Handle("tcp", "", &tcp.Handler{DialContext: dialer.DialContext})
	m.Handle("udp", "", &udp.Handler{ListenPacket: listen.ListenPacket})
	return m
}

// Handler relays flows as opts says: TCP and DNS through Dialer, other UDP via ListenConfig if set, and the flows to
// the fake addresses of FakeIP as it says. It reads neither the fields only Serve reads, Config, Rules, Sets, Direct,
// Open, Up, Started, Reconfigure and Stack.
func Handler(opts Options) netflow.Handler {
	// A nil dial is the zero net.Dialer to every handler.
	var dial netflow.DialFunc
	if opts.Dialer != nil {
		dial = opts.Dialer.DialContext
	}
	if opts.FakeIP.Pool != nil {
		var through netflow.Dialer = &net.Dialer{}
		if opts.Dialer != nil {
			through = opts.Dialer
		}
		dial = fakeip.DomainDialer(through, opts.FakeIP.pool).DialContext
	}
	m := netflow.NewServeMux()
	m.Handle("tcp", "", sniffed(opts, &tcp.Handler{DialContext: dial}))
	dnsHandler := newDNSHandler(opts)
	// Over TCP as well: a client that gets no answer over UDP, or a truncated one, asks again over TCP, which would
	// otherwise reach the server unfiltered.
	m.Handle("udp", ":53", dnsHandler)
	m.Handle("tcp", ":53", dnsHandler)
	handler := &udp.Handler{DialContext: dial, IdleTimeout: opts.UDPIdle}
	if listen := udpListen(opts); listen != nil {
		if opts.FakeIP.Pool != nil {
			listen = fakeip.PacketListener(listen, opts.FakeIP.pool)
		}
		handler.ListenPacket = listen.ListenPacket
	}
	m.Handle("udp", "", sniffed(opts, handler))
	served := wrapConns(opts, m)
	if opts.FakeIP.Pool != nil {
		served = newFakeIPHandler(opts.FakeIP, served, served)
	}
	if opts.NoIPv4 || opts.NoIPv6 {
		served = relay.RefuseFamilies(served, opts.NoIPv4, opts.NoIPv6)
	}
	return served
}

// sniffed is next behind a sniff.Handler for the flows Sniff tells, see Options.Sniff, or next itself without Sniff.
func sniffed(opts Options, next netflow.Handler) netflow.Handler {
	if opts.Sniff == nil {
		return next
	}
	sniffer := &sniff.Handler{Timeout: opts.FakeIP.SniffTimeout, Handler: netflow.HandlerFunc(func(ctx context.Context, f netflow.Flow) {
		// The domain of a fake address is the one its client resolved, whatever it then sends.
		if domain, ok := ctx.Value(knownDomainKey{}).(string); ok {
			ctx = netflow.WithDomain(ctx, domain)
		}
		next.ServeFlow(ctx, f)
	})}
	return netflow.HandlerFunc(func(ctx context.Context, f netflow.Flow) {
		if !opts.Sniff(ctx, f) {
			next.ServeFlow(ctx, f)
			return
		}
		if domain := netflow.Domain(ctx); domain != "" {
			ctx = context.WithValue(ctx, knownDomainKey{}, domain)
		}
		sniffer.ServeFlow(ctx, f)
	})
}

// knownDomainKey is the key, in the ctx of a flow being sniffed, of the domain it had before.
type knownDomainKey struct{}

// newDNSHandler is the handler that answers the queries of the flows to port 53.
func newDNSHandler(opts Options) *dns.Handler {
	upstreams := newDNSDialer(opts)
	handler := &dns.Handler{DialContext: upstreams.DialContext, ListenPacket: upstreams.ListenPacket, IdleTimeout: opts.DNS.Idle, TLSConfig: opts.DNS.TLS}
	for _, server := range opts.DNS.Servers {
		handler.Upstreams = append(handler.Upstreams, server.String())
	}
	handler.Middleware = append(handler.Middleware, familyMiddleware(opts.NoIPv4, opts.NoIPv6)...)
	if opts.DNS.Hosts != nil {
		// After the filters, as the fake addresses, and before those: a domain of the hosts gets the addresses they give.
		handler.Middleware = append(handler.Middleware, hosts.Middleware(opts.DNS.Hosts))
	}
	if opts.FakeIP.Pool != nil {
		// After the filters, which answer the queries of a family left out themselves.
		handler.Middleware = append(handler.Middleware, opts.FakeIP.Pool.Middleware)
	}
	if len(opts.DNS.Servers) != 0 && opts.DNS.Direct != nil {
		// Innermost, so that the filters see the reply it settles on.
		handler.Middleware = append(handler.Middleware, directFallback(opts.DNS.Direct))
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

// wrapConns wraps the conn of every flow m accepts with WrapConn and DNSReply, or returns m as it is when there is
// nothing to wrap.
func wrapConns(opts Options, m netflow.Handler) netflow.Handler {
	if opts.WrapConn == nil && opts.DNSReply == nil {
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
		return conn
	})
}
