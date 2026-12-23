package engine

import (
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
)

// Rule is what the engine knows of an enabled rule, running or not, and what a user interface shows of it. The
// engine's own, which a rule's runtime updates, are guarded by Engine.mu; Snapshot hands out copies.
type Rule struct {
	Name string
	// ListenAddress is the configured listen address; Address the bound one, or ListenAddress before the first bind.
	ListenAddress, Address string
	// Tun is the TUN's interface while the rule's TUN half is up; TProxy the packet filter backend while its TPROXY half is.
	Tun, TProxy string
	// Target is the fixed destination of a port-forward rule.
	Target  string
	Remote  bool
	Virtual bool
	// HTTP tells that the rule serves the HTTP proxy protocol.
	HTTP bool
	// SOCKS tells that the rule serves the SOCKS5 proxy protocol.
	SOCKS   bool
	Running bool
	Attempt int
	Err     error
}

// LocalProxy reports whether the rule is an HTTP proxy on this machine, usable as the system proxy.
func (r Rule) LocalProxy() bool {
	return !r.Remote && !r.Virtual && r.Target == "" && r.HTTP
}

// TUNCapable reports whether the rule is a proxy that runs on this machine, and so can serve the TUN or the TPROXY
// entry. A port forward, which sends every connection to its one target, is no proxy: it carries no captured traffic.
func (r Rule) TUNCapable() bool { return !r.Remote && !r.Virtual && r.Target == "" }

// DisplayAddress is the bound address, or the configured one before the first bind, made dialable for local rules.
func (r Rule) DisplayAddress() string {
	address := r.Address
	if address == "" {
		address = r.ListenAddress
	}
	if !r.Remote {
		address = formatAddress(address)
	}
	return address
}

// Snapshot is the state a user interface shows.
type Snapshot struct {
	// WebAddress is the address the web UI listens on.
	WebAddress string
	// WebErr is why the web UI does not listen; LastErr why the last reload applied nothing.
	WebErr, LastErr error
	// SystemProxyRule names the rule the system proxy points at; empty in manual mode.
	SystemProxyRule string
	// TUNRule and TPROXYRule name the rule the TUN and the TPROXY entries of the transparent proxy run from; empty for
	// an entry its share of the traffic leaves out, and both while it is off.
	TUNRule, TPROXYRule string
	// Language is the language the config sets, see config.Config.Language; empty follows the system's.
	Language string
	// Startup tells whether JumpWay can launch at startup here, and whether it does, see Options.Startup.
	Startup api.Startup
	Rules   []Rule
	// SystemProxy are the system_proxy settings, by which Copy Proxy Command copies, and NoProxy the no_proxy list.
	SystemProxy config.SystemProxy
	NoProxy     []string
}

// TransparentRule names the rule the transparent proxy runs from; empty while it is off.
func (s Snapshot) TransparentRule() string {
	if s.TUNRule != "" {
		return s.TUNRule
	}
	return s.TPROXYRule
}

// Rule is the rule called name, false when no enabled rule is.
func (s Snapshot) Rule(name string) (Rule, bool) {
	for _, rule := range s.Rules {
		if rule.Name == name {
			return rule, true
		}
	}
	return Rule{}, false
}

// LocalProxyAddress is the address of the named rule when it is a local HTTP proxy, else empty.
func (s Snapshot) LocalProxyAddress(name string) string {
	if rule, ok := s.Rule(name); ok && rule.LocalProxy() {
		return rule.DisplayAddress()
	}
	return ""
}
