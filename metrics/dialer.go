package metrics

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/proxy"
	"github.com/wzshiming/jumpway/sockowner"
)

type dialer struct {
	inner bridge.Dialer
	count *counter
	url   string
	index int
	role  Role
}

func (d *dialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	started := time.Now()
	connected, err := d.inner.DialContext(ctx, network, address)
	now := time.Now()
	d.count.dial(now.Sub(started), now, err)
	if trace, ok := ctx.Value(traceKey{}).(*pathTrace); ok && d.role == Forward {
		trace.mu.Lock()
		trace.urls[d.index] = d.url
		trace.mu.Unlock()
	}
	if err != nil {
		return nil, err
	}
	return newConn(connected, d.count, false).exposed(), nil
}

func (d *dialer) Listen(ctx context.Context, network, address string) (net.Listener, error) {
	config, ok := d.inner.(bridge.ListenConfig)
	if !ok {
		return nil, fmt.Errorf("metrics: dialer does not support listening: %w", errors.ErrUnsupported)
	}
	listening, err := config.Listen(ctx, network, address)
	if err != nil {
		return nil, err
	}
	return &listener{Listener: listening, count: d.count}, nil
}

type traceKey struct{}

type pathTrace struct {
	mu   sync.Mutex
	urls map[int]string
}

type ruleDialer struct {
	inner bridge.Dialer
	rule  *Rule
}

func (r *Rule) WrapDialer(inner bridge.Dialer) bridge.Dialer {
	return &ruleDialer{inner: inner, rule: r}
}

func (d *ruleDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	trace := &pathTrace{urls: make(map[int]string)}
	ctx = context.WithValue(ctx, traceKey{}, trace)
	started := time.Now()
	connected, err := d.inner.DialContext(ctx, network, address)
	now := time.Now()
	trace.mu.Lock()
	defer trace.mu.Unlock()
	key := targetKey{network: transport(network), address: address, via: endpoint(trace.urls[0])}
	registry := d.rule.registry
	registry.mu.Lock()
	defer registry.mu.Unlock()
	d.rule.count.dial(now.Sub(started), now, err)
	count := d.rule.target(key)
	count.dial(now.Sub(started), now, err)
	if err != nil {
		return nil, err
	}
	wrapped := newConn(connected, count, false)
	if registry.rules[d.rule.name] != d.rule {
		return wrapped.exposed(), nil
	}
	entry := &live{
		id:      registry.nextID.Add(1),
		rule:    d.rule,
		network: key.network,
		client:  clientAddr(ctx),
		// A client of a stream transport, such as tcp4 or unix, counts as tcp.
		clientNetwork: transport(clientNetwork(ctx)),
		target:        address,
		host:          registry.hosts.host(address),
		via:           key.via,
		path:          d.rule.path(trace.urls),
		started:       now,
		count:         newCounter(registry.lastTick),
		conn:          wrapped,
	}
	entry.pending = d.rule.pending(clientNetwork(ctx), entry.client)
	wrapped.extra = entry.count
	registry.live[entry.id] = entry
	wrapped.onClose = func() {
		registry.mu.Lock()
		delete(registry.live, entry.id)
		registry.mu.Unlock()
	}
	return wrapped.exposed(), nil
}

// path is the forward route of a connection whose dialed hops are dialed, other hops inferred from the rule's URLs.
func (r *Rule) path(dialed map[int]string) []PathHop {
	path := make([]PathHop, len(r.ways[Forward]))
	for index := range path {
		url, ok := dialed[index]
		if urls := r.ways[Forward][index].urls; !ok && len(urls) > 0 {
			url = urls[0].url
			for _, candidate := range urls[1:] {
				if candidate.url != url {
					url = ""
					break
				}
			}
		}
		path[index] = PathHop{Index: index, URL: url, Dialed: ok}
	}
	return path
}

// pending is the client socket whose process a snapshot looks up, or zero when client is not local to this machine.
func (r *Rule) pending(network, client string) sockowner.Socket {
	if len(r.ways[Listen]) != 0 {
		return sockowner.Socket{}
	}
	addr, err := netip.ParseAddrPort(client)
	if err != nil {
		return sockowner.Socket{}
	}
	network = transport(network)
	if ip := addr.Addr().Unmap(); ip.IsLoopback() || slices.Contains(r.local, ip) {
		return sockowner.Socket{Network: network, Addr: netip.AddrPortFrom(ip, addr.Port())}
	}
	return sockowner.Socket{}
}

// clientAddr is the address of the client in ctx, empty without one.
func clientAddr(ctx context.Context) string {
	if addr := proxy.ClientAddr(ctx); addr != nil {
		return addr.String()
	}
	return ""
}

// clientNetwork is the network of the client in ctx, such as tcp or udp, empty without one.
func clientNetwork(ctx context.Context) string {
	if addr := proxy.ClientAddr(ctx); addr != nil {
		return addr.Network()
	}
	return ""
}
