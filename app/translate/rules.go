package translate

import (
	"fmt"
	"slices"

	"github.com/wzshiming/bored"
	boredconfig "github.com/wzshiming/bored/config"
	bridgeconfig "github.com/wzshiming/bridge/config"

	"github.com/wzshiming/jumpway/settings/config"
)

// nodes writes the nodes, and the hosts loaded of the SSH config, as servers.
func (t *translator) nodes() {
	for _, node := range slices.Concat(t.conf.Nodes, t.conf.SSHNodes()) {
		t.out.Servers = append(t.out.Servers, boredconfig.Server{Name: node.Name, URLs: t.hop(node.Entries)})
	}
}

// reachedRules are the rules of conf whose ways something goes out by: the enabled ones, those the DNS and the downloads
// name, the disabled ones of tested, which the tests go through, and those the routes of any of these name in turn.
func reachedRules(conf *config.Config, tested map[string]bool) map[string]bool {
	reached := map[string]bool{}
	var reach func(name string)
	reach = func(name string) {
		if rule, ok := conf.RuleNamed(name); ok && !reached[name] {
			reached[name] = true
			for _, next := range rule.Forward.RoutedRules() {
				reach(next)
			}
		}
	}
	for _, rule := range conf.Rules {
		if !rule.Disabled || tested[rule.Name] {
			reach(rule.Name)
		}
	}
	for _, group := range conf.DNS.Groups {
		reach(group.Rule)
		for _, file := range group.HostsFiles {
			reach(file.DownloadRule)
		}
	}
	for _, list := range conf.Lists {
		for _, source := range list.Sources {
			reach(source.DownloadRule)
		}
	}
	reach(conf.Defaults.DownloadRule)
	reach(conf.IPLocation.DownloadRule)
	return reached
}

// checkUnwritten has bored check the ways that are not written, as it does the others, so that they fail while they are
// edited and not once something reaches them.
func (t *translator) checkUnwritten() {
	if t.err != nil || len(t.unwritten) == 0 && len(t.offProxies) == 0 {
		return
	}
	err := bored.Validate(&boredconfig.Config{
		Servers: t.out.Servers, Lists: t.out.Lists, DNS: boredconfig.DNS{Resolvers: t.out.DNS.Resolvers},
		Ways: slices.Concat(t.out.Ways, t.unwritten), Proxies: t.offProxies,
	})
	if err != nil {
		t.fail("%s", t.names.Error(err.Error()))
	}
}

// rules writes each enabled rule as a proxy or a forward, and what it goes out by as a way of its own. Of a disabled one
// it writes the way alone, and only when something reaches it: the runtime downloads the databases that the routes of any
// way ask for, and an address it cannot read has it refuse the rest.
func (t *translator) rules() {
	var listenWays []boredconfig.Way
	for i, rule := range t.conf.Rules {
		name := t.names.entryOf[rule.Name]
		way := t.names.WayOf(rule.Name)
		if way != "" {
			written := &t.out.Ways
			if !t.reached[rule.Name] {
				written = &t.unwritten
			}
			*written = append(*written, boredconfig.Way{
				Name:   way,
				Hops:   t.hops(rule.Forward.Way),
				Routes: t.routes(fmt.Sprintf("rules[%d].forward.routes", i), rule.Forward.Routes),
				DNS:    t.names.ResolverOf(rule.Forward.DNS),
			})
		}
		listenWay := t.names.listenWays[rule.Name]
		if rule.Disabled {
			if listenWay != "" {
				t.unwritten = append(t.unwritten, boredconfig.Way{Name: listenWay, Hops: t.hops(rule.Listen.Way)})
			}
			if rule.Forward.IsProxy() {
				// Its address is not looked at: it takes none.
				t.offProxies = append(t.offProxies, proxyOf(name, "127.0.0.1:0", "", "", rule))
			}
			continue
		}
		if listenWay != "" {
			listenWays = append(listenWays, boredconfig.Way{Name: listenWay, Hops: t.hops(rule.Listen.Way)})
		}
		listen := boredconfig.Address(rule.Listen.Address())
		if !rule.Forward.IsProxy() {
			t.out.Forwards = append(t.out.Forwards, boredconfig.Forward{
				Name: name, Listen: listen, ListenWay: listenWay,
				Forward: boredconfig.Address(rule.Forward.Target()), ForwardWay: way,
			})
			continue
		}
		t.out.Proxies = append(t.out.Proxies, proxyOf(name, listen, listenWay, way, rule))
	}
	t.out.Ways = append(t.out.Ways, listenWays...)
}

func (t *translator) hops(way []bridgeconfig.Node) []boredconfig.Hop {
	var hops []boredconfig.Hop
	for _, node := range way {
		hops = append(hops, t.hop(node.LB))
	}
	return hops
}

// hop is entries, each once, as bored takes none twice.
func (t *translator) hop(entries []string) boredconfig.Hop {
	hop := make(boredconfig.Hop, 0, len(entries))
	for _, entry := range entries {
		if entry = t.url(entry); !slices.Contains(hop, entry) {
			hop = append(hop, entry)
		}
	}
	return hop
}

// Routes converts the routes of a forward way, saved or not, for a trace by the runtime that has the ways of conf. A rule
// they name whose way is not written has its own in its place, as the runtime would have them: the path stays the same.
func Routes(conf *config.Config, routes []config.Route) ([]boredconfig.Route, error) {
	t := &translator{conf: conf, names: newNames(conf), reached: reachedRules(conf, nil), draft: true}
	converted := t.routes("routes", routes)
	return converted, t.err
}

// routes converts routes, the value of field, one for one: their indexes stay those of the settings.
func (t *translator) routes(field string, routes []config.Route) []boredconfig.Route {
	var converted []boredconfig.Route
	for i, r := range routes {
		at := fmt.Sprintf("%s[%d]", field, i)
		if rule, ok := t.conf.RuleNamed(r.Rule); ok && t.draft && !t.reached[r.Rule] && t.way(at+".rule", r.Rule) != "" {
			converted = append(converted, boredconfig.Route{
				Match: matchOf(r.Match), Hops: t.hops(rule.Forward.Way), Routes: t.routes(at+".routes", rule.Forward.Routes),
			})
			continue
		}
		converted = append(converted, boredconfig.Route{
			Match: matchOf(r.Match), Hops: t.hops(r.Way), Routes: t.routes(at+".routes", r.Routes), Action: r.Action,
			ForwardWay: t.way(at+".rule", r.Rule),
		})
	}
	return converted
}

func matchOf(m config.Match) boredconfig.Match {
	return boredconfig.Match{Kinds: valuesOf(m.Kinds), Not: matchesOf(m.Not), And: matchesOf(m.And), Or: matchesOf(m.Or)}
}

func matchesOf(matches config.Matches) boredconfig.Matches {
	var converted boredconfig.Matches
	for _, m := range matches {
		converted = append(converted, matchOf(m))
	}
	return converted
}

func valuesOf(values map[string]config.Values) map[string][]string {
	if len(values) == 0 {
		return nil
	}
	converted := make(map[string][]string, len(values))
	for name, list := range values {
		converted[name] = list
	}
	return converted
}

// proxyOf is rule as the proxy name.
func proxyOf(name string, listen boredconfig.Address, listenWay, way string, rule config.Rule) boredconfig.Proxy {
	proxy := boredconfig.Proxy{
		Name: name, Listen: listen, ListenWay: listenWay,
		Username: rule.Listen.Username, Password: rule.Listen.Password, Cipher: rule.Listen.Cipher, ForwardWay: way,
	}
	for _, protocol := range rule.Listen.Protocols {
		proxy.Protocols = append(proxy.Protocols, boredconfig.Protocol(protocol))
	}
	return proxy
}
