// Package api holds what the JumpWay runtime reports and the interface the user interfaces drive it through,
// so that the web UI services and the tray depend on it rather than on each other or on the runtime itself.
package api

import "github.com/wzshiming/jumpway/config"

// Status is what the user interfaces show about the running app: the web UI listener and every enabled rule.
type Status struct {
	Address string       `json:"address"`
	Running bool         `json:"running"`
	Error   string       `json:"error,omitempty"`
	Rules   []RuleStatus `json:"rules"`
}

// RuleStatus is one rule's listener state; Attempt counts consecutive failed listen attempts.
type RuleStatus struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	// Tun is the TUN's interface name while the rule's TUN half is up.
	Tun string `json:"tun,omitempty"`
	// TProxy is the packet filter backend capturing for the rule while its TPROXY half is up.
	TProxy string `json:"tproxy,omitempty"`
	// Target is the fixed destination for port-forward rules; empty for proxy rules.
	Target  string `json:"target,omitempty"`
	Remote  bool   `json:"remote"`
	Running bool   `json:"running"`
	Attempt int    `json:"attempt,omitempty"`
	Error   string `json:"error,omitempty"`
}

// Defaults are the values the absent fields of the global options stand for on this machine.
// A field whose absence means something no value says, as udp.mode or udp.nat, is left out.
type Defaults struct {
	UDP    config.UDP    `json:"udp"`
	DNS    config.DNS    `json:"dns"`
	IP     config.IP     `json:"ip"`
	TUN    config.TUN    `json:"tun"`
	TPROXY config.TPROXY `json:"tproxy"`
}

// Runtime is the running proxy the service reloads and inspects.
type Runtime interface {
	Reload() error
	Status() Status
	Defaults() Defaults
	// ExplainTUN tells how a TUN of the settings would split its traffic, see TUNExplanation.
	ExplainTUN(settings config.TUN) (TUNExplanation, error)
	// ExplainTPROXY tells how a TPROXY capture of the settings would split its traffic, see TPROXYExplanation.
	ExplainTPROXY(settings config.TPROXY) (TPROXYExplanation, error)
	// DecideRoute tells where a proxy rule's routes send a destination, see RouteQuery.
	DecideRoute(query RouteQuery) (RouteDecision, error)
}

// RouteQuery is a destination to decide by the routes of a proxy rule, without dialing it.
type RouteQuery struct {
	// Rule names the proxy rule whose routes decide, its forward.routes or the global ones; empty takes the global routes.
	Rule string `json:"rule,omitempty"`
	// Network is tcp, the default, or udp.
	Network string `json:"network,omitempty"`
	// Address is the destination, host:port, the host an IP or a domain.
	Address string `json:"address"`
	// Domain, unless empty, is the domain a captured client asked for when Address is an IP, as the TUN and TPROXY entries find it.
	Domain string `json:"domain,omitempty"`
	// Source, unless empty, is the client's ip:port.
	Source string `json:"source,omitempty"`
	// Route, unless nil, are the route settings to decide by in place of the saved ones, as unsaved edits.
	Route *config.Route `json:"route,omitempty"`
}

// RouteDecision is where the routes send a destination.
type RouteDecision struct {
	// Index is that of the route that matched, among the rules decided by; -1 when none did.
	Index int `json:"index"`
	// Route is the route that matched, as written; empty when none did.
	Route string `json:"route,omitempty"`
	// Outbound is where the destination goes: proxy (the rule's own way), direct, reject or an outbound's name.
	Outbound string `json:"outbound"`
	// Via are the proxies of the way the destination goes through, empty for direct and reject.
	Via []string `json:"via,omitempty"`
	// Domain is the domain the routes matched by.
	Domain string `json:"domain,omitempty"`
	// Addrs are the addresses the routes matched by: the IP of Address, or those its domain resolved to on this machine.
	Addrs []string `json:"addrs,omitempty"`
	// Addr is the address of Addrs the route matched.
	Addr string `json:"addr,omitempty"`
	// Country and ASN are where Addr is, for a route of a country or an autonomous system.
	Country string `json:"country,omitempty"`
	ASN     uint32 `json:"asn,omitempty"`
	// ResolveError is why the domain did not resolve, which left the routes matching addresses unmatched.
	ResolveError string `json:"resolve_error,omitempty"`
}

// TUNExplanation is how a TUN splits its traffic between the system and JumpWay: the routes its rules generate,
// which take the traffic into the TUN by its destination alone, and the rules JumpWay still decides those flows by.
type TUNExplanation struct {
	// Routes are the destinations routed into the TUN, merged.
	Routes []string `json:"routes"`
	// Process are the rules JumpWay decides the flows of the routes by, in order.
	Process ProcessRules `json:"process"`
}

// ProcessRules are the rules JumpWay matches the flows by in its own process, with github.com/wzshiming/netflow/rule, in
// order: the first that matches decides, and a flow none matches is let through.
type ProcessRules struct {
	Rules []ProcessRule `json:"rules"`
	// Sets are the sets the rules name, in the order they first name them, with their networks.
	Sets []ProcessSet `json:"sets"`
}

// ProcessRule is one rule JumpWay matches flows by, as it reads it.
type ProcessRule struct {
	// Rule is the rule as it is written.
	Rule string `json:"rule"`
	// Action is capture (through the rule's way), pass (directly) or reject.
	Action string `json:"action"`
	// Name, of a capture rule, names the flows it captures.
	Name string `json:"name,omitempty"`
	// Network is tcp or udp; empty matches both.
	Network string `json:"network,omitempty"`
	// Protocol is the protocol the flow is told to be from what its client sends first; empty matches every one.
	Protocol string `json:"protocol,omitempty"`
	// Ports are the destination ports and ranges; empty matches every port.
	Ports []string `json:"ports,omitempty"`
	// Destinations are the networks, domains and sets, after @, of the destinations; empty matches every one.
	Destinations []string `json:"destinations,omitempty"`
	// SourcePorts are the source ports and ranges; empty matches every port.
	SourcePorts []string `json:"source_ports,omitempty"`
	// Sources are the networks and sets, after @, of the sources; empty matches every one.
	Sources []string `json:"sources,omitempty"`
	// Sniffs tells that the flow is read first, for its protocol or its domain, before the rule can decide.
	Sniffs bool `json:"sniffs,omitempty"`
}

// ProcessSet is a set the rules name and its networks.
type ProcessSet struct {
	Name     string   `json:"name"`
	Networks []string `json:"networks"`
}

// TPROXYExplanation is how a TPROXY capture splits its traffic between the packet filter and JumpWay, for both IP families
// together: what differs between them is told by the families of each socket and rule, and by the sets, whose networks are
// split by family.
type TPROXYExplanation struct {
	// Backend is the packet filter that installs the rules.
	Backend string `json:"backend"`
	// Sockets are those the packet filter redirects the traffic to; a socket has the same port in every family.
	Sockets []TPROXYSocket `json:"sockets"`
	// Rules are the rules the packet filter installs, in order: the first that matches the traffic of its network decides,
	// and the traffic none matches is let through. The traffic of JumpWay itself is let through before them.
	Rules []TPROXYRule `json:"rules"`
	// Sets are the sets the rules name, in the order they first name them, with their networks by family.
	Sets []TPROXYSet `json:"sets"`
	// Process are the rules JumpWay decides the captured flows by: one entry for every family when they are the same in
	// each, or one for each family.
	Process []TPROXYProcess `json:"process"`
	// Families are the families whose traffic a rule captures or rejects, IPv4 first, with the commands the backend runs.
	Families []TPROXYFamily `json:"families"`
}

// TPROXYSocket is the listener, or a socket of UDP, the captured traffic is redirected to.
type TPROXYSocket struct {
	// Network is tcp or udp.
	Network string `json:"network"`
	// Target is the destination port of the datagrams of a socket of one port; 0 for every port.
	Target uint16 `json:"target,omitempty"`
	// Port is the socket's port; those the system picks are shown as placeholders from 65001 on.
	Port int `json:"port"`
	// Families are the families the socket is opened for.
	Families []string `json:"families"`
}

// TPROXYRule is a rule the packet filter installs.
type TPROXYRule struct {
	// Rule is the TPROXY rule it is installed for, as JumpWay reads it. The packet filter matches a rule that sniffs by its
	// addresses and ports alone, and JumpWay then matches its protocol and domains, see TPROXYExplanation.Process.
	Rule ProcessRule `json:"rule"`
	// Networks are tcp, udp or both, which the rule does alike.
	Networks []string `json:"networks"`
	// Action is capture, which redirects the traffic to the socket of Port, pass or reject.
	Action string `json:"action"`
	// Port is the port of the socket of a capture rule.
	Port int `json:"port,omitempty"`
	// Families are the families the rule is installed for: a family whose addresses the rule has none of, or whose
	// traffic an earlier rule decides all of, has none.
	Families []string `json:"families"`
	// Narrow are the destinations of a pass rule too narrow for the packet filter, IPv4 networks longer than /16 and IPv6
	// ones longer than /48, such as single addresses of no_proxy: it matches the wide ones alone, and JumpWay lets the
	// traffic to these through itself. A pass rule of narrow destinations alone is not installed at all.
	Narrow []string `json:"narrow,omitempty"`
}

// TPROXYSet is a set the rules name and its networks, by family.
type TPROXYSet struct {
	Name string   `json:"name"`
	IPv4 []string `json:"ipv4"`
	IPv6 []string `json:"ipv6"`
}

// TPROXYProcess are the rules JumpWay decides the captured flows of Families by.
type TPROXYProcess struct {
	Families []string     `json:"families"`
	Rules    ProcessRules `json:"rules"`
}

// TPROXYFamily is what the backend runs for the traffic of one family.
type TPROXYFamily struct {
	// Family is IPv4 or IPv6.
	Family string `json:"family"`
	// System is what the backend installs, in order.
	System []TPROXYPart `json:"system"`
}

// TPROXYPart is one piece of what the backend installs: Text, which Command takes.
type TPROXYPart struct {
	Command string `json:"command"`
	Text    string `json:"text"`
	// Shared tells that every family runs this same part.
	Shared bool `json:"shared,omitempty"`
}
