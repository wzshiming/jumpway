package engine

import (
	"net/netip"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/tproxy"
	"github.com/wzshiming/tun"
)

// ExplainTUN tells how a TUN of settings would split its traffic, with the no_proxy list of the last reload, as tun.Explain does.
func (a *Engine) ExplainTUN(settings config.TUN) (api.TUNExplanation, error) {
	return explainTUN(a.lastNoProxy(), settings)
}

// ExplainTPROXY tells how a TPROXY capture of settings would split its traffic, with the no_proxy list of the last reload, as tproxy.Explain does.
func (a *Engine) ExplainTPROXY(settings config.TPROXY) (api.TPROXYExplanation, error) {
	return explainTPROXY(a.lastNoProxy(), settings)
}

// lastNoProxy is the no_proxy list the last reload applied; a list of files or URLs is read again only on reload.
func (a *Engine) lastNoProxy() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.noProxy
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
	out := api.TPROXYExplanation{Backend: e.Backend, Families: []api.TPROXYFamily{}}
	for _, family := range e.Families {
		f := api.TPROXYFamily{Family: family.Family, Sockets: []api.TPROXYSocket{}, System: []api.TPROXYPart{}, Process: processRules(family.Process, cfg.Sets)}
		for _, socket := range family.Sockets {
			f.Sockets = append(f.Sockets, api.TPROXYSocket{Network: socket.Network, Target: socket.Target, Port: socket.Port})
		}
		for _, part := range family.System {
			f.System = append(f.System, api.TPROXYPart{Command: part.Command, Text: part.Text})
		}
		out.Families = append(out.Families, f)
	}
	return out, nil
}

// processRules describes rules as JumpWay matches flows by them, with the sets they name, sets' and @reserved.
func processRules(rules []rule.Rule, sets rule.Sets) api.ProcessRules {
	out := api.ProcessRules{Rules: make([]api.ProcessRule, 0, len(rules)), Sets: []api.ProcessSet{}}
	named := map[string]bool{}
	name := func(set string) string {
		if !named[set] {
			named[set] = true
			networks := sets[set]
			if set == rule.Reserved {
				networks = rule.ReservedPrefixes()
			}
			out.Sets = append(out.Sets, api.ProcessSet{Name: set, Networks: prefixTexts(networks)})
		}
		return "@" + set
	}
	for _, r := range rules {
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
		out.Rules = append(out.Rules, p)
	}
	return out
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
