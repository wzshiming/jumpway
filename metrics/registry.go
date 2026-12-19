package metrics

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/sockowner"
)

// tickInterval is the sampling window of the transfer rates.
const tickInterval = time.Second

// Registry holds the statistics of the enabled rules and their live connections.
type Registry struct {
	mu       sync.RWMutex
	nextID   atomic.Uint64
	since    time.Time
	lastTick time.Time
	rules    map[string]*Rule
	order    []string
	live     map[uint64]*liveConn
	// lookup finds the owners of the client sockets of local connections, keyed by socket.
	lookup    func(context.Context, []sockowner.Socket) (map[sockowner.Socket]sockowner.Process, error)
	resolving sync.Mutex
	hosts     hosts
}

// NewRegistry is an empty registry; Sync installs its rules and Run samples its rates.
func NewRegistry() *Registry {
	now := time.Now()
	return &Registry{
		since:    now,
		lastTick: now,
		rules:    make(map[string]*Rule),
		live:     make(map[uint64]*liveConn),
		lookup:   sockowner.Lookup,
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
		entry.ways[Listen] = entry.syncWay(Listen, config.Forward{Way: rule.Listen.Way}.Tree(), counters)
		entry.ways[Forward] = entry.syncWay(Forward, rule.Forward.Tree(), counters)
		entry.forks = len(rule.Forward.Way) == 0 && len(rule.Forward.Routes) != 0
		// A path names another route once the routes change: their counts start afresh.
		if routes := routesOf(rule.Forward.Routes); routes != entry.routesOf {
			entry.routes, entry.routesOf = nil, routes
		}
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

// Rule is the statistics of the enabled rule named name, or nil.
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

// Reset zeroes every statistic and forgets the targets without live connections.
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

// Run samples the transfer rates every tickInterval until ctx is done.
func (r *Registry) Run(ctx context.Context) {
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			rebaseTransferClock(now)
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
		for _, count := range rule.routes {
			visit(count)
		}
	}
}

// routesOf is routes as a string that differs for any other routes.
func routesOf(routes []config.Route) string {
	if len(routes) == 0 {
		return ""
	}
	data, err := json.Marshal(routes)
	if err != nil {
		return fmt.Sprint(routes)
	}
	return string(data)
}
