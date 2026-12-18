package engine

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/wzshiming/jumpway/config"
)

// errNoListDownloads is why a transport no list downloads through any more refuses what still comes to it.
var errNoListDownloads = errors.New("no list downloads through this rule any more")

// listDownloads are the transports the lists download over through their download rules, one per rule, which a reload
// keeps while a list names the rule: a list whose download rule keeps its name keeps its downloads, whatever its rule
// changes, as the transport follows the rule, see configureLists.
type listDownloads struct {
	mu     sync.Mutex
	byRule map[string]*downloadTransport
}

// transport returns the transport of rule, a new one if it has none yet.
func (l *listDownloads) transport(rule string) *downloadTransport {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.byRule == nil {
		l.byRule = make(map[string]*downloadTransport)
	}
	t := l.byRule[rule]
	if t == nil {
		t = newDownloadTransport()
		l.byRule[rule] = t
	}
	return t
}

// keep drops the transports of the rules that are not in used, which then refuse what still comes to them rather than
// download it directly.
func (l *listDownloads) keep(used map[string]*downloadTransport) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for rule, t := range l.byRule {
		if used[rule] == nil {
			t.refuse(errNoListDownloads)
			delete(l.byRule, rule)
		}
	}
}

// configureLists makes the lists of conf those the routes match by, downloaded under the config directory: a list of
// a download rule downloads its URL through the forward way of the rule, built with policy, and fails to download it
// while that cannot be built, never directly.
func (e *Engine) configureLists(conf *config.Config, policy rulePolicy) error {
	dir := e.store.Dir()
	sources := conf.ListSources(dir)
	used := make(map[string]*downloadTransport)
	var failures []error
	for _, name := range slices.Sorted(maps.Keys(sources)) {
		source := sources[name]
		if source.Via == "" {
			continue
		}
		t := used[source.Via]
		if t == nil {
			t = e.listDownloads.transport(source.Via)
			rule, _ := conf.RuleNamed(source.Via)
			if _, err := e.useDownloadRule(t, "Lists", rule, true, policy, policy.noProxy); err != nil {
				err = fmt.Errorf("lists.%s.download_rule %q: %w", name, source.Via, err)
				t.refuse(err)
				failures = append(failures, err)
			}
			used[source.Via] = t
		}
		source.Transport = t
		sources[name] = source
	}
	e.lists.Configure(config.ListCacheDir(dir), sources)
	// After the lists that downloaded through the others were dropped.
	e.listDownloads.keep(used)
	return errors.Join(failures...)
}
