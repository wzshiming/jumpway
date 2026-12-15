package metrics

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wzshiming/bridge"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/sockowner"
)

// Role tells the two ways of a rule apart: the way its listener is reached through and the way it forwards through.
type Role int

const (
	Listen Role = iota
	Forward
)

// MaxTargets is how many targets a rule keeps counting; a new one beyond it evicts the least recently active,
// idle ones first.
const MaxTargets = 1000

// Registry holds the counters of every enabled rule and the connections they carry.
type Registry struct {
	mu        sync.RWMutex
	nextID    atomic.Uint64
	since     time.Time
	lastTick  time.Time
	rules     map[string]*Rule
	order     []string
	live      map[uint64]*live
	lookup    func(context.Context) (map[sockowner.Socket]sockowner.Process, error)
	resolving sync.Mutex
	hosts     hosts
}

// Rule is the counters of one rule: its own, those of each hop of its ways, and those of its targets.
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

// transport is tcp or udp, the transport of network: udp for udp, udp4 and udp6, tcp for the rest.
func transport(network string) string {
	if strings.HasPrefix(network, "udp") {
		return "udp"
	}
	return "tcp"
}

type live struct {
	id   uint64
	rule *Rule
	// network is the transport the connection was dialed over: tcp or udp.
	network string
	client  string
	// clientNetwork is the transport the client reached this machine over: tcp or udp.
	clientNetwork string
	pending       sockowner.Socket
	process       sockowner.Process
	target        string
	host          string
	via           string
	path          []PathHop
	started       time.Time
	count         *counter
	// conn is what Registry.Disconnect closes: the connection, or the whole UDP session of a peer.
	conn io.Closer
}

// NewRegistry is an empty registry; Sync adds the rules and Run keeps the rates current.
func NewRegistry() *Registry {
	now := time.Now()
	return &Registry{
		since:    now,
		lastTick: now,
		rules:    make(map[string]*Rule),
		live:     make(map[uint64]*live),
		lookup:   sockowner.Owners,
	}
}

// Sync installs the enabled rules; the rule named tunRule owns the TUN device's addresses as local.
func (r *Registry) Sync(rules []config.Rule, tunRule string, tunAddresses []netip.Prefix) {
	r.mu.Lock()
	defer r.mu.Unlock()
	updated := make(map[string]*Rule, len(rules))
	order := make([]string, 0, len(rules))
	for _, rule := range rules {
		entry := r.rules[rule.Name]
		if entry == nil {
			entry = &Rule{registry: r, name: rule.Name, count: newCounter(r.lastTick), targets: make(map[targetKey]*counter)}
		}
		counters := make(map[hopKey]*counter)
		entry.ways[Listen] = entry.syncWay(Listen, rule.Listen.Way, counters)
		entry.ways[Forward] = entry.syncWay(Forward, rule.Forward.Way, counters)
		entry.counters = counters
		entry.local = nil
		if rule.Name == tunRule {
			for _, prefix := range tunAddresses {
				entry.local = append(entry.local, prefix.Addr())
			}
		}
		updated[rule.Name] = entry
		order = append(order, rule.Name)
	}
	r.rules = updated
	r.order = order
	for id, entry := range r.live {
		if updated[entry.rule.name] != entry.rule {
			delete(r.live, id)
		}
	}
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

// RecordDNS learns from reply, a DNS response sent to a client, the names of the addresses it answers with.
func (r *Registry) RecordDNS(reply []byte) {
	r.hosts.record(reply)
}

// Host is the name a DNS reply last answered with ip, or empty.
func (r *Registry) Host(ip netip.Addr) string {
	return r.hosts.lookup(ip)
}

// Since is when the statistics were last reset.
func (r *Registry) Since() time.Time {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.since
}

// TUNAddresses are the TUN device's addresses, the local addresses of the sockets it captures.
func (r *Registry) TUNAddresses() []netip.Addr {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var addresses []netip.Addr
	for _, rule := range r.rules {
		addresses = append(addresses, rule.local...)
	}
	return addresses
}

// Rule is the counters of the named rule, nil unless Sync installed it.
func (r *Registry) Rule(name string) *Rule {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.rules[name]
}

// Disconnect closes the live connection id.
func (r *Registry) Disconnect(id uint64) error {
	r.mu.RLock()
	entry := r.live[id]
	r.mu.RUnlock()
	if entry == nil {
		return fmt.Errorf("connection %d not found", id)
	}
	return entry.conn.Close()
}

// WrapListener counts the connections accepted from inner in the rule's own stats.
func (r *Rule) WrapListener(inner net.Listener) net.Listener {
	return &listener{Listener: inner, count: r.count}
}

// WrapConn counts inner, a conn accepted from a client, in the rule's own stats until it is closed.
func (r *Rule) WrapConn(inner net.Conn) net.Conn {
	return newConn(inner, r.count, true).exposed()
}

// HopWrapper counts the dials of each hop of the role's way, as a proxy.HopWrapper.
func (r *Rule) HopWrapper(role Role) func(index int, url string, d bridge.Dialer) bridge.Dialer {
	return func(index int, raw string, inner bridge.Dialer) bridge.Dialer {
		count, url := r.hopCounter(role, index, raw)
		return &dialer{inner: inner, count: count, url: url, index: index, role: role}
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

// Reset zeroes every counter and drops the targets no live connection uses.
func (r *Registry) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	r.since = now
	r.eachCounter(func(count *counter) { count.reset(r.lastTick) })
	kept := make(map[*counter]bool, len(r.live))
	for _, entry := range r.live {
		entry.count.reset(r.lastTick)
		entry.started = now
		kept[entry.rule.targets[targetKey{network: entry.network, address: entry.target, via: entry.via}]] = true
	}
	for _, rule := range r.rules {
		for key, count := range rule.targets {
			if !kept[count] {
				delete(rule.targets, key)
			}
		}
		rule.targetsEvicted = 0
		for _, way := range rule.ways {
			for index := range way {
				way[index].peakUp, way[index].peakDown = 0, 0
			}
		}
	}
}

// Run updates the rates every second until ctx is done.
func (r *Registry) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			r.tick(now)
		}
	}
}

func (r *Registry) tick(now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastTick = now
	r.eachCounter(func(count *counter) { count.tick(now) })
	for _, entry := range r.live {
		entry.count.tick(now)
	}
	for _, rule := range r.rules {
		for _, way := range rule.ways {
			for index := range way {
				hop := &way[index]
				var up, down int64
				for _, count := range hop.uniqueCounters() {
					up += count.rateUp.Load()
					down += count.rateDown.Load()
				}
				hop.peakUp = max(hop.peakUp, up)
				hop.peakDown = max(hop.peakDown, down)
			}
		}
	}
}

func (r *Registry) eachCounter(visit func(*counter)) {
	for _, rule := range r.rules {
		visit(rule.count)
		for _, count := range rule.counters {
			visit(count)
		}
		for _, count := range rule.targets {
			visit(count)
		}
	}
}

func redact(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "<invalid url>"
	}
	return parsed.Redacted()
}

// endpoint keeps scheme and host:port only, so targets group by the exit server they went through.
func endpoint(redacted string) string {
	parsed, err := url.Parse(redacted)
	if err != nil || parsed.Host == "" {
		return redacted
	}
	return parsed.Scheme + "://" + parsed.Host
}
