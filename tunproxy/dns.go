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
