package engine

import (
	"net/netip"
	"reflect"
	"slices"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/plugin"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/tproxy"
	"github.com/wzshiming/tun"
)

// ExplainTUN tells how a TUN of settings would split its traffic, with the no_proxy list, the plugins and the fake
// addresses of the last reload, as tun.Explain does.
func (e *Engine) ExplainTUN(settings config.TUN) (api.TUNExplanation, error) {
	noProxy, plugins, fakeRanges, tunHosts, mode, _ := e.lastCapture()
	return explainTUN(noProxy, withCaptureSets(settings.WithDefaults(mode, plugins), fakeRanges, tunHosts))
}

// ExplainTPROXY tells how a TPROXY capture of settings would split its traffic, with the no_proxy list, the plugins
// and the fake addresses of the last reload, as tproxy.Explain does.
func (e *Engine) ExplainTPROXY(settings config.TPROXY) (api.TPROXYExplanation, error) {
	noProxy, plugins, fakeRanges, tunHosts, mode, ip := e.lastCapture()
	return explainTPROXY(noProxy, withCaptureSets(settings.WithDefaults(mode, ip, plugins), fakeRanges, tunHosts))
}

// lastCapture is the no_proxy list, the plugins, the ranges of the fake addresses, the TUN's own addresses and the mode
// of the transparent proxy the last reload applied, whose default rules a draft without rules of its own takes; a list of files or URLs
// is read again only on reload.
func (e *Engine) lastCapture() ([]string, []plugin.Plugin, []netip.Prefix, []netip.Prefix, string, config.IP) {
	e.mu.Lock()
	defer e.mu.Unlock()
	tunHosts := e.tunHosts
	if tunHosts == nil {
		tunHosts = config.TUNAddressHosts(nil)
	}
	return e.noProxy, e.plugins, e.fakeRanges, tunHosts, e.captureMode, e.captureIP
}

func explainTUN(noProxy []string, settings config.TUN) (api.TUNExplanation, error) {
	rules, sets := tunRules(noProxy, settings)
	e, err := tun.Explain(tunConfig(noProxy, settings), tun.Options{Rules: rules, Sets: sets})
	if err != nil {
		return api.TUNExplanation{}, err
	}
	out := api.TUNExplanation{Routes: make([]string, 0, len(e.Routes)), Process: processRules(e.Process, sets)}
	for _, route := range e.Routes {
		out.Routes = append(out.Routes, route.String())
	}
	return out, nil
}

func explainTPROXY(noProxy []string, settings config.TPROXY) (api.TPROXYExplanation, error) {
	cfg := tproxyConfig(noProxy, settings)
	e, err := tproxy.Explain(cfg)
	if err != nil {
		return api.TPROXYExplanation{}, err
	}
	sets := namedSets{sets: cfg.Sets}
	rules := explainRules(e.Rules, cfg.Rules, &sets)
	return api.TPROXYExplanation{
		Backend:  e.Backend,
		Sockets:  explainSockets(e.Families),
		Rules:    rules,
		Sets:     tproxySets(&sets),
		Process:  explainProcess(e.Families, cfg.Sets),
		Families: explainFamilies(e.Families),
	}, nil
}

// explainSockets are the sockets of the families, each once with the families that open it.
func explainSockets(families []tproxy.FamilyExplanation) []api.TPROXYSocket {
	sockets := []api.TPROXYSocket{}
	for _, family := range families {
		for _, socket := range family.Sockets {
			i := slices.IndexFunc(sockets, func(s api.TPROXYSocket) bool {
				return s.Network == socket.Network && s.Target == socket.Target && s.Port == socket.Port
			})
			if i < 0 {
				sockets = append(sockets, api.TPROXYSocket{Network: socket.Network, Target: socket.Target, Port: socket.Port})
				i = len(sockets) - 1
			}
			sockets[i].Families = append(sockets[i].Families, family.Family)
		}
	}
	return sockets
}

// explainProcess are the rules JumpWay matches the flows of the families by, the families alike sharing an entry.
func explainProcess(families []tproxy.FamilyExplanation, sets rule.Sets) []api.TPROXYProcess {
	processes := []api.TPROXYProcess{}
	for _, family := range families {
		process := processRules(family.Process, sets)
		if i := slices.IndexFunc(processes, func(p api.TPROXYProcess) bool { return reflect.DeepEqual(p.Rules, process) }); i >= 0 {
			processes[i].Families = append(processes[i].Families, family.Family)
		} else {
			processes = append(processes, api.TPROXYProcess{Families: []string{family.Family}, Rules: process})
		}
	}
	return processes
}

// explainFamilies are what the system runs for each family, the parts every family runs alike marked.
func explainFamilies(families []tproxy.FamilyExplanation) []api.TPROXYFamily {
	out := []api.TPROXYFamily{}
	for _, family := range families {
		f := api.TPROXYFamily{Family: family.Family, System: []api.TPROXYPart{}}
		for _, part := range family.System {
			f.System = append(f.System, api.TPROXYPart{Command: part.Command, Text: part.Text})
		}
		out = append(out, f)
	}
	markSharedParts(out)
	return out
}

// explainRules describes the system rules installed for the TPROXY rules, the sets they name collected in sets. The
// rules of both networks installed alike for one TPROXY rule share an entry.
func explainRules(installed []tproxy.SystemRule, rules []rule.Rule, sets *namedSets) []api.TPROXYRule {
	out := []api.TPROXYRule{}
	var origins []int
	for _, r := range installed {
		action := ruleAction(r)
		// The rule of the other network installed for the same TPROXY rule, which does alike, comes right before it.
		if n := len(out); n != 0 && origins[n-1] == r.Rule && out[n-1].Action == action && out[n-1].Port == r.To && slices.Equal(out[n-1].Families, r.Families) {
			out[n-1].Networks = append(out[n-1].Networks, r.Network)
			continue
		}
		out = append(out, api.TPROXYRule{
			Rule: describeRule(rules[r.Rule], sets.name), Networks: []string{r.Network}, Action: action, Port: r.To, Families: r.Families,
		})
		if len(r.Narrow) != 0 {
			out[len(out)-1].Narrow = prefixTexts(r.Narrow)
		}
		origins = append(origins, r.Rule)
	}
	return out
}

// ruleAction is what the system rule r does with the traffic it matches: reject, capture or pass.
func ruleAction(r tproxy.SystemRule) string {
	switch {
	case r.Reject:
		return "reject"
	case r.To != 0:
		return "capture"
	}
	return "pass"
}

// markSharedParts marks the parts every one of two or more families runs alike.
func markSharedParts(families []api.TPROXYFamily) {
	if len(families) < 2 {
		return
	}
	for i, part := range families[0].System {
		shared := true
		for _, other := range families[1:] {
			if !slices.ContainsFunc(other.System, func(p api.TPROXYPart) bool { return p.Command == part.Command && p.Text == part.Text }) {
				shared = false
				break
			}
		}
		if !shared {
			continue
		}
		families[0].System[i].Shared = true
		for _, other := range families[1:] {
			for j, p := range other.System {
				if p.Command == part.Command && p.Text == part.Text {
					other.System[j].Shared = true
				}
			}
		}
	}
}

// namedSets collects the sets rules name, in the order they first name them.
type namedSets struct {
	sets  rule.Sets
	names []string
}

// name records set and returns how a rule names it.
func (s *namedSets) name(set string) string {
	if !slices.Contains(s.names, set) {
		s.names = append(s.names, set)
	}
	return "@" + set
}

// networks are those of set: the reserved blocks for @reserved, else those of sets.
func (s *namedSets) networks(set string) []netip.Prefix {
	if set == rule.Reserved {
		return rule.ReservedPrefixes()
	}
	return s.sets[set]
}

// tproxySets are the sets named, with their networks by family; empty, not nil, when none is: the web UI lists them.
func tproxySets(sets *namedSets) []api.TPROXYSet {
	out := []api.TPROXYSet{}
	for _, set := range sets.names {
		named := api.TPROXYSet{Name: set, IPv4: []string{}, IPv6: []string{}}
		for _, network := range sets.networks(set) {
			if network.Addr().Unmap().Is4() {
				named.IPv4 = append(named.IPv4, network.String())
			} else {
				named.IPv6 = append(named.IPv6, network.String())
			}
		}
		out = append(out, named)
	}
	return out
}

// processRules describes rules as JumpWay matches flows by them, with the sets they name, sets' and @reserved.
func processRules(rules []rule.Rule, sets rule.Sets) api.ProcessRules {
	out := api.ProcessRules{Rules: make([]api.ProcessRule, 0, len(rules)), Sets: []api.ProcessSet{}}
	named := namedSets{sets: sets}
	for _, r := range rules {
		out.Rules = append(out.Rules, describeRule(r, named.name))
	}
	for _, set := range named.names {
		out.Sets = append(out.Sets, api.ProcessSet{Name: set, Networks: prefixTexts(named.networks(set))})
	}
	return out
}

// describeRule describes r as JumpWay matches flows by it, the sets it names written by name.
func describeRule(r rule.Rule, name func(set string) string) api.ProcessRule {
	p := api.ProcessRule{
		Rule: r.String(), Action: r.Action.String(), Name: r.Name, Network: string(r.Network), Protocol: string(r.Protocol),
		Ports: portTexts(r.Ports), SourcePorts: portTexts(r.SourcePorts), Sniffs: r.Sniffs(),
	}
	p.Destinations = append(prefixTexts(r.Destinations), r.Domains...)
	for _, set := range r.Sets {
		p.Destinations = append(p.Destinations, name(set))
	}
	if r.Local {
		p.Destinations = append(p.Destinations, "@"+rule.Local)
	}
	p.Sources = prefixTexts(r.Sources)
	for _, set := range r.SourceSets {
		p.Sources = append(p.Sources, name(set))
	}
	return p
}

func prefixTexts(prefixes []netip.Prefix) []string {
	texts := make([]string, 0, len(prefixes))
	for _, prefix := range prefixes {
		texts = append(texts, prefix.String())
	}
	return texts
}

func portTexts(ports []rule.PortRange) []string {
	var texts []string
	for _, port := range ports {
		texts = append(texts, port.String())
	}
	return texts
}
