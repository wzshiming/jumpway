package tunproxy

import (
	"cmp"
	"context"
	"net"
	"net/netip"
	"net/url"
	"slices"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/handler/dns"
	"golang.org/x/net/dns/dnsmessage"
)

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

// dnsDial dials the upstreams of the dns.Handler of opts, see dnsDialer.
func dnsDial(opts Options) netflow.DialFunc {
	return newDNSDialer(opts).DialContext
}

// dnsDialer dials the upstreams of a dns.Handler, which asks each over TCP, TLS or UDP as DNSServer.upstream names it:
// over TCP through DNS.Dialer or else Dialer, and over UDP from a socket of DNS.ListenConfig or else ListenConfig; a
// server DNS.Direct names goes through DNS.DirectDialer and DNS.DirectListenConfig.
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

// DialContext dials the server at address, a host:port, over network: tcp, or udp for a server asked over UDP.
func (d *dnsDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if network == "udp" {
		listen := d.listen
		if d.direct(address) {
			listen = d.options.DirectListenConfig
		}
		if listen != nil {
			return listenPeer(ctx, listen, address)
		}
	}
	return d.dial(ctx, network, address)
}

// direct reports whether the server at address is to be asked through DNS.DirectDialer.
func (d *dnsDialer) direct(address string) bool {
	if d.options.Direct == nil || d.options.DirectDialer == nil {
		return false
	}
	server, err := netip.ParseAddrPort(address)
	return err == nil && d.options.Direct(server)
}

// dial dials address through DNS.DirectDialer for a server of Direct, through the way otherwise.
func (d *dnsDialer) dial(ctx context.Context, network, address string) (net.Conn, error) {
	switch {
	case d.direct(address):
		return d.options.DirectDialer.DialContext(ctx, network, address)
	case d.through != nil:
		return d.through.DialContext(ctx, network, address)
	}
	var dialer net.Dialer
	return dialer.DialContext(ctx, network, address)
}
