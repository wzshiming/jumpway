package metrics

import (
	"net"
	"net/netip"
	"slices"

	"github.com/wzshiming/bridge"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/sockowner"
)

type Role int

const (
	Listen Role = iota
	Forward
)

const MaxTargets = 1000

type Rule struct {
	registry       *Registry
	name           string
	count          *counter
	ways           [2][]hop
	counters       map[hopKey]*counter
	targets        map[targetKey]*counter
	targetsEvicted int64
	// local are the rule's TUN addresses, the client addresses of connections arriving through the TUN.
	local []netip.Addr
}

type hopKey struct {
	role  Role
	index int
	url   string
}

type hop struct {
	urls             []urlCounter
	peakUp, peakDown int64
}

// URLs that redact to the same string share one counter.
func (h *hop) uniqueCounters() []*counter {
	counters := make([]*counter, 0, len(h.urls))
	seen := make(map[*counter]bool, len(h.urls))
	for _, entry := range h.urls {
		if !seen[entry.count] {
			seen[entry.count] = true
			counters = append(counters, entry.count)
		}
	}
	return counters
}

type urlCounter struct {
	url   string
	count *counter
}

type targetKey struct {
	network string
	address string
	via     string
}

func (r *Rule) syncWay(role Role, nodes []bridgeconfig.Node, counters map[hopKey]*counter) []hop {
	way := make([]hop, len(nodes))
	for index, node := range nodes {
		if index < len(r.ways[role]) {
			way[index].peakUp = r.ways[role][index].peakUp
			way[index].peakDown = r.ways[role][index].peakDown
		}
		way[index].urls = make([]urlCounter, 0, len(node.LB))
		for _, raw := range node.LB {
			key := hopKey{role: role, index: index, url: redact(raw)}
			count := counters[key]
			if count == nil {
				count = r.counters[key]
				if count == nil {
					count = newCounter(r.registry.lastTick)
				}
				counters[key] = count
			}
			way[index].urls = append(way[index].urls, urlCounter{url: key.url, count: count})
		}
	}
	return way
}

func (r *Rule) WrapDialer(inner bridge.Dialer) bridge.Dialer {
	return &ruleDialer{inner: inner, rule: r}
}

func (r *Rule) WrapListener(inner net.Listener) net.Listener {
	return &listener{Listener: inner, count: r.count}
}

// WrapConn counts inner, a conn accepted from a client, in the rule's own stats until it is closed.
func (r *Rule) WrapConn(inner net.Conn) net.Conn {
	return newConn(inner, r.count, true).exposed()
}

func (r *Rule) HopWrapper(role Role) func(index int, url string, d bridge.Dialer) bridge.Dialer {
	return func(index int, raw string, inner bridge.Dialer) bridge.Dialer {
		count, url := r.hopCounter(role, index, raw)
		return &hopDialer{inner: inner, count: count, url: url, index: index, role: role}
	}
}

// hopCounter is the counter of raw at hop index in role, added to the way unless known, and its redacted URL.
func (r *Rule) hopCounter(role Role, index int, raw string) (*counter, string) {
	key := hopKey{role: role, index: index, url: redact(raw)}
	r.registry.mu.Lock()
	defer r.registry.mu.Unlock()
	count := r.counters[key]
	if count == nil {
		count = newCounter(r.registry.lastTick)
		r.counters[key] = count
		for len(r.ways[role]) <= index {
			r.ways[role] = append(r.ways[role], hop{})
		}
		r.ways[role][index].urls = append(r.ways[role][index].urls, urlCounter{url: key.url, count: count})
	}
	return count, key.url
}

func (r *Rule) target(key targetKey) *counter {
	if count := r.targets[key]; count != nil {
		return count
	}
	if len(r.targets) == MaxTargets {
		var oldest targetKey
		var oldestTime int64
		var oldestIdle bool
		found := false
		for key, count := range r.targets {
			idle := count.active.Load() == 0
			lastActive := count.lastActive.Load()
			if !found || idle && !oldestIdle || idle == oldestIdle && lastActive < oldestTime {
				oldest, oldestTime, oldestIdle = key, lastActive, idle
				found = true
			}
		}
		delete(r.targets, oldest)
		r.targetsEvicted++
	}
	count := newCounter(r.registry.lastTick)
	r.targets[key] = count
	return count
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
