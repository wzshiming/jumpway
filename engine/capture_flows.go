package engine

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/proxy"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow"
)

// flowOptions are the options of the flows a capture entry hands the rule: through its dialer, with the global udp,
// dns and ip settings, the UDP of VPN tunnels out of the capture as the plugins ask, and counted in its metrics;
// direct tells the DNS servers queried from this machine with directDialer.
// The DNS queries go through the way of dns.rule, built with ctx, or from this machine with dns.direct.
func (e *Engine) flowOptions(ctx context.Context, rule config.Rule, dialer bridge.Dialer, listen netflow.PacketListener, policy rulePolicy, direct func(netip.AddrPort) bool, directDialer netflow.Dialer) (tunproxy.Options, error) {
	udp, dns := policy.udp, policy.dns
	dnsDialer, dnsListen, err := e.dnsWay(ctx, rule, policy, directDialer)
	if err != nil {
		return tunproxy.Options{}, err
	}
	var tunnels netflow.PacketListener
	if policy.tunnel != nil {
		tunnels = policy.directUDP()
	}
	return tunproxy.Options{
		Dialer:       capturedDialer{inner: dialer},
		ListenConfig: listen,
		Tunnel:       policy.tunnel,
		TunnelUDP:    tunnels,
		UDPIdle:      time.Duration(udp.Idle) * time.Second,
		DNS: tunproxy.DNS{
			AsUDP: dns.Mode == config.DNSModeUDP, Servers: dnsServers(dns), Idle: time.Duration(dns.Idle) * time.Second,
			Dialer: dnsDialer, ListenConfig: dnsListen,
			Direct: direct, DirectDialer: directDialer, DirectListenConfig: policy.directUDP(),
		},
		NoIPv4:   policy.ip.DisableIPv4,
		NoIPv6:   policy.ip.DisableIPv6,
		WrapConn: e.metrics.Rule(rule.Name).WrapConn,
		DNSReply: e.metrics.RecordDNS,
	}, nil
}

// dnsWay is the dialer and the UDP listen config of the DNS queries a capture carried by rule asks: from this machine
// with dns.direct, through directDialer and the direct UDP sockets; through the way of dns.rule, built with ctx, its UDP
// as udp.mode says; or nil for those of rule itself.
func (e *Engine) dnsWay(ctx context.Context, rule config.Rule, policy rulePolicy, directDialer netflow.Dialer) (netflow.Dialer, netflow.PacketListener, error) {
	switch {
	case policy.dns.Direct:
		return directDialer, policy.directUDP(), nil
	case policy.dnsRule == nil || policy.dnsRule.Name == rule.Name:
		return nil, nil, nil
	}
	via := *policy.dnsRule
	rs := e.metrics.Rule(via.Name)
	dialer, err := e.buildDialer(ctx, via, rs, policy)
	if err != nil {
		return nil, nil, fmt.Errorf("dns.rule %q: %w", via.Name, err)
	}
	return capturedDialer{inner: dialer}, newUDPListenConfig(via, policy, dialer, accountPackets(rs), true), nil
}

// dnsServers are the servers of dns, which Validate checked.
func dnsServers(dns config.DNS) []tunproxy.DNSServer {
	var servers []tunproxy.DNSServer
	for _, server := range dns.DNSServers() {
		servers = append(servers, tunproxy.DNSServer{Address: server.Address, Protocol: server.Protocol, ServerName: server.ServerName})
	}
	return servers
}

// capturedDialer dials the flows a TUN or a TPROXY capture hands a rule, and their DNS queries, with the rule's dialer.
type capturedDialer struct{ inner bridge.Dialer }

// DialContext hands the captured flow's source to the rule dialer, so that metrics attribute it to its process.
func (d capturedDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return d.inner.DialContext(proxy.WithClientAddr(ctx, netflow.ClientAddr(ctx)), network, address)
}
