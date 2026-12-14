package metrics

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway"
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
	return newConn(connected, d.count, false), nil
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
	key := targetKey{address: address, via: endpoint(trace.urls[0])}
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
		return wrapped, nil
	}
	path := make([]PathHop, len(d.rule.ways[Forward]))
	for index := range path {
		url, dialed := trace.urls[index]
		if urls := d.rule.ways[Forward][index].urls; !dialed && len(urls) > 0 {
			url = urls[0].url
			for _, candidate := range urls[1:] {
				if candidate.url != url {
					url = ""
					break
				}
			}
		}
		path[index] = PathHop{Index: index, URL: url, Dialed: dialed}
	}
	entry := &live{
		id:      registry.nextID.Add(1),
		rule:    d.rule,
		target:  address,
		via:     key.via,
		path:    path,
		started: now,
		count:   newCounter(registry.lastTick),
		conn:    wrapped,
	}
	if client := jumpway.ClientAddr(ctx); client != nil {
		entry.client = client.String()
		// A client of a stream transport, such as tcp4 or unix, counts as tcp.
		entry.clientNetwork = clientTransport(client.Network())
	}
	if len(d.rule.ways[Listen]) == 0 {
		if addr, err := netip.ParseAddrPort(entry.client); err == nil && addr.Addr().Unmap().IsLoopback() {
			entry.pending = sockowner.Socket{Network: entry.clientNetwork, Addr: netip.AddrPortFrom(addr.Addr().Unmap(), addr.Port())}
		}
	}
	wrapped.extra = entry.count
	registry.live[entry.id] = entry
	wrapped.onClose = func() {
		registry.mu.Lock()
		delete(registry.live, entry.id)
		registry.mu.Unlock()
	}
	return wrapped, nil
}

// clientTransport is udp for a client that reached this machine over UDP, else tcp.
func clientTransport(network string) string {
	if network == "udp" || network == "udp4" || network == "udp6" {
		return "udp"
	}
	return "tcp"
}
