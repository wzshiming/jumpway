package tray

import (
	"net/netip"
	"reflect"
	"slices"

	"github.com/wzshiming/jumpway/app/web/services/configs"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/tproxy"
	"github.com/wzshiming/tun"
)

// ExplainTUN tells how a TUN of settings would split its traffic, with the no_proxy list of the last reload, as tun.Explain does.
func (a *App) ExplainTUN(settings config.TUN) (configs.TUNExplanation, error) {
	return explainTUN(a.lastNoProxy(), settings)
}

// ExplainTPROXY tells how a TPROXY capture of settings would split its traffic, with the no_proxy list of the last reload, as tproxy.Explain does.
func (a *App) ExplainTPROXY(settings config.TPROXY) (configs.TPROXYExplanation, error) {
	return explainTPROXY(a.lastNoProxy(), settings)
}

// lastNoProxy is the no_proxy list the last reload applied; a list of files or URLs is read again only on reload.
func (a *App) lastNoProxy() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.noProxy
}

func explainTUN(noProxy []string, settings config.TUN) (configs.TUNExplanation, error) {
	rules, sets := tunRules(noProxy, settings)
	e, err := tun.Explain(tunConfig(noProxy, settings), tun.Options{Rules: rules, Sets: sets})
	if err != nil {
		return configs.TUNExplanation{}, err
	}
	out := configs.TUNExplanation{Routes: make([]string, 0, len(e.Routes)), Process: processRules(e.Process, sets)}
	for _, route := range e.Routes {
		out.Routes = append(out.Routes, route.String())
	}
	return out, nil
}

func explainTPROXY(noProxy []string, settings config.TPROXY) (configs.TPROXYExplanation, error) {
	cfg := tproxyConfig(noProxy, settings)
	e, err := tproxy.Explain(cfg)
	if err != nil {
		return configs.TPROXYExplanation{}, err
	}
	out := configs.TPROXYExplanation{
		Backend: e.Backend, Sockets: []configs.TPROXYSocket{}, Rules: []configs.TPROXYRule{}, Sets: []configs.TPROXYSet{},
		Process: []configs.TPROXYProcess{}, Families: []configs.TPROXYFamily{},
	}
	for _, family := range e.Families {
		for _, socket := range family.Sockets {
			i := slices.IndexFunc(out.Sockets, func(s configs.TPROXYSocket) bool {
				return s.Network == socket.Network && s.Target == socket.Target && s.Port == socket.Port
			})
			if i < 0 {
				out.Sockets = append(out.Sockets, configs.TPROXYSocket{Network: socket.Network, Target: socket.Target, Port: socket.Port})
				i = len(out.Sockets) - 1
			}
			out.Sockets[i].Families = append(out.Sockets[i].Families, family.Family)
		}
		process := processRules(family.Process, cfg.Sets)
		if i := slices.IndexFunc(out.Process, func(p configs.TPROXYProcess) bool { return reflect.DeepEqual(p.Rules, process) }); i >= 0 {
			out.Process[i].Families = append(out.Process[i].Families, family.Family)
		} else {
			out.Process = append(out.Process, configs.TPROXYProcess{Families: []string{family.Family}, Rules: process})
		}
		f := configs.TPROXYFamily{Family: family.Family, System: []configs.TPROXYPart{}}
		for _, part := range family.System {
			f.System = append(f.System, configs.TPROXYPart{Command: part.Command, Text: part.Text})
		}
		out.Families = append(out.Families, f)
	}
	markSharedParts(out.Families)
	sets := tproxySets{sets: cfg.Sets}
	var origins []int
	for _, r := range e.Rules {
		action := "pass"
		switch {
		case r.Reject:
			action = "reject"
		case r.To != 0:
			action = "capture"
		}
		// The rule of the other network installed for the same TPROXY rule, which does alike, comes right before it.
		if n := len(out.Rules); n != 0 && origins[n-1] == r.Rule && out.Rules[n-1].Action == action && out.Rules[n-1].Port == r.To && slices.Equal(out.Rules[n-1].Families, r.Families) {
			out.Rules[n-1].Networks = append(out.Rules[n-1].Networks, r.Network)
			continue
		}
		out.Rules = append(out.Rules, configs.TPROXYRule{
			Rule: describeRule(cfg.Rules[r.Rule], sets.name), Networks: []string{r.Network}, Action: action, Port: r.To, Families: r.Families,
		})
		origins = append(origins, r.Rule)
	}
	out.Sets = sets.named
	return out, nil
}

// markSharedParts marks the parts every one of two or more families runs alike.
func markSharedParts(families []configs.TPROXYFamily) {
	if len(families) < 2 {
		return
	}
	for i, part := range families[0].System {
		shared := true
		for _, other := range families[1:] {
			if !slices.ContainsFunc(other.System, func(p configs.TPROXYPart) bool { return p.Command == part.Command && p.Text == part.Text }) {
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

// tproxySets collects the sets the rules name, in the order they first name them, with their networks by family.
type tproxySets struct {
	sets  rule.Sets
	named []configs.TPROXYSet
}

func (s *tproxySets) name(set string) string {
	if !slices.ContainsFunc(s.named, func(n configs.TPROXYSet) bool { return n.Name == set }) {
		networks := s.sets[set]
		if set == rule.Reserved {
			networks = rule.ReservedPrefixes()
		}
		named := configs.TPROXYSet{Name: set, IPv4: []string{}, IPv6: []string{}}
		for _, network := range networks {
			if network.Addr().Unmap().Is4() {
				named.IPv4 = append(named.IPv4, network.String())
			} else {
				named.IPv6 = append(named.IPv6, network.String())
			}
		}
		s.named = append(s.named, named)
	}
	return "@" + set
}

// processRules describes rules as JumpWay matches flows by them, with the sets they name, sets' and @reserved.
func processRules(rules []rule.Rule, sets rule.Sets) configs.ProcessRules {
	out := configs.ProcessRules{Rules: make([]configs.ProcessRule, 0, len(rules)), Sets: []configs.ProcessSet{}}
	named := map[string]bool{}
	name := func(set string) string {
		if !named[set] {
			named[set] = true
			networks := sets[set]
			if set == rule.Reserved {
				networks = rule.ReservedPrefixes()
			}
			out.Sets = append(out.Sets, configs.ProcessSet{Name: set, Networks: prefixTexts(networks)})
		}
		return "@" + set
	}
	for _, r := range rules {
		out.Rules = append(out.Rules, describeRule(r, name))
	}
	return out
}

// describeRule describes r as JumpWay matches flows by it, the sets it names written by name.
func describeRule(r rule.Rule, name func(set string) string) configs.ProcessRule {
	p := configs.ProcessRule{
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
