// Package api holds what the JumpWay runtime reports and the interface the user interfaces drive it through,
// so that the web UI services and the tray depend on it rather than on each other or on the runtime itself.
package api

import (
	"context"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/lists"
	"net"
	"net/http"
)

// Status is what the user interfaces show about the running app: the web UI listener, the language, the launch at
// startup, the proxy modes and every enabled rule. The tray and the web UI show the same.
type Status struct {
	Address string `json:"address"`
	Running bool   `json:"running"`
	Error   string `json:"error,omitempty"`
	// OS is the system JumpWay runs on, as Go names it: linux, darwin, windows and so on.
	OS string `json:"os"`
	// Language is the language the tray and the web UI show.
	Language Language `json:"language"`
	// Startup is whether JumpWay launches at startup.
	Startup Startup `json:"startup"`
	// Modes are the proxy modes, as the tray offers them.
	Modes Modes        `json:"modes"`
	Rules []RuleStatus `json:"rules"`
}

// Language is the language the tray and the web UI show: the one the config sets, or that of the system JumpWay runs
// on when it sets none.
type Language struct {
	// Current is the language they show, en or zh.
	Current string `json:"current"`
	// Setting is the language the config sets; empty follows the system's.
	Setting string `json:"setting,omitempty"`
	// System is the language of the system, en or zh, which an empty Setting follows.
	System string `json:"system"`
}

// Startup is whether JumpWay launches at startup: whether the OS service that launches it, a login item of the user on
// macOS and a system service on Linux and Windows, is installed.
type Startup struct {
	// Supported tells that this system has a service manager to install the service with.
	Supported bool `json:"supported"`
	// Enabled tells that the service is installed.
	Enabled bool `json:"enabled"`
}

// The proxy modes, as SelectMode names them. ModeTUN and ModeTPROXY are the transparent proxy with the preset of
// that name, see config.Capture.Mode.
const (
	ModeSystemProxy      = "system-proxy"
	ModeTransparentProxy = "transparent-proxy"
	ModeTUN              = "tun"
	ModeTPROXY           = "tproxy"
)

// Modes are the proxy modes: the system proxy, which points the HTTP proxy of the system at a rule, and the
// transparent proxy, which captures the traffic of this machine through a rule with the TUN, the TPROXY entry or both,
// as its share of the traffic says, see config.Capture.
type Modes struct {
	SystemProxy      Mode `json:"system_proxy"`
	TransparentProxy Mode `json:"transparent_proxy"`
}

// Mode is a proxy mode and the rule it runs from.
type Mode struct {
	// Supported tells that JumpWay offers the mode: the headless service leaves the system proxy alone, and the
	// transparent proxy is not on every platform.
	Supported bool `json:"supported"`
	// Rule names the rule the mode runs from; empty while it is off.
	Rule string `json:"rule,omitempty"`
	// Rules are the rules the mode can run from, in the order of the config: the local HTTP proxies for the system
	// proxy, the rules on this machine for the transparent proxy.
	Rules []string `json:"rules"`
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
// A field whose absence means something no value says, as udp.mode or udp.nat, is left out. IP is deliberately never
// set: both families are on unless the options turn one off, which its zero value already says.
type Defaults struct {
	UDP    config.UDP    `json:"udp"`
	IP     config.IP     `json:"ip"`
	TUN    config.TUN    `json:"tun"`
	TPROXY config.TPROXY `json:"tproxy"`
	FakeIP config.FakeIP `json:"fake_ip"`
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
	// SelectMode makes the named rule the one the mode, ModeSystemProxy or ModeTransparentProxy, runs from, or turns
	// the mode off for an empty name, as the tray does, and returns once it applied; ModeTUN and ModeTPROXY select the
	// transparent proxy with that preset. The transparent proxy is saved in the config; the system proxy is not.
	SelectMode(mode, name string) error
	// SelectLanguage makes the tray and the web UI show the language of code, en or zh, or that of the system for an
	// empty code, as the tray does, saving it in the config, and returns once it applied.
	SelectLanguage(code string) error
	// Lists tells the state of the lists of the config as they run, sorted by name: how many entries each holds, when
	// its file or its URL was last read and why that failed.
	Lists() []lists.Status
	// RefreshList reads the file of the list name again, or has its URL downloaded again without waiting for it.
	RefreshList(name string) error
	// HostsFiles tells the state of the hosts files of the DNS of the config as they run, by the name of the DNS,
	// sorted by it, of those that have any.
	HostsFiles() []lists.Status
	// RefreshHostsFiles reads the hosts files of the DNS name again, or has their URLs downloaded again.
	RefreshHostsFiles(name string) error
	// TraceRoute tells the path a connection of network to address, a domain or an address with or without a port,
	// of protocol as though sniffing told it, would take along routes, the routes of a forward way, saved or not, by
	// the lists and the databases as they run, without dialling anything.
	TraceRoute(ctx context.Context, routes []config.Route, network, address, protocol string) (RouteTrace, error)
	// CopyCommands expands the copy commands of settings as Copy Proxy Command of the tray would for the local HTTP
	// proxy rule called name, or, for an empty name, for the rule the system proxy is on, else the first such rule:
	// with its address, the no_proxy list as it runs and the PAC of settings.
	CopyCommands(settings config.SystemProxy, name string) CopyCommands
	// SetStartup installs the OS service that launches JumpWay at startup, or removes it, as the tray does, and
	// returns once it applied, with the error of the service manager.
	SetStartup(enabled bool) error
}

// CopyCommands are the copy commands of Copy Proxy Command as the tray would copy them for a rule.
type CopyCommands struct {
	// Rule names the local HTTP proxy rule they were expanded for; empty when there is none, which leaves Commands
	// empty.
	Rule string `json:"rule,omitempty"`
	// Address is the address of the rule.
	Address string `json:"address,omitempty"`
	// Commands are the commands, expanded, in the order of the settings.
	Commands []config.CopyCommand `json:"commands"`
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

// RouteTrace is the path a connection takes along the routes of a forward way.
type RouteTrace struct {
	// Path are the indexes of the routes the connection matches, one for each fork it comes to: the first among the
	// routes of the forward way, the next among the routes after the way of that one, and so on. It ends where no
	// route matches, or with a route that forks no more.
	Path []int `json:"path"`
	// Network, Protocol, Domain, Address and Port are the connection as it was matched: tcp unless udp was asked for
	// or the protocol is quic, the protocol as though sniffing told it, empty for none, a destination given as a
	// domain or as an address, and the port given, or else that of the protocol: 80 for http, 22 for ssh, 1080 for
	// socks4 and socks5, 443 for the others and none.
	Network  string `json:"network"`
	Protocol string `json:"protocol,omitempty"`
	Domain   string `json:"domain,omitempty"`
	Address  string `json:"address,omitempty"`
	Port     int    `json:"port"`
	// Addresses are the addresses the domain resolved to on this machine, when a route asked for them.
	Addresses []string `json:"addresses,omitempty"`
	// Locations are where the addresses are, when a route asked for it, in the order of Addresses or for Address.
	Locations []RouteLocation `json:"locations,omitempty"`
	// Rules are the rules the path hands the connection to, see config.Route.Rule, one after another, each with the
	// path it then takes along the routes of that rule; none when the path ends otherwise.
	Rules []RouteHandoff `json:"rules,omitempty"`
}

// RouteHandoff is a rule a path hands a connection to, and the path it takes along the routes of that rule.
type RouteHandoff struct {
	Rule string `json:"rule"`
	// Path are the indexes of the routes taken, as RouteTrace.Path.
	Path []int `json:"path"`
}

// RouteLocation is where an address a route was matched by is.
type RouteLocation struct {
	// Country is its ISO 3166-1 alpha-2 code, empty when unknown.
	Country string `json:"country,omitempty"`
	// ASN is the number of the autonomous system announcing it, 0 when unknown.
	ASN uint32 `json:"asn,omitempty"`
	// Private tells that the address is not routed on the Internet.
	Private bool `json:"private,omitempty"`
}

// ProbeVia is the way a probe of the diagnostics goes out: through the forward way of the proxy rule Rule, with its
// routes, its DNS and the no-proxy list, as a connection of a client of the rule would; through the node Node alone; as
// one of any other process of this machine, when Process is true; or directly from this machine, when none is given. At
// most one of them is set.
//
// All but those of Process are JumpWay's own connections, which a running capture leaves alone.
type ProbeVia struct {
	Rule string `json:"rule,omitempty"`
	Node string `json:"node,omitempty"`
	// Process has the probe go out as the traffic of another process does, a browser for one: its HTTP requests through
	// the system proxy while JumpWay sets it, everything else on plain sockets, and names by the system's resolver. The
	// TUN or the TPROXY entry captures it while it runs, and counts it; with none of them on it leaves directly.
	Process bool `json:"process,omitempty"`
}

// String names the way, as the logs and the errors do.
func (v ProbeVia) String() string {
	switch {
	case v.Rule != "":
		return "rule " + v.Rule
	case v.Node != "":
		return "node " + v.Node
	case v.Process:
		return "another process"
	}
	return "direct"
}

// ProbeVias are the ways a probe can go out through, by the config the last reload applied, in its order.
type ProbeVias struct {
	// Rules are the proxy rules, enabled or not; the port forwards, whose way leads to one target, are left out.
	Rules []string `json:"rules"`
	// Nodes are the nodes, those loaded from the OpenSSH client config included.
	Nodes []string `json:"nodes"`
}

// Prober dials the probes of the diagnostics, the latency and leak tests of the web UI, through the ways of the
// rules and the nodes.
type Prober interface {
	// ProbeVias tells the ways a probe can go out through.
	ProbeVias() ProbeVias
	// ProbeTransport is a transport whose connections go out the way via says, built for ctx: its chain is dropped
	// once ctx ends. It keeps no connection alive, so that every request measures a connection of its own.
	ProbeTransport(ctx context.Context, via ProbeVia) (http.RoundTripper, error)
	// ProbePacket is a UDP socket whose datagrams go out the way via says, as a UDP session of a client of the rule
	// would, built for ctx: its chain is dropped once ctx ends. The caller closes it.
	ProbePacket(ctx context.Context, via ProbeVia) (net.PacketConn, error)
}
