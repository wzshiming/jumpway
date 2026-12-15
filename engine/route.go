package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/geoip"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/routing"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow"
)

const (
	// routeLocateTimeout bounds how long a dial waits for the IP location databases, which may still be downloading, to
	// tell where its destination is; past it the rules of countries and autonomous systems do not match it.
	routeLocateTimeout = 5 * time.Second
	// routeResolveTimeout bounds how long a dial waits for the domain of its destination to resolve; past it the rules
	// matching by address do not match it.
	routeResolveTimeout = 5 * time.Second
	// routeHostTTL is how long a domain the routes resolved is remembered, and routeHostCacheSize how many are.
	routeHostTTL       = time.Minute
	routeHostCacheSize = 4096
)

// routePlan is the route of a reload: its rules, the sets they name, no_proxy among them, and the ways of its outbounds.
type routePlan struct {
	route config.Route
	rules []routing.Rule
	sets  routing.Sets
	// ways are the ways of the outbounds, those naming a rule resolved to its forward way.
	ways map[string][]bridgeconfig.Node
	// key changes whenever what the proxy rules route by does, so that they restart.
	key string
}

// newRoutePlan is the route of conf, which is valid, with the IP and CIDR entries of noProxy as the set no_proxy.
func newRoutePlan(conf *config.Config, noProxy []string) *routePlan {
	p := &routePlan{route: conf.Route, rules: parseRoutes(conf.Route.Rules), sets: routing.Sets{}, ways: map[string][]bridgeconfig.Node{}}
	for name, list := range conf.Route.Sets {
		p.sets[name] = networks(list, config.ParseNetwork)
	}
	if set := tunproxy.BypassPrefixes(noProxy); len(set) != 0 {
		p.sets[config.NoProxySet] = set
	}
	for name, outbound := range conf.Route.Outbounds {
		way := outbound.Way
		if outbound.Rule != "" {
			for _, rule := range conf.Rules {
				if rule.Name == outbound.Rule {
					way = rule.Forward.Way
				}
			}
		}
		p.ways[name] = way
	}
	key, _ := json.Marshal(struct {
		Route config.Route
		Ways  map[string][]bridgeconfig.Node
	}{conf.Route, p.ways})
	p.key = string(key)
	return p
}

// parseRoutes parses validated route rules, skipping any that does not parse.
func parseRoutes(texts []string) []routing.Rule {
	rules := make([]routing.Rule, 0, len(texts))
	for _, text := range texts {
		if r, err := routing.Parse(text); err == nil {
			rules = append(rules, r)
		}
	}
	return rules
}

// rulesOf are the route rules of the proxy rule forward, see config.Route.RulesOf.
func (p *routePlan) rulesOf(forward config.Forward) []routing.Rule {
	if p == nil || !forward.IsProxy() {
		return nil
	}
	if len(forward.Routes) != 0 {
		return parseRoutes(forward.Routes)
	}
	return p.rules
}

// table is the routing table of the proxy rule forward, nil when it sends everything through its own way.
func (p *routePlan) table(forward config.Forward, opts routing.Options) *routing.Table {
	if p == nil {
		return nil
	}
	table := routing.NewTable(p.rulesOf(forward), p.sets, opts)
	if table.Empty() {
		return nil
	}
	return table
}

// routed reports whether the proxy rule forward sends anything elsewhere than through its own way.
func (p *routePlan) routed(forward config.Forward) bool {
	return p.table(forward, routing.Options{}) != nil
}

// sniffs reports whether the routes of forward match domains, which the TUN and TPROXY entries then read from the
// first bytes of the TCP connections they capture.
func (p *routePlan) sniffs(forward config.Forward) bool {
	table := p.table(forward, routing.Options{})
	return table.Domains()
}

// routeOptions are what the routes look up: the IP location databases, and the domains on this machine unless the
// route says not to.
func (a *Engine) routeOptions(route config.Route) routing.Options {
	opts := routing.Options{
		Locate: func(ctx context.Context, addr netip.Addr) (routing.Location, bool) {
			if !geoip.Public(addr) {
				return routing.Location{}, false
			}
			ctx, cancel := context.WithTimeout(ctx, routeLocateTimeout)
			defer cancel()
			info, err := a.geo.Resolve(ctx, addr)
			if err != nil {
				return routing.Location{}, false
			}
			return routing.Location{Country: info.Country, ASN: info.ASN}, true
		},
	}
	if route.Resolves() {
		opts.LookupHost = func(ctx context.Context, host string) ([]netip.Addr, error) {
			ctx, cancel := context.WithTimeout(ctx, routeResolveTimeout)
			defer cancel()
			return a.routeHosts.LookupHost(ctx, host)
		}
	}
	return opts
}

// liveRoute is the routes of a running proxy rule, which a reload replaces in place: the dials after it decide by the
// new routes and the connections already made go on.
type liveRoute struct {
	state atomic.Pointer[routeState]
}

// routeState is a table and the dialers of the outbounds it names.
type routeState struct {
	// table is nil when everything goes through the rule's own way.
	table     *routing.Table
	outbounds map[string]routeOutbound
}

// routeOutbound is the dialer of an outbound and the way it dials through, so that a reload that keeps the way keeps
// the dialer, and the hops it holds, such as an SSH session.
type routeOutbound struct {
	way    string
	dialer bridge.Dialer
}

// updateRoute decides the dials of rule after it by the routes of policy, building the dialers of the outbounds whose
// way is new and keeping the others; on an error the routes before stay.
func (a *Engine) updateRoute(ctx context.Context, live *liveRoute, rule config.Rule, policy exit) error {
	table := policy.route.table(rule.Forward, a.routeOptions(policy.route.route))
	next := &routeState{table: table, outbounds: map[string]routeOutbound{}}
	var previous map[string]routeOutbound
	if current := live.state.Load(); current != nil {
		previous = current.outbounds
	}
	for _, name := range table.Outbounds() {
		way := policy.route.ways[name]
		key, _ := json.Marshal(way)
		if old, ok := previous[name]; ok && old.way == string(key) {
			next.outbounds[name] = old
			continue
		}
		dialer, err := a.outboundDialer(ctx, rule.Name, name, way, policy)
		if err != nil {
			return fmt.Errorf("route.outbounds.%s: %w", name, err)
		}
		next.outbounds[name] = routeOutbound{way: string(key), dialer: dialer}
	}
	live.state.Store(next)
	return nil
}

// routeKey is what of the routes of a proxy rule its runtime cannot follow in place, which restarts it when it changes:
// whether they send anything elsewhere than its own way, which its UDP follows, and, for the rule carrying the TUN or
// TPROXY entry, whether they match domains, which the entry then sniffs.
func routeKey(route *routePlan, rule config.Rule, capture bool) string {
	key := fmt.Sprintf("routed=%t", route.routed(rule.Forward))
	if capture {
		key += fmt.Sprintf(",sniffs=%t", route.sniffs(rule.Forward))
	}
	return key
}

// outboundDialer dials through the way of the outbound name, as a proxy rule's own way dials: with retries, logging
// and the NO_PROXY and ONLY_PROXY shunts of the environment.
func (a *Engine) outboundDialer(ctx context.Context, ruleName, name string, way []bridgeconfig.Node, policy exit) (bridge.Dialer, error) {
	base := jumpway.NewLogDialer(policy.base, func(ctx context.Context, network, address string) {
		log.Info(i18n.UseProxy(), "address", address, "rule", ruleName, "outbound", name)
	})
	dialer, err := jumpway.NewChainDialer(ctx, base, way, nil)
	if err != nil {
		return nil, err
	}
	dialer = envShunts(dialer, policy.base)
	dialer = jumpway.NewRetryDialer(dialer, jumpway.DefaultDialRetries, jumpway.DefaultDialBackoff, func(ctx context.Context, network, address string, attempt int, err error) {
		log.Info(i18n.Connect(), "proxy", true, "address", address, "rule", ruleName, "outbound", name, "attempt", attempt, "err", err)
	})
	return jumpway.NewLogDialer(dialer, func(ctx context.Context, network, address string) {
		log.Info(i18n.Connect(), "proxy", true, "address", address, "rule", ruleName, "outbound", name)
	}), nil
}

// envShunts sends what chain.NewEnvDialer's NO_PROXY and ONLY_PROXY shunt directly through base, whose dials escape a
// capture as chain.Local's would not.
func envShunts(dialer, base bridge.Dialer) bridge.Dialer {
	if chain.OnlyProxy != nil {
		dialer = chain.NewShuntDialer(base, dialer, chain.OnlyProxy)
	}
	if chain.NoProxy != nil {
		dialer = chain.NewShuntDialer(dialer, base, chain.NoProxy)
	}
	return dialer
}

// routeDialer dials each destination through the outbound the current routes of its rule decide.
type routeDialer struct {
	rule   string
	live   *liveRoute
	proxy  bridge.Dialer
	direct bridge.Dialer
}

// RouteRejectedError is the error of a dial a route refused.
type RouteRejectedError struct {
	Rule, Route, Address string
}

func (e *RouteRejectedError) Error() string {
	return fmt.Sprintf("rule %q: route %q rejects %s", e.Rule, e.Route, e.Address)
}

func (d *routeDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	state := d.live.state.Load()
	if state == nil || state.table == nil {
		return d.proxy.DialContext(ctx, network, address)
	}
	decision := state.table.Decide(ctx, routing.Traffic{
		Network: network,
		Address: address,
		Domain:  netflow.Domain(ctx),
		Source:  clientAddrPort(ctx),
	})
	if decision.Index >= 0 {
		args := []any{"address", address, "rule", d.rule, "route", decision.Rule, "outbound", decision.Outbound}
		if decision.Domain != "" {
			args = append(args, "domain", decision.Domain)
		}
		if decision.Addr.IsValid() {
			args = append(args, "ip", decision.Addr)
		}
		if decision.Location.Country != "" {
			args = append(args, "country", decision.Location.Country)
		}
		log.Info("Route", args...)
	}
	switch decision.Outbound {
	case routing.Reject:
		return nil, &RouteRejectedError{Rule: d.rule, Route: decision.Rule, Address: address}
	case routing.Proxy:
		return d.proxy.DialContext(ctx, network, address)
	case routing.Direct:
		return d.direct.DialContext(ctx, network, address)
	}
	outbound, ok := state.outbounds[decision.Outbound]
	if !ok {
		return nil, fmt.Errorf("rule %q: route %q goes to the outbound %q, which is not defined", d.rule, decision.Rule, decision.Outbound)
	}
	return outbound.dialer.DialContext(ctx, network, address)
}

// clientAddrPort is the address of the client a dial serves, a captured flow's or a listener's, invalid when unknown.
func clientAddrPort(ctx context.Context) netip.AddrPort {
	addr := jumpway.ClientAddr(ctx)
	if addr == nil {
		addr = netflow.ClientAddr(ctx)
	}
	if addr == nil {
		return netip.AddrPort{}
	}
	switch addr := addr.(type) {
	case *net.TCPAddr:
		return addr.AddrPort()
	case *net.UDPAddr:
		return addr.AddrPort()
	}
	parsed, _ := netip.ParseAddrPort(addr.String())
	return parsed
}

// routeDecideTimeout bounds how long DecideRoute waits for a domain to resolve and the IP location databases to answer.
const routeDecideTimeout = 15 * time.Second

// DecideRoute tells where the routes of the saved config, or the query's own route settings, send a destination, as the
// dial of a proxy rule would decide it, without dialing it.
func (a *Engine) DecideRoute(query api.RouteQuery) (api.RouteDecision, error) {
	conf, err := a.store.Load()
	if err != nil {
		return api.RouteDecision{}, err
	}
	if query.Route != nil {
		conf.Route = *query.Route
	}
	if err := config.Validate(conf); err != nil {
		return api.RouteDecision{}, err
	}
	var forward config.Forward
	if query.Rule != "" {
		index := slices.IndexFunc(conf.Rules, func(rule config.Rule) bool { return rule.Name == query.Rule })
		if index < 0 {
			return api.RouteDecision{}, fmt.Errorf("no rule is named %q", query.Rule)
		}
		if forward = conf.Rules[index].Forward; !forward.IsProxy() {
			return api.RouteDecision{}, fmt.Errorf("rule %q forwards to a fixed target, which no route decides", query.Rule)
		}
	}
	network := cmp.Or(query.Network, "tcp")
	if network != "tcp" && network != "udp" {
		return api.RouteDecision{}, fmt.Errorf("network %q is neither tcp nor udp", network)
	}
	if _, _, err := net.SplitHostPort(query.Address); err != nil {
		return api.RouteDecision{}, fmt.Errorf("address %q is not host:port: %w", query.Address, err)
	}
	var source netip.AddrPort
	if query.Source != "" {
		if source, err = netip.ParseAddrPort(query.Source); err != nil {
			return api.RouteDecision{}, fmt.Errorf("source %q is not ip:port: %w", query.Source, err)
		}
	}
	plan := newRoutePlan(conf, a.lastNoProxy())
	table := routing.NewTable(plan.rulesOf(forward), plan.sets, a.routeOptions(conf.Route))
	ctx, cancel := context.WithTimeout(context.Background(), routeDecideTimeout)
	defer cancel()
	d := table.Decide(ctx, routing.Traffic{Network: network, Address: query.Address, Domain: query.Domain, Source: source})
	decision := api.RouteDecision{
		Index: d.Index, Route: d.Rule, Outbound: d.Outbound, Domain: d.Domain,
		Country: d.Location.Country, ASN: d.Location.ASN,
	}
	for _, addr := range d.Addrs {
		decision.Addrs = append(decision.Addrs, addr.String())
	}
	if d.Addr.IsValid() {
		decision.Addr = d.Addr.String()
	}
	if d.ResolveErr != nil {
		decision.ResolveError = d.ResolveErr.Error()
	}
	way := forward.Way
	switch d.Outbound {
	case routing.Direct, routing.Reject:
		way = nil
	case routing.Proxy:
	default:
		way = plan.ways[d.Outbound]
	}
	for _, node := range way {
		urls := make([]string, len(node.LB))
		for i, hop := range node.LB {
			urls[i] = hop
			if parsed, err := url.Parse(hop); err == nil {
				urls[i] = parsed.Redacted()
			}
		}
		decision.Via = append(decision.Via, strings.Join(urls, " | "))
	}
	return decision, nil
}
