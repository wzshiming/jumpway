package engine

import (
	"context"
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
}

// forkOf compiles routes, which Validate checked, and those after their ways, into the branches they lead to, which
// have no dialers yet: the fork after the way of a rule. It is a branch without a table for no routes.
func forkOf(routes []config.Route) (*branch, error) {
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
		if b.next[i], err = forkOf(r.Routes); err != nil {
			return nil, fmt.Errorf("routes[%d].%w", i, err)
		}
	}
	return b, nil
}

// sniffs tells whether a route after b, at any depth, may need what sniffing finds.
func (b *branch) sniffs() bool {
	return b.table.Sniffs() || slices.ContainsFunc(b.next, (*branch).sniffs)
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
	r.Source = addrport.Of(netflow.ClientAddr(ctx))
	r.Sniffed = true
	return r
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
	// hops counts the traffic of each hop, by its index in the tree; nil counts none.
	hops proxy.HopWrapper
	// finish makes of the chain through some hops, or through none, the dialer of the connections that leave after
	// them, from the hop at exit, -1 for this machine.
	finish func(chain bridge.Dialer, exit int, hops bool) (bridge.Dialer, error)
	// next is the index, in the tree, of the first hop of the way built next.
	next int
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
	chain, err := proxy.ExtendChainDialer(w.ctx, w.base, trunk, nodes, hops)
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
// from this machine, or nowhere.
func (w *wayBuilder) fork(b *branch, routes []config.Route, trunk bridge.Dialer, exit int, any bool) error {
	for i, r := range routes {
		next := b.next[i]
		switch r.Action {
		case config.RouteDirect:
			next.leave, next.exit, next.label = w.direct, -1, r.Action
		case config.RouteReject:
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

// routeEnv is what the routes ask the engine: the addresses of a domain, the location of an address and the lists.
func (e *Engine) routeEnv() *route.Env {
	return &route.Env{Resolve: e.resolveDomain, Locate: e.locate, List: e.lists.Get}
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
	root, err := forkOf(rule.Forward.Routes)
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
		_, _, result := root.follow(ctx, env, &r)
		return result == route.Sniff
	}
}

// configureLists makes the lists of conf those the routes match by, downloaded under the config directory.
func (e *Engine) configureLists(conf *config.Config) {
	dir := e.store.Dir()
	e.lists.Configure(config.ListCacheDir(dir), conf.ListSources(dir))
}

// logList logs what became of a load of a list.
func logList(status lists.Status) {
	if status.Error != "" {
		// Off the load, which the alert of the error would hold up.
		go log.Error(fmt.Errorf("%s", status.Error), i18n.List(), "list", status.Name)
		return
	}
	log.Info(i18n.List(), "list", status.Name, "entries", status.Entries, "skipped", status.Skipped)
}
