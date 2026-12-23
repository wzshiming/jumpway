package translate

import (
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/settings/config"
)

// Kind is what an entry of the runtime is.
type Kind int

// The kinds of the entries.
const (
	KindProxy Kind = iota
	KindForward
	KindTUN
	KindTPROXY
	KindProbe
)

// The names the runtime has for its captures among those of its entries, which no other takes.
const (
	captureTUN    = "tun"
	captureTPROXY = "tproxy"
)

// Entry is what an entry of the runtime is of.
type Entry struct {
	Kind Kind
	// Rule is the name of its rule in the settings.
	Rule string
	// Via is what a probe goes through.
	Via api.ProbeVia
}

// Names maps the names of the generated configuration back to those of the settings.
type Names struct {
	conf *config.Config
	// rules are those of the settings by name.
	rules map[string]config.Rule
	// entries are of what each entry is, and entryOf the entries of the rules, whose ways have their names.
	entries map[string]Entry
	entryOf map[string]string
	// ways are the rules of the ways, and listenWays the listen ways of the rules.
	ways       map[string]string
	listenWays map[string]string
	// resolvers are the DNS of the resolvers, and resolverOf the reverse.
	resolvers  map[string]string
	resolverOf map[string]string
	// urls are the redacted proxy URLs that Config changed, and paths the files, as the settings write them.
	urls  map[string]string
	paths map[string]string

	mu sync.Mutex
	// owners are the hops of the forward ways of the rules with those of the rules their routes name in their place, once
	// asked for: what a refused configuration would make of them may not fit in memory.
	owners map[string][]Owner
}

// newNames names what is made of conf. A name the runtime takes stays; what it refuses gets another, free one.
func newNames(conf *config.Config) *Names {
	kept := *conf
	n := &Names{
		conf: &kept, rules: map[string]config.Rule{}, entries: map[string]Entry{}, entryOf: map[string]string{},
		ways: map[string]string{}, listenWays: map[string]string{}, resolvers: map[string]string{}, resolverOf: map[string]string{},
		urls: map[string]string{}, paths: map[string]string{}, owners: map[string][]Owner{},
	}
	names := make([]string, len(conf.Rules))
	for i, rule := range conf.Rules {
		names[i], n.rules[rule.Name] = rule.Name, rule
	}
	n.entryOf = freeNames(names, captureTUN, captureTPROXY)
	taken := map[string]bool{}
	for _, name := range n.entryOf {
		taken[name] = true
	}
	for _, rule := range conf.Rules {
		name, kind := n.entryOf[rule.Name], KindProxy
		if !rule.Forward.IsProxy() {
			kind = KindForward
		}
		n.entries[name] = Entry{Kind: kind, Rule: rule.Name}
		if rule.Forward.Virtual == "" {
			n.ways[name] = rule.Name
		}
		if rule.Listen.Remote() {
			way := free(name+".listen", taken)
			n.ways[way], n.listenWays[rule.Name] = rule.Name, way
		}
	}
	groups := make([]string, len(conf.DNS.Groups))
	for i, group := range conf.DNS.Groups {
		groups[i] = group.Name
	}
	n.resolverOf = freeNames(groups)
	for name, resolver := range n.resolverOf {
		n.resolvers[resolver] = name
	}
	return n
}

// freeNames are names by those of the settings: each its own, but for one bored refuses or has for something else, which
// gets one like it that is free.
func freeNames(names []string, reserved ...string) map[string]string {
	taken := map[string]bool{}
	for _, name := range reserved {
		taken[name] = true
	}
	fits := func(name string) bool {
		return !slices.Contains(reserved, name) && cleaned(name) == name
	}
	for _, name := range names {
		taken[name] = taken[name] || fits(name)
	}
	named := make(map[string]string, len(names))
	for _, name := range names {
		if fits(name) {
			named[name] = name
		} else {
			named[name] = free(cleaned(name), taken)
		}
	}
	return named
}

// cleaned is name without what bored refuses in one, and not one of a probe.
func cleaned(name string) string {
	name = strings.TrimSpace(strings.ReplaceAll(name, "/", "-"))
	if strings.HasPrefix(name, probePrefix) {
		name = "rule " + name
	}
	return name
}

// free is name, or name 2, name 3 and on, the first that taken has not, which then has it.
func free(name string, taken map[string]bool) string {
	found := name
	for i := 2; taken[found]; i++ {
		found = name + " " + strconv.Itoa(i)
	}
	taken[found] = true
	return found
}

// Entry is what the entry name is of; false for one that is not of these settings, to be dropped.
func (n *Names) Entry(name string) (Entry, bool) {
	entry, ok := n.entries[name]
	return entry, ok
}

// Rules are the names of the rules, in the order of the settings.
func (n *Names) Rules() []string {
	names := make([]string, len(n.conf.Rules))
	for i, rule := range n.conf.Rules {
		names[i] = rule.Name
	}
	return names
}

// Way is the rule that the way name, which it goes out or listens by, is of.
func (n *Names) Way(name string) (rule string, ok bool) {
	rule, ok = n.ways[name]
	return rule, ok
}

// WayOf is the name of the way rule goes out by; empty for one that forwards to an in-process channel, which has none.
func (n *Names) WayOf(rule string) string {
	name := n.entryOf[rule]
	if _, ok := n.ways[name]; !ok {
		return ""
	}
	return name
}

// Resolver is the DNS that the resolver name is of.
func (n *Names) Resolver(name string) (string, bool) {
	group, ok := n.resolvers[name]
	return group, ok
}

// ResolverOf is the name of the resolver of the DNS name.
func (n *Names) ResolverOf(name string) string { return n.resolverOf[name] }

// URL is the redacted proxy URL of a hop as the settings have it, whose files Config may have made absolute.
func (n *Names) URL(redacted string) string {
	if url, ok := n.urls[redacted]; ok {
		return url
	}
	return redacted
}

// path keeps that the settings write resolved as written.
func (n *Names) path(resolved, written string) {
	if resolved != written {
		n.paths[resolved] = written
	}
}

// The ways of a rule, as the statistics name them.
const (
	wayForward = "forward"
	wayListen  = "listen"
)

// Owner is the hop of the settings that a hop of the runtime is.
type Owner struct {
	Rule string
	// Way is forward or listen.
	Way string
	// Index is that of config.Forward.Tree in a forward way.
	Index int
}

// Hop is the owner of the hop index of the way, forward or listen, that entry goes by. The hops of a rule that a route
// names are that rule's.
func (n *Names) Hop(entry, way string, index int) (Owner, bool) {
	of, ok := n.entries[entry]
	if !ok || of.Kind == KindProbe {
		return Owner{}, false
	}
	var owners []Owner
	switch {
	case way == wayForward:
		n.mu.Lock()
		owners = n.forwardOwners(of.Rule)
		n.mu.Unlock()
	case way == wayListen && (of.Kind == KindProxy || of.Kind == KindForward):
		for i := range n.rules[of.Rule].Listen.Way {
			owners = append(owners, Owner{Rule: of.Rule, Way: wayListen, Index: i})
		}
	}
	if index < 0 || index >= len(owners) {
		return Owner{}, false
	}
	return owners[index], true
}

// forwardOwners are the owners of the hops of the tree that bored makes of the way of rule: as config.Forward.Tree lists
// them, but for those of a rule a route names, which bored has in its place. Call it with mu held.
func (n *Names) forwardOwners(rule string) []Owner {
	owners, ok := n.owners[rule]
	if ok {
		return owners
	}
	next := 0
	add := func(hops int) {
		for range hops {
			owners = append(owners, Owner{Rule: rule, Way: wayForward, Index: next})
			next++
		}
	}
	var fork func(routes []config.Route)
	fork = func(routes []config.Route) {
		for _, r := range routes {
			add(len(r.Way))
			fork(r.Routes)
			if r.Rule != "" {
				owners = append(owners, n.forwardOwners(r.Rule)...)
			}
		}
	}
	forward := n.rules[rule].Forward
	add(len(forward.Way))
	fork(forward.Routes)
	n.owners[rule] = owners
	return owners
}

// Route splits a route path of an entry, as 2.0 or *, where a route hands off to another rule: route is the path of rule,
// path itself without a handoff. A handoff has the indexes of its rule alone: a last * is only in path.
func (n *Names) Route(entry, path string) (rule, route string, handoffs []api.RouteHandoff) {
	of, ok := n.entries[entry]
	if !ok || of.Kind == KindProbe {
		return "", "", nil
	}
	var indexes []int
	for step := range strings.SplitSeq(path, ".") {
		index, err := strconv.Atoi(step)
		if err != nil {
			break
		}
		indexes = append(indexes, index)
	}
	own, handoffs := n.Handoffs(n.rules[of.Rule].Forward.Routes, indexes)
	if len(handoffs) == 0 {
		return of.Rule, path, nil
	}
	steps := make([]string, len(own))
	for i, index := range own {
		steps[i] = strconv.Itoa(index)
	}
	return of.Rule, strings.Join(steps, "."), handoffs
}

// Handoffs splits path, that of a connection along routes, saved or not, as the runtime tells it, into the indexes along
// routes and what is taken of each rule it is handed to, none of them nil.
func (n *Names) Handoffs(routes []config.Route, path []int) (own []int, handoffs []api.RouteHandoff) {
	own = []int{}
	taken := &own
	for _, index := range path {
		*taken = append(*taken, index)
		if index < 0 || index >= len(routes) {
			// Not of these routes: the rest is as it is told.
			routes = nil
			continue
		}
		r := routes[index]
		routes = r.Routes
		if r.Rule != "" {
			handoffs = append(handoffs, api.RouteHandoff{Rule: r.Rule, Path: []int{}})
			taken, routes = &handoffs[len(handoffs)-1].Path, n.rules[r.Rule].Forward.Routes
		}
	}
	return own, handoffs
}
