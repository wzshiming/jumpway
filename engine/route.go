package engine

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/wzshiming/bridge"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/fakeip"
	"github.com/wzshiming/jumpway/geoip"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/lists"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/metrics"
	"github.com/wzshiming/jumpway/proxy"
	"github.com/wzshiming/jumpway/route"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/addrport"
	"github.com/wzshiming/netflow/sniff"
)

// routeTimeout bounds how long the routes keep a dial waiting for what they ask, the addresses of a domain and the
// location of an address; what is not known by then matches nothing.
const routeTimeout = 3 * time.Second

// branch is a way of the tree the forward way of a rule and the ways of its routes make: where the connections that
// come that far leave, and the fork after it.
type branch struct {
	// leave dials the connections that leave after the way, through its hops and those before them; nil refuses
	// them, and is nil too in a tree that only tells what has to be sniffed, see forkOf.
	leave bridge.Dialer
	// exit is the hop the connections leave from, by config.Forward.Tree, -1 for this machine.
	exit int
	// label names in the log where the connections go.
	label string
	// table matches the routes after the way, nil without them, and next are the branches they lead to, by their
	// index.
	table *route.Table
	next  []*branch
	// rule, for a route that hands the connections to a rule, see config.Route.Rule, is the name of that rule, and
	// via the fork after its forward way, which tells what its routes match by; the connections leave through the
	// dialer of that rule.
	rule string
	via  *branch
}

// maxRuleHandoffs bounds how many rules, one after another, the routes hand a connection to; the config has no loop
// of them, see config.Route.Rule, and a route that goes further hands it to no rule.
const maxRuleHandoffs = 16

// forkOf compiles routes, which Validate checked, and those after their ways, into the branches they lead to, which
// have no dialers yet: the fork after the way of a rule. It is a branch without a table for no routes. The routes
// that hand the connections to a rule follow those of that rule, by rules, which nil leaves out.
func forkOf(routes []config.Route, rules func(string) (config.Rule, bool)) (*branch, error) {
	return forkFrom(routes, rules, 0)
}

// forkFrom is forkOf after handoffs rules.
func forkFrom(routes []config.Route, rules func(string) (config.Rule, bool), handoffs int) (*branch, error) {
	b := &branch{}
	if len(routes) == 0 {
		return b, nil
	}
	table, err := route.CompileExprs(config.RouteExprs(routes))
	if err != nil {
		return nil, fmt.Errorf("routes%w", err)
	}
	b.table, b.next = table, make([]*branch, len(routes))
	for i, r := range routes {
		if b.next[i], err = forkFrom(r.Routes, rules, handoffs); err != nil {
			return nil, fmt.Errorf("routes[%d].%w", i, err)
		}
		if r.Rule == "" || rules == nil || handoffs >= maxRuleHandoffs {
			continue
		}
		b.next[i].rule = r.Rule
		if rule, ok := rules(r.Rule); ok {
			if b.next[i].via, err = forkFrom(rule.Forward.Routes, rules, handoffs+1); err != nil {
				return nil, fmt.Errorf("routes[%d].rule %q: %w", i, r.Rule, err)
			}
		}
	}
	return b, nil
}

// sniffs tells whether a route after b, at any depth, those of the rules the routes hand connections to too, may
// need what sniffing finds.
func (b *branch) sniffs() bool {
	return b.table.Sniffs() || slices.ContainsFunc(b.next, (*branch).sniffs) || b.via != nil && b.via.sniffs()
}

// waitsForSniff tells whether a route r comes to, from b and on along the routes of the rules they hand it to, cannot
// tell before r is sniffed.
func (b *branch) waitsForSniff(ctx context.Context, env *route.Env, r *route.Request) bool {
	for b != nil {
		last, _, result := b.follow(ctx, env, r)
		if result == route.Sniff {
			return true
		}
		b = last.via
	}
	return false
}

// follow takes r from b along the routes that match it, the first of each fork, to the branch it leaves from, and
// returns it with the indexes of the routes taken. The result is route.Sniff, and the branch only as far as r got,
// when a route cannot tell before r is sniffed.
func (b *branch) follow(ctx context.Context, env *route.Env, r *route.Request) (*branch, []int, route.Result) {
	var taken []int
	for b.table != nil {
		index, result := b.table.Match(ctx, env, r)
		if result == route.Sniff {
			return b, taken, route.Sniff
		}
		if index < 0 {
			break
		}
		b, taken = b.next[index], append(taken, index)
	}
	return b, taken, route.Yes
}

// treeDialer dials each connection of a rule along the path its routes give it through the tree of the forward way.
type treeDialer struct {
	rule string
	env  *route.Env
	root *branch
}

func (d *treeDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	r := dialRequest(ctx, network, address)
	matchCtx, cancel := context.WithTimeout(ctx, routeTimeout)
	b, taken, _ := d.root.follow(matchCtx, d.env, &r)
	cancel()
	path := routePath(taken)
	if b.table != nil {
		// It matched none of the routes of the fork it came to.
		path = strings.TrimPrefix(path+"."+metrics.RouteNone, ".")
	}
	metrics.SetRoute(ctx, path)
	if len(taken) != 0 {
		log.Info(i18n.Route(), "address", address, "rule", d.rule, "route", routePath(taken), "to", b.label)
	}
	if b.leave == nil {
		// As a target that refuses the connection, which a capture then resets and a proxy listener answers.
		return nil, &net.OpError{Op: "dial", Net: network, Err: fmt.Errorf("rejected by route %s of rule %q: %w", routePath(taken), d.rule, syscall.ECONNREFUSED)}
	}
	metrics.SetExit(ctx, b.exit)
	return b.leave.DialContext(ctx, network, address)
}

// routePath names a route by the indexes of the routes that lead to it, as 2.0: the first route after the way of
// the third.
func routePath(taken []int) string {
	parts := make([]string, len(taken))
	for i, index := range taken {
		parts[i] = strconv.Itoa(index)
	}
	return strings.Join(parts, ".")
}

// dialRequest is what is known of a dial of network to address as it comes to the dialer of a rule, which is all that
// will be: the domain and the protocol sniffing found, if its flow was sniffed, and its client are in ctx.
func dialRequest(ctx context.Context, network, address string) route.Request {
	r := route.NewRequest(network, address)
	if r.Domain == "" {
		r.Domain = netflow.Domain(ctx)
	}
	r.Protocol = string(sniff.ProtocolOf(ctx))
	r.Source, r.SourceNetwork = clientOf(ctx)
	r.Sniffed = true
	return r
}

// clientOf is the address the client of a dial connects from, as ctx tells it, and the network of its socket, which
// for the UDP a client of a proxy listener asks is its TCP.
func clientOf(ctx context.Context) (netip.AddrPort, string) {
	addr := netflow.ClientAddr(ctx)
	if addr == nil {
		return netip.AddrPort{}, ""
	}
	network := addr.Network()
	for _, family := range []string{"tcp", "udp"} {
		if strings.HasPrefix(network, family) {
			network = family
		}
	}
	return addrport.Of(addr), network
}

// flowRequest is what is known of a captured flow before it is sniffed and dialled. A flow to a fake address is known
// by its domain alone, as its dial is, see fakeip.DomainDialer.
func flowRequest(ctx context.Context, f netflow.Flow, pool *fakeip.Pool) route.Request {
	target := addrport.Unmap(f.Target())
	r := route.Request{
		Network:  f.Network(),
		Domain:   netflow.Domain(ctx),
		Addr:     target.Addr(),
		Port:     target.Port(),
		Source:   addrport.Unmap(f.Client()),
		Protocol: string(sniff.ProtocolOf(ctx)),
	}
	r.Sniffed = r.Protocol != ""
	if pool != nil && pool.Contains(r.Addr) {
		r.Addr = netip.Addr{}
	}
	return r
}

// wayBuilder builds the dialers of the tree of the forward way of a rule.
type wayBuilder struct {
	ctx context.Context
	// base dials from this machine, and direct is what the routes of action direct dial through.
	base, direct bridge.Dialer
	// epoch changes when the sockets of base leave this machine another way, see Engine.captureEpoch.
	epoch *proxy.Epoch
	// hops counts the traffic of each hop, by its index in the tree; nil counts none.
	hops proxy.HopWrapper
	// finish makes of the chain through some hops, or through none, the dialer of the connections that leave after
	// them, from the hop at exit, -1 for this machine.
	finish func(chain bridge.Dialer, exit int, hops bool) (bridge.Dialer, error)
	// next is the index, in the tree, of the first hop of the way built next.
	next int
	// rule, unless nil, builds the dialer of the rule called name, which the routes that name it hand their
	// connections to, see config.Route.Rule.
	rule func(name string) (bridge.Dialer, error)
}

// way builds the hops of nodes after trunk, the chain through the hops before them, of which exit is the last and
// any tells whether there are some: it returns the chain through them all, the dialer of the connections that leave
// after them, and the last of them.
func (w *wayBuilder) way(trunk bridge.Dialer, exit int, any bool, nodes []bridgeconfig.Node) (bridge.Dialer, bridge.Dialer, int, error) {
	first := w.next
	w.next += len(nodes)
	var hops proxy.HopWrapper
	if w.hops != nil {
		hops = func(index int, url string, dialer bridge.Dialer) bridge.Dialer {
			return w.hops(first+index, url, dialer)
		}
	}
	chain, err := proxy.ExtendChainDialer(w.ctx, w.base, trunk, nodes, w.epoch, hops)
	if err != nil {
		return nil, nil, 0, err
	}
	if len(nodes) != 0 {
		exit, any = first, true
	}
	leave, err := w.finish(chain, exit, any)
	if err != nil {
		return nil, nil, 0, err
	}
	return chain, leave, exit, nil
}

// exitDialer tells the dials it makes, those of the DNS queries a way carries for its rule, that they leave the
// forward way after the hop at exit, see metrics.SetExit.
type exitDialer struct {
	bridge.Dialer
	exit int
}

func (d exitDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	metrics.SetExit(ctx, d.exit)
	return d.Dialer.DialContext(ctx, network, address)
}

// fork gives the branches after b, compiled of routes, their dialers: those of a route go on through its way after
// trunk, the chain through the hops before the fork, of which exit is the last and any tells whether there are some,
// from this machine, as the rule it names forwards them, or nowhere.
func (w *wayBuilder) fork(b *branch, routes []config.Route, trunk bridge.Dialer, exit int, any bool) error {
	for i, r := range routes {
		next := b.next[i]
		switch {
		case r.Rule != "":
			if w.rule == nil {
				return fmt.Errorf("routes[%d].rule %q: no rule is handed connections here", i, r.Rule)
			}
			leave, err := w.rule(r.Rule)
			if err != nil {
				return fmt.Errorf("routes[%d].rule %q: %w", i, r.Rule, err)
			}
			// What that rule tells of its own dials, such as its routes, is not of this one.
			next.leave, next.exit, next.label = metrics.Untraced(leave), -1, "rule "+r.Rule
		case r.Action == config.RouteDirect:
			next.leave, next.exit, next.label = w.direct, -1, r.Action
		case r.Action == config.RouteReject:
			next.exit, next.label = -1, r.Action
		default:
			chain, leave, last, err := w.way(trunk, exit, any, r.Way)
			if err != nil {
				return fmt.Errorf("routes[%d].way: %w", i, err)
			}
			next.leave, next.exit, next.label = leave, last, "hop "+strconv.Itoa(last+1)
			if last < 0 {
				next.label = "this machine"
			}
			if err := w.fork(next, r.Routes, chain, last, any || len(r.Way) != 0); err != nil {
				return fmt.Errorf("routes[%d].%w", i, err)
			}
		}
	}
	return nil
}

// Lists tells the state of the lists of the config; see api.Runtime.
func (e *Engine) Lists() []lists.Status {
	if statuses := e.lists.Status(); statuses != nil {
		return statuses
	}
	return []lists.Status{}
}

// RefreshList loads the list name again now; see api.Runtime.
func (e *Engine) RefreshList(name string) error { return e.lists.Refresh(name) }

// HostsFiles tells the state of the hosts files of the DNS of the config; see api.Runtime.
func (e *Engine) HostsFiles() []lists.Status {
	if statuses := e.hostsFiles.Status(); statuses != nil {
		return statuses
	}
	return []lists.Status{}
}

// RefreshHostsFiles loads the hosts files of the DNS name again now; see api.Runtime.
func (e *Engine) RefreshHostsFiles(name string) error {
	if e.hostsFiles.Refresh(name) != nil {
		return fmt.Errorf("DNS %q has no hosts files", name)
	}
	return nil
}

// tracePort is the port of a traced connection whose address names none: that of its protocol, 443 for one of none
// of these.
func tracePort(protocol string) uint16 {
	switch protocol {
	case "http":
		return 80
	case "ssh":
		return 22
	case "socks4", "socks5":
		return 1080
	}
	return 443
}

// TraceRoute tells the path a connection would take along routes; see api.Runtime. The connection is matched by the
// domain or the address given and by protocol, as though sniffing told it; with no protocol, sniffing told none of
// them, and a route of a protocol matches it not.
func (e *Engine) TraceRoute(ctx context.Context, routes []config.Route, network, address, protocol string) (api.RouteTrace, error) {
	root, err := forkOf(routes, e.routedRule)
	if err != nil {
		return api.RouteTrace{}, err
	}
	address = strings.TrimSpace(address)
	if address == "" {
		return api.RouteTrace{}, errors.New("address is empty: give a domain or an address, with or without a port")
	}
	if protocol != "" && !slices.Contains(route.Protocols, protocol) {
		return api.RouteTrace{}, fmt.Errorf("protocol %q is none of %s", protocol, strings.Join(route.Protocols, ", "))
	}
	if network == "" {
		network = "tcp"
		if protocol == "quic" {
			network = "udp"
		}
	}
	r := route.NewRequest(network, address)
	if r.Network != "tcp" && r.Network != "udp" {
		return api.RouteTrace{}, fmt.Errorf("network %q is neither tcp nor udp", network)
	}
	if protocol == "quic" && r.Network != "udp" || protocol != "quic" && protocol != "" && protocol != "unknown" && r.Network != "tcp" {
		return api.RouteTrace{}, fmt.Errorf("protocol %s is not carried over %s", protocol, r.Network)
	}
	if r.Port == 0 {
		r.Port = tracePort(protocol)
	}
	r.Protocol, r.Sniffed = protocol, true
	ctx, cancel := context.WithTimeout(ctx, routeTimeout)
	defer cancel()
	env := e.routeEnv()
	last, taken, _ := root.follow(ctx, env, &r)
	trace := api.RouteTrace{Path: taken, Network: r.Network, Protocol: protocol, Domain: r.Domain, Port: int(r.Port)}
	if trace.Path == nil {
		trace.Path = []int{}
	}
	// On along the routes of the rules the path hands the connection to.
	for last.rule != "" {
		handoff := api.RouteHandoff{Rule: last.rule, Path: []int{}}
		if last.via == nil {
			trace.Rules = append(trace.Rules, handoff)
			break
		}
		var path []int
		last, path, _ = last.via.follow(ctx, env, &r)
		handoff.Path = append(handoff.Path, path...)
		trace.Rules = append(trace.Rules, handoff)
	}
	if r.Addr.IsValid() {
		trace.Address = r.Addr.String()
	}
	addrs, locations := r.Asked()
	if r.Domain != "" {
		for _, addr := range addrs {
			trace.Addresses = append(trace.Addresses, addr.String())
		}
	}
	for _, location := range locations {
		trace.Locations = append(trace.Locations, api.RouteLocation{Country: location.Country, ASN: location.ASN, Private: location.Private})
	}
	return trace, nil
}

// routeEnv is what the routes ask the engine: the addresses of a domain, the location of an address, the lists and
// the process of a client of this machine.
func (e *Engine) routeEnv() *route.Env {
	return &route.Env{Resolve: e.resolveDomain, Locate: e.locate, List: e.lists.Get, Process: processOf}
}

// resolveDomain returns the addresses domain resolves to on this machine, as ip_location.resolve_domains allows. A
// capture that answers the queries of this machine with fake addresses has them turned back into real ones, which the
// servers of the capture answer.
func (e *Engine) resolveDomain(ctx context.Context, domain string) ([]netip.Addr, error) {
	addrs, err := e.geo.ResolveHost(ctx, domain)
	pool := e.fakeIP.Load()
	if err != nil || pool == nil {
		return addrs, err
	}
	var real []netip.Addr
	for _, addr := range addrs {
		if !pool.Contains(addr) {
			real = append(real, addr)
			continue
		}
		if resolved, err := pool.Resolve(ctx, addr); err == nil {
			real = append(real, resolved...)
		}
	}
	return real, nil
}

// locate tells where addr is by the databases of ip_location; an address that is not public is private, with or
// without them.
func (e *Engine) locate(ctx context.Context, addr netip.Addr) (route.Location, error) {
	if !geoip.Public(addr) {
		return route.Location{Private: true}, nil
	}
	info, err := e.geo.Resolve(ctx, addr)
	return route.Location{Country: info.Country, ASN: info.ASN}, err
}

// sniffsFlow tells the flows of a capture carried by rule that are sniffed before they are dialled, for the routes of
// its forward way to match them by their protocol and their domain: those the first route that may match depends on
// it for, at the fork the routes before it lead the flow to. It is nil for a rule whose routes match by neither.
func (e *Engine) sniffsFlow(rule config.Rule) func(context.Context, netflow.Flow) bool {
	root, err := forkOf(rule.Forward.Routes, e.routedRule)
	if err != nil || !root.sniffs() {
		return nil
	}
	env := e.routeEnv()
	return func(ctx context.Context, f netflow.Flow) bool {
		r := flowRequest(ctx, f, e.fakeIP.Load())
		if r.Sniffed {
			return false
		}
		ctx, cancel := context.WithTimeout(ctx, routeTimeout)
		defer cancel()
		return root.waitsForSniff(ctx, env, &r)
	}
}

// routedRule is the rule of the config called name, which a route may hand connections to, see config.Route.Rule.
func (e *Engine) routedRule(name string) (config.Rule, bool) {
	rules := e.routedRules.Load()
	if rules == nil {
		return config.Rule{}, false
	}
	rule, ok := (*rules)[name]
	return rule, ok
}

// configureLists makes the lists of conf those the routes match by, and its hosts files those the DNS answer by,
// downloaded under the config directory, each through the forward way of the rule it downloads through, its
// download_rule or else the default download_rule of conf, or directly without one.
func (e *Engine) configureLists(conf *config.Config, policy rulePolicy) error {
	dir := e.store.Dir()
	listSources, hostsLists := conf.ListSources(dir), conf.HostsLists(dir)
	err := e.configureListDownloads(conf, policy, listSources, hostsLists)
	e.lists.Configure(config.ListCacheDir(dir), listSources)
	e.hostsFiles.Configure(config.HostsCacheDir(dir), hostsLists)
	return err
}

// logList logs what became of a load of a list.
func logList(name string, source int, status lists.SourceStatus) {
	if status.Error != "" {
		// Off the load, which the alert of the error would hold up.
		go log.Error(fmt.Errorf("%s", status.Error), i18n.List(), "list", name, "source", source+1)
		return
	}
	log.Info(i18n.List(), "list", name, "source", source+1, "format", status.Format, "entries", status.Entries,
		"ignored", status.Ignored, "skipped", status.Skipped)
}

// saveListFormat writes the format auto-detection told of the source index of the list name into the config, as
// though chosen: the config then says how the source is read, and the next reload reads it so. A config changed since
// the source was configured keeps its change.
func (e *Engine) saveListFormat(name string, index int, source lists.Source, format string) {
	if e.store == nil {
		return
	}
	saved, err := e.store.SaveListFormat(name, index, source, format)
	if err != nil {
		log.Warn(i18n.List(), "list", name, "source", index+1, "format", format, "err", err)
		return
	}
	if saved {
		log.Info(i18n.List(), "list", name, "source", index+1, "format", format, "saved", true)
	}
}

// logHostsFile logs what became of a load of a hosts file of a DNS.
func logHostsFile(name string, file int, status lists.SourceStatus) {
	if status.Error != "" {
		go log.Error(fmt.Errorf("%s", status.Error), i18n.OpenFile(), "dns", name, "hosts_file", file+1)
		return
	}
	log.Info(i18n.OpenFile(), "dns", name, "hosts_file", file+1, "entries", status.Entries, "skipped", status.Skipped)
}
