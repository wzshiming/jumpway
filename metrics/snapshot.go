package metrics

import (
	"sort"
	"sync/atomic"
	"time"
)

// Snapshot is the current statistics, after resolving the processes of new local connections.
//
// It holds the registry's lock only to copy what dials, closes, ticks and resets change under it; the counters, which
// are atomic, are read after releasing it, so that new and closing connections do not wait for a snapshot of many
// targets. A snapshot taken while the statistics are reset may therefore show some counters from before the reset.
func (r *Registry) Snapshot() Snapshot {
	r.resolveProcesses()
	return r.capture().snapshot(&r.hosts)
}

// Summary is the current totals of the rules, without the hops, targets and connections of a Snapshot.
func (r *Registry) Summary() Summary {
	r.mu.RLock()
	since := r.since
	rules := make([]*Rule, 0, len(r.order))
	for _, name := range r.order {
		rules = append(rules, r.rules[name])
	}
	r.mu.RUnlock()
	summary := Summary{Since: since.Format(time.RFC3339), Rules: make([]RuleSummary, 0, len(rules))}
	for _, rule := range rules {
		summary.Rules = append(summary.Rules, RuleSummary{Name: rule.name, Stats: rule.count.stats()})
	}
	return summary
}

// captured is what a snapshot reads of the registry under its lock.
type captured struct {
	since time.Time
	rules []capturedRule
}

type capturedRule struct {
	name  string
	count *counter
	// ways are copies of the rule's ways: a tick or reset changes the peaks of a hop in place. Their URLs are shared,
	// as a new URL is only ever appended to a hop.
	ways    [2][]hop
	targets []capturedTarget
	evicted int64
	routes  []capturedRoute
	// live are copies of the rule's live connections, whose process a lookup sets and whose start a reset moves.
	live []liveConn
}

type capturedRoute struct {
	path  string
	count *counter
}

type capturedTarget struct {
	key   targetKey
	count *counter
}

func (r *Registry) capture() captured {
	r.mu.RLock()
	defer r.mu.RUnlock()
	live := make(map[*Rule][]liveConn)
	for _, entry := range r.live {
		live[entry.rule] = append(live[entry.rule], *entry)
	}
	view := captured{since: r.since, rules: make([]capturedRule, 0, len(r.order))}
	for _, name := range r.order {
		rule := r.rules[name]
		targets := make([]capturedTarget, 0, len(rule.targets))
		for key, count := range rule.targets {
			targets = append(targets, capturedTarget{key: key, count: count})
		}
		routes := make([]capturedRoute, 0, len(rule.routes))
		for path, count := range rule.routes {
			routes = append(routes, capturedRoute{path: path, count: count})
		}
		view.rules = append(view.rules, capturedRule{
			name:    name,
			count:   rule.count,
			ways:    [2][]hop{append([]hop(nil), rule.ways[Listen]...), append([]hop(nil), rule.ways[Forward]...)},
			targets: targets,
			evicted: rule.targetsEvicted,
			routes:  routes,
			live:    live[rule],
		})
	}
	return view
}

func (c captured) snapshot(hosts *hosts) Snapshot {
	snapshot := Snapshot{Since: c.since.Format(time.RFC3339), Rules: make([]RuleStats, 0, len(c.rules))}
	for _, rule := range c.rules {
		snapshot.Rules = append(snapshot.Rules, RuleStats{
			Name:           rule.name,
			Stats:          rule.count.stats(),
			Listen:         snapshotWay(rule.ways[Listen]),
			Forward:        snapshotWay(rule.ways[Forward]),
			Targets:        snapshotTargets(rule.targets, hosts),
			Connections:    snapshotConnections(rule.live),
			TargetsEvicted: rule.evicted,
			Routes:         snapshotRoutes(rule.routes),
		})
	}
	return snapshot
}

// snapshotRoutes are the statistics of routes, ordered by path.
func snapshotRoutes(routes []capturedRoute) []RouteStats {
	stats := make([]RouteStats, 0, len(routes))
	for _, route := range routes {
		stats = append(stats, RouteStats{Path: route.path, Stats: route.count.stats()})
	}
	sort.Slice(stats, func(left, right int) bool { return stats[left].Path < stats[right].Path })
	return stats
}

func snapshotConnections(live []liveConn) []Connection {
	connections := make([]Connection, 0, len(live))
	for _, entry := range live {
		connection := Connection{
			ID:      entry.id,
			Network: entry.network,
			Client:  entry.client,
			Target:  entry.target,
			Host:    entry.host,
			Via:     entry.via,
			Path:    append([]PathHop{}, entry.path...),
			Started: entry.started.UTC().Format(time.RFC3339Nano),
			Stats:   entry.count.stats(),
		}
		if entry.route != nil {
			route := *entry.route
			connection.Route = &route
		}
		if entry.process.PID != 0 {
			process := entry.process
			connection.Process = &process
		}
		connections = append(connections, connection)
	}
	sort.Slice(connections, func(left, right int) bool { return connections[left].ID < connections[right].ID })
	return connections
}

func snapshotWay(way []hop) []Hop {
	hops := make([]Hop, len(way))
	for index, entry := range way {
		hop := Hop{Index: index, ParentIndex: parentOf(way, index), URLs: make([]URLStats, 0, len(entry.urls))}
		for _, url := range entry.urls {
			hop.URLs = append(hop.URLs, URLStats{URL: url.url, Stats: url.count.stats()})
		}
		var aggregate counterSnapshot
		for _, count := range entry.uniqueCounters() {
			aggregate.add(count.snapshot())
		}
		hop.Stats = aggregate.finish(nil)
		hop.Stats.PeakRateUp = entry.peakUp
		hop.Stats.PeakRateDown = entry.peakDown
		hops[index] = hop
	}
	return hops
}

// snapshotTargets is the statistics of targets, those with the most open connections first, then those that
// transferred the most, then by address, network and exit.
func snapshotTargets(targets []capturedTarget, hosts *hosts) []Target {
	result := make([]Target, 0, len(targets))
	for _, target := range targets {
		key := target.key
		result = append(result, Target{Network: key.network, Address: key.address, Host: hosts.host(key.address), Via: key.via, Stats: target.count.stats()})
	}
	sort.Slice(result, func(left, right int) bool {
		// Pointers: a Target is large to copy, twice for each comparison.
		first, second := &result[left], &result[right]
		if first.Stats.Active != second.Stats.Active {
			return first.Stats.Active > second.Stats.Active
		}
		firstBytes := first.Stats.Up + first.Stats.Down
		secondBytes := second.Stats.Up + second.Stats.Down
		if firstBytes != secondBytes {
			return firstBytes > secondBytes
		}
		if first.Address != second.Address {
			return first.Address < second.Address
		}
		if first.Network != second.Network {
			return first.Network < second.Network
		}
		return first.Via < second.Via
	})
	return result
}

// counterSnapshot is what a counter holds at one moment, its times not yet formatted.
type counterSnapshot struct {
	stats      Stats
	lastDial   int64
	lastActive int64
	lastUp     int64
	lastDown   int64
	latencySum int64
}

// stats is what c holds now, with its times formatted.
func (c *counter) stats() Stats {
	snapshot := c.snapshot()
	return snapshot.finish(&c.formatted)
}

// snapshot reads c under its lock, so that a dial or a reset of it is seen whole.
func (c *counter) snapshot() counterSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return counterSnapshot{
		stats: Stats{
			Up:           c.up.Load(),
			Down:         c.down.Load(),
			RateUp:       c.rateUp.Load(),
			RateDown:     c.rateDown.Load(),
			PeakRateUp:   c.peakUp.Load(),
			PeakRateDown: c.peakDown.Load(),
			Active:       c.active.Load(),
			Total:        c.total.Load(),
			Dials:        c.dials.Load(),
			DialFailures: c.dialFailures.Load(),
			LatencyMs:    float64(c.lastLatency.Load()) / float64(time.Millisecond),
		},
		lastDial:   c.lastDial.Load(),
		lastActive: c.lastActive.Load(),
		lastUp:     c.lastUp.Load(),
		lastDown:   c.lastDown.Load(),
		latencySum: c.latencySum.Load(),
	}
}

func (c *counterSnapshot) add(other counterSnapshot) {
	c.stats.Up += other.stats.Up
	c.stats.Down += other.stats.Down
	c.stats.RateUp += other.stats.RateUp
	c.stats.RateDown += other.stats.RateDown
	c.stats.PeakRateUp += other.stats.PeakRateUp
	c.stats.PeakRateDown += other.stats.PeakRateDown
	c.stats.Active += other.stats.Active
	c.stats.Total += other.stats.Total
	c.stats.Dials += other.stats.Dials
	c.stats.DialFailures += other.stats.DialFailures
	c.latencySum += other.latencySum
	if other.lastDial > c.lastDial {
		c.lastDial = other.lastDial
		c.stats.LatencyMs = other.stats.LatencyMs
	}
	if other.lastActive > c.lastActive {
		c.lastActive = other.lastActive
	}
	if other.lastUp > c.lastUp {
		c.lastUp = other.lastUp
	}
	if other.lastDown > c.lastDown {
		c.lastDown = other.lastDown
	}
}

// finish is the statistics of c, its times formatted with formatted, the cache of their counter, or without one.
func (c *counterSnapshot) finish(formatted *timestamps) Stats {
	stats := c.stats
	if successes := stats.Dials - stats.DialFailures; successes > 0 {
		stats.AvgLatencyMs = float64(c.latencySum) / float64(successes) / float64(time.Millisecond)
	}
	var active, up, down *atomic.Pointer[timestamp]
	if formatted != nil {
		active, up, down = &formatted.lastActive, &formatted.lastUp, &formatted.lastDown
	}
	stats.LastActive = format(active, c.lastActive)
	stats.LastUp = format(up, c.lastUp)
	stats.LastDown = format(down, c.lastDown)
	return stats
}

// timestamps are a counter's times as a snapshot last formatted them: the times of an idle counter do not change, so
// the snapshots that follow need not format them again.
type timestamps struct {
	lastActive, lastUp, lastDown atomic.Pointer[timestamp]
}

type timestamp struct {
	at   int64
	text string
}

// format is at, Unix nanoseconds, as RFC 3339 text in UTC, or empty for zero; cache, unless nil, holds the last one.
func format(cache *atomic.Pointer[timestamp], at int64) string {
	if at == 0 {
		return ""
	}
	if cache != nil {
		if last := cache.Load(); last != nil && last.at == at {
			return last.text
		}
	}
	text := time.Unix(0, at).UTC().Format(time.RFC3339Nano)
	if cache != nil {
		cache.Store(&timestamp{at: at, text: text})
	}
	return text
}
