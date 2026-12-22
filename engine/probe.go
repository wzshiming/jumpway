package engine

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"

	"github.com/wzshiming/bridge"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
)

var _ api.Prober = (*Engine)(nil)

// probeState is what the probes of the diagnostics build their ways by: the config the last reload applied, its
// nodes resolved, and the policy of its rules, whose base escapes the capture that runs.
type probeState struct {
	conf   *config.Config
	policy rulePolicy
}

// ProbeVias tells the ways a probe can go out through; see api.Prober.
func (e *Engine) ProbeVias() api.ProbeVias {
	vias := api.ProbeVias{Rules: []string{}, Nodes: []string{}}
	state := e.probe.Load()
	if state == nil {
		return vias
	}
	for _, rule := range state.conf.Rules {
		if rule.Forward.Target() == "" {
			vias.Rules = append(vias.Rules, rule.Name)
		}
	}
	for _, node := range append(slices.Clone(state.conf.Nodes), state.conf.SSHNodes()...) {
		vias.Nodes = append(vias.Nodes, node.Name)
	}
	return vias
}

// ProbeTransport is a transport that goes out the way via says, built for ctx; see api.Prober. The traffic of the
// probes is not counted in the statistics of the rules, but for that sent as another process.
func (e *Engine) ProbeTransport(ctx context.Context, via api.ProbeVia) (http.RoundTripper, error) {
	state := e.probe.Load()
	if state == nil {
		return nil, errors.New("no config is applied yet")
	}
	rule, err := probeRule(state, via)
	if err != nil {
		return nil, err
	}
	transport := directTransport()
	transport.Proxy = nil
	transport.DisableKeepAlives = true
	switch {
	case via.Process:
		transport.Proxy = e.processProxy()
		transport.DialContext = processDialer.DialContext
	case via.Rule != "":
		dialer, err := e.buildDialer(ctx, rule, nil, state.policy, state.policy.dnsGroupOf(rule))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", via, err)
		}
		transport.DialContext = dialer.DialContext
	case via.Node != "":
		dialer, err := e.buildDialer(ctx, rule, nil, state.policy, nil)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", via, err)
		}
		transport.DialContext = dialer.DialContext
	default:
		// From this machine, over the base that escapes the capture, as no_proxy does.
		transport.DialContext = state.policy.base.DialContext
	}
	return transport, nil
}

// ProbePacket is a UDP socket that goes out the way via says, built for ctx; see api.Prober. Its datagrams are not
// counted in the statistics of the rules.
func (e *Engine) ProbePacket(ctx context.Context, via api.ProbeVia) (net.PacketConn, error) {
	state := e.probe.Load()
	if state == nil {
		return nil, errors.New("no config is applied yet")
	}
	rule, err := probeRule(state, via)
	if err != nil {
		return nil, err
	}
	if via.Process {
		return (&net.ListenConfig{}).ListenPacket(ctx, "udp", "")
	}
	var dialer bridge.Dialer = state.policy.base
	if via.Rule != "" || via.Node != "" {
		var group *dnsGroupWay
		if via.Rule != "" {
			group = state.policy.dnsGroupOf(rule)
		}
		built, err := e.buildDialer(ctx, rule, nil, state.policy, group)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", via, err)
		}
		dialer = built
	}
	return newUDPListenConfig(rule, state.policy, dialer, nil, false).ListenPacket(ctx, "udp", "")
}

// processDialer dials as any other process does: on sockets the bypass of the captures knows nothing of. The captures
// tell JumpWay's own sockets by their mark or by the interface they are bound to, not by the process.
var processDialer = &net.Dialer{Timeout: dialTimeout}

// processProxy is the proxy a program that follows the system proxy sends its HTTP requests through, as JumpWay last
// set it: that of the scheme of the request, else the SOCKS one. A PAC file and the automatic detection are not
// followed. The hosts that bypass it are asked through it all the same, as the rule sends them out directly itself.
func (e *Engine) processProxy() func(*http.Request) (*url.URL, error) {
	e.mu.Lock()
	want := e.systemProxyApplied
	e.mu.Unlock()
	return func(request *http.Request) (*url.URL, error) {
		switch {
		case want.Address == "":
			return nil, nil
		case request.URL.Scheme == "http" && want.HTTP, request.URL.Scheme == "https" && want.HTTPS:
			return &url.URL{Scheme: "http", Host: want.Address}, nil
		case want.SOCKS:
			return &url.URL{Scheme: "socks5h", Host: want.Address}, nil
		}
		return nil, nil
	}
}

// probeRule is the rule a probe through via goes as: the rule it names, a rule of the node it names alone, or a rule
// without a way, from this machine.
func probeRule(state *probeState, via api.ProbeVia) (config.Rule, error) {
	switch {
	case via.Rule != "" && via.Node != "", via.Process && (via.Rule != "" || via.Node != ""):
		return config.Rule{}, errors.New("give a rule, a node or process, only one of them")
	case via.Rule != "":
		rule, ok := state.conf.RuleNamed(via.Rule)
		if !ok {
			return config.Rule{}, fmt.Errorf("rule %q does not exist", via.Rule)
		}
		if rule.Forward.Target() != "" {
			return config.Rule{}, fmt.Errorf("rule %q forwards a port to %s, it proxies nothing", via.Rule, rule.Forward.Target())
		}
		return rule, nil
	case via.Node != "":
		if _, ok := state.conf.NodeNamed(via.Node); !ok {
			return config.Rule{}, fmt.Errorf("node %q does not exist", via.Node)
		}
		// A rule of the node alone, as a rule whose way names it goes through it.
		rule := config.Rule{Name: "node:" + via.Node}
		rule.Forward.Way = state.conf.ResolveWay([]bridgeconfig.Node{{LB: []string{via.Node}}})
		return rule, nil
	}
	return config.Rule{Name: "direct"}, nil
}
