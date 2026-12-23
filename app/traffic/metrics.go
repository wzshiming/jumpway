package traffic

import (
	"bytes"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/translate"
)

// The metrics of the runtime that are not one of counted.
const (
	metricSince   = "bored_stats_reset_timestamp_seconds"
	metricInfo    = "bored_rule_info"
	metricHop     = "bored_hop_info"
	metricEvicted = "bored_rule_targets_evicted_total"
	metricTarget  = "bored_target_info"
)

// counted are the metrics of each level, after its prefix, and where a count keeps the value of one, up or down for those
// that have a direction.
var counted = map[string]func(c *count, m *dto.Metric, up bool){
	"bytes_total":                func(c *count, m *dto.Metric, up bool) { set(up, &c.stats.Up, &c.stats.Down, m) },
	"bandwidth_bytes_per_second": func(c *count, m *dto.Metric, up bool) { set(up, &c.stats.RateUp, &c.stats.RateDown, m) },
	"peak_bandwidth_bytes_per_second": func(c *count, m *dto.Metric, up bool) {
		set(up, &c.stats.PeakRateUp, &c.stats.PeakRateDown, m)
	},
	"last_transfer_timestamp_seconds": func(c *count, m *dto.Metric, up bool) { set(up, &c.lastUp, &c.lastDown, m) },
	"connections_total":               func(c *count, m *dto.Metric, _ bool) { c.stats.Total = int64(value(m)) },
	"active_connections":              func(c *count, m *dto.Metric, _ bool) { c.stats.Active = int64(value(m)) },
	"dials_total":                     func(c *count, m *dto.Metric, _ bool) { c.stats.Dials = int64(value(m)) },
	"dial_failures_total":             func(c *count, m *dto.Metric, _ bool) { c.stats.DialFailures = int64(value(m)) },
	"dial_duration_seconds": func(c *count, m *dto.Metric, _ bool) {
		c.latencySum, c.latencies = m.GetSummary().GetSampleSum(), m.GetSummary().GetSampleCount()
	},
	"last_dial_duration_seconds":      func(c *count, m *dto.Metric, _ bool) { c.lastDial = value(m) },
	"last_activity_timestamp_seconds": func(c *count, m *dto.Metric, _ bool) { c.lastActive = value(m) },
}

func set[N int64 | float64](up bool, upTo, downTo *N, m *dto.Metric) {
	if up {
		*upTo = N(value(m))
	} else {
		*downTo = N(value(m))
	}
}

func value(m *dto.Metric) float64 {
	if m.Counter != nil {
		return m.GetCounter().GetValue()
	}
	return m.GetGauge().GetValue()
}

// levels are what the runtime counts by, each the prefix of its metrics, and the labels that tell one from another.
var levels = map[string][]string{
	"bored_rule_":   {"rule"},
	"bored_hop_":    {"rule", "way", "hop", "url"},
	"bored_target_": {"rule", "network", "target", "via"},
	"bored_route_":  {"rule", "route"},
}

// summaryFamilies are the metrics a Summary is made of.
var summaryFamilies = func() []string {
	families := []string{metricSince, metricInfo}
	for _, name := range slices.Sorted(maps.Keys(counted)) {
		families = append(families, "bored_rule_"+name)
	}
	return families
}()

// names is what the statistics need of translate.Names.
type names interface {
	Rules() []string
	Entry(name string) (translate.Entry, bool)
	Hop(entry, way string, index int) (translate.Owner, bool)
	Route(entry, path string) (rule, route string, handoffs []api.RouteHandoff)
	URL(redacted string) string
}

// scrape is what one answer of the metrics tells, in the names of the settings.
type scrape struct {
	since time.Time
	// tun is the interface of the TUN, while it is up.
	tun string
	// rules are in configuration order, without their connections. All but their own statistics is empty unless whole.
	rules []RuleStats
	whole bool
}

type hopKey struct {
	way   string
	index int
}

type targetKey struct{ network, address, via string }

type hopCounts struct {
	parent int
	urls   map[string]*count
}

// ruleCounts sums what the runtime counts under the entries of one rule: a capture is an entry apart from its proxy.
type ruleCounts struct {
	count   count
	evicted int64
	hops    map[hopKey]*hopCounts
	targets map[targetKey]*count
	// hosts are the names of the targets that have one.
	hosts  map[targetKey]string
	routes map[string]*count
}

func (r *ruleCounts) hop(key hopKey) *hopCounts {
	hop := r.hops[key]
	if hop == nil {
		hop = &hopCounts{parent: -1, urls: map[string]*count{}}
		r.hops[key] = hop
	}
	return hop
}

// addTo adds c to what counts holds for key.
func addTo[Key comparable](counts map[Key]*count, key Key, c *count) {
	if counts[key] == nil {
		counts[key] = &count{}
	}
	counts[key].add(c)
}

// rawKey names a count of the runtime by its level and the values of the labels of that.
type rawKey struct {
	level  string
	labels [4]string
}

// readMetrics reads text, metrics of the runtime in the text format of Prometheus. What n does not know is left out. hosts
// learns the names of the targets.
func readMetrics(text []byte, n names, hosts *hosts, peaks *peaks) (scrape, error) {
	parser := expfmt.NewTextParser(model.UTF8Validation)
	families, err := parser.TextToMetricFamilies(bytes.NewReader(text))
	if err != nil {
		return scrape{}, err
	}
	var s scrape
	for _, m := range families[metricSince].GetMetric() {
		s.since = timeOf(value(m))
	}
	for _, m := range families[metricInfo].GetMetric() {
		if entry, ok := n.Entry(label(m, "rule")); ok && entry.Kind == translate.KindTUN {
			s.tun = label(m, "tun")
		}
	}

	raw := map[rawKey]*count{}
	for level, labels := range levels {
		for name, store := range counted {
			for _, m := range families[level+name].GetMetric() {
				key := rawKey{level: level}
				for i, name := range labels {
					key.labels[i] = label(m, name)
				}
				if raw[key] == nil {
					raw[key] = &count{}
				}
				store(raw[key], m, label(m, "direction") == "up")
			}
		}
	}

	rules := map[string]*ruleCounts{}
	// ruleOf is the rule of entry, or nil for one that is not to be shown.
	ruleOf := func(entry string) *ruleCounts {
		of, ok := n.Entry(entry)
		if !ok || of.Kind == translate.KindProbe {
			return nil
		}
		if rules[of.Rule] == nil {
			rules[of.Rule] = &ruleCounts{hops: map[hopKey]*hopCounts{}, targets: map[targetKey]*count{}, hosts: map[targetKey]string{}, routes: map[string]*count{}}
		}
		return rules[of.Rule]
	}
	for key, c := range raw {
		if key.level == "bored_rule_" {
			if rule := ruleOf(key.labels[0]); rule != nil {
				rule.count.add(c)
			}
		}
	}
	for _, m := range families[metricEvicted].GetMetric() {
		if rule := ruleOf(label(m, "rule")); rule != nil {
			rule.evicted += int64(value(m))
		}
	}
	for _, m := range families[metricTarget].GetMetric() {
		if rule := ruleOf(label(m, "rule")); rule != nil {
			target, host := label(m, "target"), label(m, "host")
			rule.hosts[targetKey{label(m, "network"), target, n.URL(label(m, "via"))}] = host
			hosts.learn(target, host)
		}
	}
	// hopOf is the hop of entry, which may be one of another rule that a route of its own hands off to, or nil.
	hopOf := func(entry, way, index string) *hopCounts {
		number, err := strconv.Atoi(index)
		if err != nil || ruleOf(entry) == nil {
			return nil
		}
		owner, ok := n.Hop(entry, way, number)
		if !ok || rules[owner.Rule] == nil {
			return nil
		}
		return rules[owner.Rule].hop(hopKey{owner.Way, owner.Index})
	}
	for _, m := range families[metricHop].GetMetric() {
		entry, way := label(m, "rule"), label(m, "way")
		hop := hopOf(entry, way, label(m, "hop"))
		if hop == nil {
			continue
		}
		if parent, err := strconv.Atoi(label(m, "parent")); err == nil {
			if owner, ok := n.Hop(entry, way, parent); ok {
				hop.parent = owner.Index
			}
		}
	}
	for key, c := range raw {
		entry := key.labels[0]
		rule := ruleOf(entry)
		if rule == nil {
			continue
		}
		switch key.level {
		case "bored_hop_":
			if hop := hopOf(entry, key.labels[1], key.labels[2]); hop != nil {
				addTo(hop.urls, n.URL(key.labels[3]), c)
			}
		case "bored_target_":
			addTo(rule.targets, targetKey{key.labels[1], key.labels[2], n.URL(key.labels[3])}, c)
		case "bored_route_":
			for _, taken := range routesOf(n, entry, key.labels[1]) {
				if rules[taken.rule] != nil {
					addTo(rules[taken.rule].routes, taken.path, c)
				}
			}
		}
	}

	peaks.begin(s.since)
	for _, name := range n.Rules() {
		if rule := rules[name]; rule != nil {
			s.rules = append(s.rules, rule.finish(name, peaks))
		}
	}
	return s, nil
}

func label(m *dto.Metric, name string) string {
	for _, pair := range m.GetLabel() {
		if pair.GetName() == name {
			return pair.GetValue()
		}
	}
	return ""
}

type routeTaken struct{ rule, path string }

// routesOf is the path of the routes of entry cut where a route hands off to another rule: what was taken of each.
func routesOf(n names, entry, path string) []routeTaken {
	rule, route, handoffs := n.Route(entry, path)
	taken := []routeTaken{{rule, route}}
	for i, handoff := range handoffs {
		var forks []string
		for _, index := range handoff.Path {
			if index >= 0 {
				forks = append(forks, strconv.Itoa(index))
			}
		}
		// A Path ends where no route matches, which only the path of the runtime tells from where the way forks no more.
		if i == len(handoffs)-1 && (path == "*" || strings.HasSuffix(path, ".*")) {
			forks = append(forks, "*")
		}
		if len(forks) != 0 {
			taken = append(taken, routeTaken{handoff.Rule, strings.Join(forks, ".")})
		}
	}
	return taken
}

func (r *ruleCounts) finish(name string, peaks *peaks) RuleStats {
	stats := RuleStats{
		Name:           name,
		Stats:          peaks.raise(peakKey{rule: name, index: -1}, r.count.finish()),
		Listen:         []Hop{},
		Forward:        []Hop{},
		Targets:        make([]Target, 0, len(r.targets)),
		Connections:    []Connection{},
		TargetsEvicted: r.evicted,
		Routes:         make([]RouteStats, 0, len(r.routes)),
	}
	for key, counts := range r.hops {
		hop := Hop{Index: key.index, ParentIndex: counts.parent, URLs: make([]URLStats, 0, len(counts.urls))}
		var sum count
		for _, url := range slices.Sorted(maps.Keys(counts.urls)) {
			sum.add(counts.urls[url])
			hop.URLs = append(hop.URLs, URLStats{URL: url, Stats: counts.urls[url].finish()})
		}
		hop.Stats = peaks.raise(peakKey{name, key.way, key.index}, sum.finish())
		if key.way == "listen" {
			stats.Listen = append(stats.Listen, hop)
		} else {
			stats.Forward = append(stats.Forward, hop)
		}
	}
	for _, way := range [][]Hop{stats.Listen, stats.Forward} {
		sort.Slice(way, func(left, right int) bool { return way[left].Index < way[right].Index })
	}
	for path, c := range r.routes {
		stats.Routes = append(stats.Routes, RouteStats{Path: path, Stats: c.finish()})
	}
	sort.Slice(stats.Routes, func(left, right int) bool { return stats.Routes[left].Path < stats.Routes[right].Path })
	for key, c := range r.targets {
		stats.Targets = append(stats.Targets, Target{Network: key.network, Address: key.address, Host: r.hosts[key], Via: key.via, Stats: c.finish()})
	}
	sortTargets(stats.Targets)
	return stats
}

// sortTargets orders those with the most open connections first, then those that transferred the most, then by address,
// network and exit.
func sortTargets(targets []Target) {
	sort.Slice(targets, func(left, right int) bool {
		// Pointers: a Target is large to copy, twice for each comparison.
		first, second := &targets[left], &targets[right]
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
}

// peaks keeps the highest rates seen of the rules and their hops, whose parts the runtime counts apart, since the
// statistics began.
type peaks struct {
	since time.Time
	rates map[peakKey][2]int64
}

type peakKey struct {
	rule, way string
	index     int
}

// begin forgets the peaks when the statistics began anew at since.
func (p *peaks) begin(since time.Time) {
	if p.rates == nil || !p.since.Equal(since) {
		p.since, p.rates = since, map[peakKey][2]int64{}
	}
}

// raise is stats with the highest peaks key had until now.
func (p *peaks) raise(key peakKey, stats Stats) Stats {
	stats.PeakRateUp = max(stats.PeakRateUp, p.rates[key][0])
	stats.PeakRateDown = max(stats.PeakRateDown, p.rates[key][1])
	p.rates[key] = [2]int64{stats.PeakRateUp, stats.PeakRateDown}
	return stats
}
