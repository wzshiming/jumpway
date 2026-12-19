package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/metrics"
	"github.com/wzshiming/jumpway/resolver"
	"github.com/wzshiming/netflow/handler/dns"
)

// dnsGroupWay is a DNS group of the config, and the rule its rule names, if any, whose way carries its queries.
type dnsGroupWay struct {
	group config.DNSGroup
	via   *config.Rule
}

// dnsGroupWays are the DNS of conf a rule can resolve by, by name, each with the rule it names: those of servers.
func dnsGroupWays(conf *config.Config) map[string]dnsGroupWay {
	var ways map[string]dnsGroupWay
	for _, group := range conf.DNS.Groups {
		if len(group.Servers) == 0 {
			continue
		}
		if ways == nil {
			ways = make(map[string]dnsGroupWay, len(conf.DNS.Groups))
		}
		way := dnsGroupWay{group: group}
		if rule, ok := conf.RuleNamed(group.Rule); ok {
			way.via = &rule
		}
		ways[group.Name] = way
	}
	return ways
}

// dnsGroupOf is the DNS group the forward.dns of rule names, nil for none: the group that resolves the domains of the
// targets the rule dials for its clients.
func (policy rulePolicy) dnsGroupOf(rule config.Rule) *dnsGroupWay {
	way, ok := policy.dnsGroups[rule.Forward.DNS]
	if !ok {
		return nil
	}
	return &way
}

// through tells whether the queries of the group go through the way of rule itself: those of a group that neither asks
// from this machine nor names another rule.
func (way dnsGroupWay) through(rule config.Rule) bool {
	return !way.group.Direct && (way.via == nil || way.via.Name == rule.Name)
}

// dnsGroupResolver is the resolver of the DNS group way, by which rule resolves the domains it dials until ctx ends,
// metered by rs unless nil. Its queries go from this machine with group.direct, through policy.base and the direct UDP
// sockets; through the way of group.rule, built with ctx, its UDP as udp.mode says, as the queries a capture answers
// by a DNS go; or else through chain, the way of rule itself, before it resolves anything: where its routes fork the
// way, the hops the connections it resolves for leave through, see way.through. No group resolves the hosts of the
// servers, which the way resolves as it resolves those of its hops.
func (e *Engine) dnsGroupResolver(ctx context.Context, rule config.Rule, rs *metrics.Rule, policy rulePolicy, way dnsGroupWay, chain bridge.Dialer) (*resolver.Resolver, error) {
	group := way.group
	opts := resolver.Options{Servers: dnsGroupServers(group), Idle: time.Duration(group.Idle) * time.Second, Hosts: e.hostsFor(group.Name)}
	switch {
	case group.Direct:
		opts.Dialer, opts.ListenConfig = policy.base, policy.directUDP()
	case !way.through(rule):
		via := *way.via
		viaRS := e.metrics.Rule(via.Name)
		dialer, err := e.buildDialer(ctx, via, viaRS, policy, nil)
		if err != nil {
			return nil, fmt.Errorf("dns %q: rule %q: %w", group.Name, via.Name, err)
		}
		opts.Dialer, opts.ListenConfig = dialer, newUDPListenConfig(via, policy, dialer, accountPackets(viaRS), true)
	default:
		opts.Dialer = chain
		if rs != nil {
			opts.Dialer = rs.WrapDialer(chain)
		}
	}
	return resolver.New(ctx, opts), nil
}

// dnsGroupServers are the servers of group as its resolver asks them, see dnsUpstream.
func dnsGroupServers(group config.DNSGroup) []dns.Upstream {
	var servers []dns.Upstream
	for _, server := range group.DNSServers() {
		servers = append(servers, dnsUpstream(server))
	}
	return servers
}

// dnsGroupFingerprint is what a rule that resolves by way folds in its fingerprint: the group, and the forward of the
// rule whose way carries its queries, if any, which a change of either rebuilds the resolver of. The hosts of the group
// are left out: they change in the resolver that runs, see Engine.setHosts.
func dnsGroupFingerprint(way dnsGroupWay) string {
	way.group.Hosts, way.group.HostsFiles, way.group.SystemHosts, way.group.Default = nil, nil, false, false
	var viaForward *config.Forward
	if way.via != nil {
		viaForward = &way.via.Forward
	}
	fingerprint, _ := json.Marshal(struct {
		Group      config.DNSGroup
		ViaForward *config.Forward
	}{way.group, viaForward})
	return string(fingerprint)
}
