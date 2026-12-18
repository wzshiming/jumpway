package tunproxy

import (
	"cmp"
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/handler/dns"
	"golang.org/x/net/dns/dnsmessage"
)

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

// addressedOverUDP has a query asked of the server it was sent to, which a dns.Handler asks over TCP, asked of that
// server over UDP: the Upstreams of a query to the addressed server are that server alone, as a dns.Handler without
// Upstreams gives them, and as directFallback sets them.
func addressedOverUDP(next dns.Resolver) dns.Resolver {
	return dns.ResolverFunc(func(ctx context.Context, q *dns.Query) ([]byte, error) {
		if slices.Equal(q.Upstreams, []string{q.Server}) {
			overUDP := *q
			overUDP.Upstreams = []string{dns.Upstream{Network: "udp", Address: q.Server}.String()}
			return next.Resolve(ctx, &overUDP)
		}
		return next.Resolve(ctx, q)
	})
}

// nxdomain reports whether reply is a DNS reply of NXDOMAIN.
func nxdomain(reply []byte) bool {
	var p dnsmessage.Parser
	header, err := p.Start(reply)
	return err == nil && header.RCode == dnsmessage.RCodeNameError
}

// dnsDialer dials the upstreams of a dns.Handler, which asks each over TCP, TLS or UDP as its dns.Upstream says: over
// TCP through DNS.Dialer or else Dialer, and over UDP from a socket of DNS.ListenConfig or else ListenConfig; a server
// DNS.Direct names goes through DNS.DirectDialer and DNS.DirectListenConfig.
type dnsDialer struct {
	options DNS
	// through carries the queries over TCP and TLS; nil means a zero net.Dialer.
	through netflow.Dialer
	// listen opens the sockets of the queries over UDP; nil dials them with network udp.
	listen netflow.PacketListener
}

func newDNSDialer(opts Options) *dnsDialer {
	return &dnsDialer{
		options: opts.DNS,
		through: cmp.Or(opts.DNS.Dialer, opts.Dialer),
		listen:  cmp.Or(opts.DNS.ListenConfig, opts.ListenConfig),
	}
}

// DialContext dials the server at address, a host:port, over network, tcp, or udp for a server asked over UDP that
// ListenPacket has no socket for: through DNS.DirectDialer for a server of Direct, through the way otherwise.
func (d *dnsDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	switch {
	case d.direct(address):
		return d.options.DirectDialer.DialContext(ctx, network, address)
	case d.through != nil:
		return d.through.DialContext(ctx, network, address)
	}
	var dialer net.Dialer
	return dialer.DialContext(ctx, network, address)
}

// ListenPacket opens the socket a server asked over UDP is asked from, the server being the one dns.UpstreamOf ctx
// tells: from DNS.DirectListenConfig for a server of Direct, from the listener of the way for the rest. It declines a
// server whose path has no listener with errors.ErrUnsupported, for the dns.Handler to dial it with DialContext.
func (d *dnsDialer) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	up, _ := dns.UpstreamOf(ctx)
	listen := d.listen
	if d.direct(up.Address) {
		listen = d.options.DirectListenConfig
	}
	if listen == nil {
		return nil, errors.ErrUnsupported
	}
	return listen.ListenPacket(ctx, network, address)
}

// direct reports whether the server at address is to be asked through DNS.DirectDialer.
func (d *dnsDialer) direct(address string) bool {
	if d.options.Direct == nil || d.options.DirectDialer == nil {
		return false
	}
	server, err := netip.ParseAddrPort(address)
	return err == nil && d.options.Direct(server)
}
