package api

import "net"

// Rule is what the runtime tells of an enabled rule, running or not, and what a user interface shows of it.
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
		address = DialableAddress(address)
	}
	return address
}

// Snapshot is the state of the runtime.
type Snapshot struct {
	// TUNRule and TPROXYRule name the rule the TUN and the TPROXY entries of the transparent proxy run from; empty for
	// an entry its share of the traffic leaves out, and both while it is off.
	TUNRule, TPROXYRule string
	Rules               []Rule
	// NoProxy is the no_proxy list, as its sources gave it.
	NoProxy []string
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

// Status is s as the interfaces show it.
func (s Snapshot) Status() Status {
	status := Status{
		TransparentProxy: Mode{Supported: TUNSupported || TPROXYSupported, Rule: s.TransparentRule(), Rules: []string{}},
		Rules:            make([]RuleStatus, 0, len(s.Rules)),
	}
	for _, rule := range s.Rules {
		state := RuleStatus{
			Name:    rule.Name,
			Address: rule.Address,
			Tun:     rule.Tun,
			TProxy:  rule.TProxy,
			Target:  rule.Target,
			Remote:  rule.Remote,
			Running: rule.Running,
			Attempt: rule.Attempt,
		}
		if rule.Err != nil {
			state.Error = rule.Err.Error()
		}
		status.Rules = append(status.Rules, state)
		if rule.TUNCapable() {
			status.TransparentProxy.Rules = append(status.TransparentProxy.Rules, rule.Name)
		}
	}
	return status
}

// DialableAddress is address, a host:port to listen on, as this machine dials it: it replaces an unspecified
// host with loopback.
func DialableAddress(address string) string {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return address
	}
	if net.ParseIP(host).IsUnspecified() {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}
