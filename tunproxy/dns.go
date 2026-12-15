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
	"time"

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

// defaultDNSIdle is DNS.Idle when it is 0.
const defaultDNSIdle = 10 * time.Second

// dnsDial dials the upstreams of the dns.Handler of opts, which it names as DNSServer.upstream does, see dnsDialer.
func dnsDial(opts Options) netflow.DialFunc {
	return newDNSDialer(opts).DialContext
}

// dnsDialer dials the upstreams of a dns.Handler: over TCP through DNS.Dialer or else Dialer, over TLS so with the
// TLS handshake on within DNS.Idle, and over UDP from a socket of DNS.ListenConfig or else ListenConfig; a server
// DNS.Direct names goes through DNS.DirectDialer and DNS.DirectListenConfig.
type dnsDialer struct {
	options DNS
	// through carries the queries over TCP and TLS; nil means a zero net.Dialer.
	through netflow.Dialer
	// listen opens the sockets of the queries over UDP; nil dials them with network udp.
	listen netflow.PacketListener
	idle   time.Duration
	// servers are DNS.Servers by their upstream names.
	servers map[string]DNSServer
}

func newDNSDialer(opts Options) *dnsDialer {
	d := &dnsDialer{
		options: opts.DNS,
		through: cmp.Or(opts.DNS.Dialer, opts.Dialer),
		listen:  cmp.Or(opts.DNS.ListenConfig, opts.ListenConfig),
		idle:    cmp.Or(opts.DNS.Idle, defaultDNSIdle),
		servers: make(map[string]DNSServer),
	}
	for _, server := range opts.DNS.Servers {
		d.servers[server.upstream()] = server
	}
	return d
}

// DialContext dials address, an upstream name of a server of DNS.Servers or the address of the server a query was
// sent to.
func (d *dnsDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	server, ok := d.servers[address]
	if !ok {
		// A server a query was sent to.
		return d.dial(ctx, network, address)
	}
	switch server.Protocol {
	case DNSOverUDP:
		return d.dialUDP(ctx, server)
	case DNSOverTLS:
		return d.dialTLS(ctx, network, server)
	}
	return d.dial(ctx, network, server.Address)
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

// dialUDP opens the link to server over UDP, which asks a truncated reply again over TCP.
func (d *dnsDialer) dialUDP(ctx context.Context, server DNSServer) (net.Conn, error) {
	listen := d.listen
	if d.direct(server.Address) {
		listen = d.options.DirectListenConfig
	}
	retry := func(ctx context.Context, query []byte) ([]byte, error) {
		return exchangeTCP(ctx, d.dial, server.Address, query, d.idle)
	}
	return dialUDP(ctx, listen, func(ctx context.Context, address string) (net.Conn, error) {
		return d.dial(ctx, "udp", address)
	}, server.Address, retry)
}

// dialTLS dials server over TLS, ending a handshake that has not finished within the idle time.
func (d *dnsDialer) dialTLS(ctx context.Context, network string, server DNSServer) (net.Conn, error) {
	conn, err := d.dial(ctx, network, server.Address)
	if err != nil {
		return nil, err
	}
	tlsConn := tls.Client(conn, server.tlsConfig(d.options.TLS))
	// The deadline bounds a handshake the server leaves hanging, which a conn may not end with ctx.
	conn.SetDeadline(time.Now().Add(d.idle))
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		conn.Close()
		return nil, fmt.Errorf("dns over tls to %s: %w", server.Address, err)
	}
	conn.SetDeadline(time.Time{})
	return tlsConn, nil
}
