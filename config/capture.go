package config

// IP is the IP families the TUN and TPROXY entries use, as when the way or the network has no IPv6; at most one is disabled.
type IP struct {
	// DisableIPv4 keeps IPv4 out, so that clients connect over IPv6 alone: the DNS replies come without IPv4
	// addresses (A queries get no records, A records and ipv4hint leave other replies), and the captured
	// connections and datagrams to IPv4 addresses, but those to port 53, are refused at once.
	DisableIPv4 bool `yaml:"disable_ipv4,omitempty" json:"disable_ipv4,omitempty"`
	// DisableIPv6 keeps IPv6 out, so that clients connect over IPv4 alone: the DNS replies come without IPv6
	// addresses (AAAA queries get no records, AAAA records and ipv6hint leave other replies), and the
	// captured connections and datagrams to IPv6 addresses, but those to port 53, are refused at once.
	DisableIPv6 bool `yaml:"disable_ipv6,omitempty" json:"disable_ipv6,omitempty"`
}

// TUN is the device of the TUN entry and what it captures; every empty field keeps its default.
// The rules decide what the TUN captures: the TUN takes the routes of the destinations a rule may capture or reject, less those a
// rule before it lets through whatever the traffic to them is, as "pass->@reserved" does, of the families of Addresses; the rules
// then decide in JumpWay each flow the routes take, by what else they match: its network, ports, sources, protocol and domain.
type TUN struct {
	// Name names the interface: jumpway0 and up on Linux, the JumpWay adapter on Windows, by default; macOS ignores it and picks a utunN.
	Name string `yaml:"name,omitempty" json:"name,omitempty"`
	// Addresses are the device's own addresses with their subnets, at most one per family; empty means 198.18.0.1/30 and fd00:6a77:7761::1/64.
	Addresses []string `yaml:"addresses,omitempty" json:"addresses,omitempty"`
	// MTU is the device's MTU, 1280 to 65535; 0 means 1500.
	MTU uint32 `yaml:"mtu,omitempty" json:"mtu,omitempty"`
	// Rules decide, in their order, what the TUN captures, in the syntax of the TPROXY rules: the first rule that matches decides
	// whether a flow is captured, let through or refused, and the flows no rule matches are let through. Empty means DefaultTUNRules.
	Rules []string `yaml:"rules,omitempty" json:"rules,omitempty"`
	// Sets name sets of IPs and CIDRs the Rules match by name.
	Sets map[string][]string `yaml:"sets,omitempty" json:"sets,omitempty"`
	// StrictRoutes, on Linux, takes the routes of the rules even where a route of the main table narrower than a default, such as a LAN's or a VPN's, would keep them.
	StrictRoutes bool `yaml:"strict_routes,omitempty" json:"strict_routes,omitempty"`
	// Stack chooses what terminates the captured flows: gvisor, a gVisor netstack for TCP, UDP and ICMP, or mixed, the
	// system's TCP, through a listener on the TUN's address, with UDP and ICMP in gVisor; empty means gvisor.
	Stack string `yaml:"stack,omitempty" json:"stack,omitempty"`
	// Fuse keeps the traffic the TUN would capture from leaving this machine directly while the TUN is on but not
	// up: before it first comes up, while a change of the config restarts it, and after it fails until it is back. The
	// packet filter of the TPROXY entry then refuses what the Rules would capture, lets through what they let through,
	// and lets JumpWay's own connections out. The block goes once the TUN is up, when it or its rule is turned off, and
	// when JumpWay quits. It needs the packet filter of the TPROXY entry, and does nothing where there is none.
	Fuse bool `yaml:"fuse,omitempty" json:"fuse,omitempty"`
}

// TUN stacks.
const (
	TUNStackGVisor = "gvisor"
	TUNStackMixed  = "mixed"
)

// DefaultTUNRules let the blocks the IANA reserves, the machine itself and no_proxy through, which keeps them out of the routes of the
// TUN, and capture every other TCP connection and UDP flow: the TUN routes every destination a route reaches but those, and captures
// all it routes. The machine's own addresses take no route of the TUN in any case; @local is there so that both entries let the same
// destinations through with the same rule, and a public address of the machine, which no reserved block holds, stays out of either.
// Unlike DefaultTPROXYRules they capture no DNS query to a server they let through, such as a router on the LAN: a rule of port 53
// before the pass may match any destination, so the TUN would route every one, the reserved blocks among them.
// The reserved blocks hold, besides the private networks, the shared address space 100.64.0.0/10 and fc00::/7, where Tailscale and
// other overlay networks put their hosts: their own interfaces route them, and JumpWay's own connections to such a host, a hop or
// the DNS server 100.100.100.100, leave through those interfaces rather than the default one. TPROXY lets the same traffic through.
// The rules of the enabled plugins come before them, such as that of the plugin tailscale, which lets its overlay networks
// through whatever the rules of the TUN, see WithPlugins.
var DefaultTUNRules = []string{
	"pass->@reserved,@local,@" + NoProxySet,
	"tcp",
	"udp",
}

// TPROXY is the packet filter capture of the TPROXY entry; every empty field keeps its default.
type TPROXY struct {
	// Backend is pf (macOS), iptables or nftables (Linux) or windivert (Windows); empty is the platform's.
	Backend string `yaml:"backend,omitempty" json:"backend,omitempty"`
	// Rules decide, in their order, what traffic is captured, in the rule syntax of github.com/wzshiming/tproxy:
	// [NAME=][pass:|capture:|reject:][tcp|udp|PROTOCOL][->DESTS][<-SOURCES], DESTS being IPs, CIDRs, domains and ports, and
	// sets after "@": those of Sets, @reserved, @local and @no_proxy, the set of the IP and CIDR entries of no_proxy.
	// The first rule that matches decides; traffic no rule matches is let through. Empty means DefaultTPROXYRules.
	Rules []string `yaml:"rules,omitempty" json:"rules,omitempty"`
	// Sets name sets of IPs and CIDRs the Rules match by name.
	Sets map[string][]string `yaml:"sets,omitempty" json:"sets,omitempty"`
	// Fuse keeps the traffic the TPROXY entry would capture from leaving this machine directly while the entry is
	// on but not up: before it first comes up, while a change of the config restarts it, and after it fails until it is
	// back. The packet filter then refuses what the Rules would capture, lets through what they let through, and lets
	// JumpWay's own connections out. The block goes once the entry is up, when it or its rule is turned off, and when
	// JumpWay quits.
	Fuse bool `yaml:"fuse,omitempty" json:"fuse,omitempty"`
}

// Capture selects the capture entry and the rule that carries it. A rule that is missing, disabled, remote or virtual
// carries none: the entry stays off until the rule can carry it again or another is selected.
type Capture struct {
	// Mode is tun or tproxy; empty turns both entries off.
	Mode string `yaml:"mode,omitempty" json:"mode,omitempty"`
	// Rule names the rule that carries the entry; it is set exactly when Mode is.
	Rule string `yaml:"rule,omitempty" json:"rule,omitempty"`
}

// Capture modes.
const (
	CaptureTUN    = "tun"
	CaptureTPROXY = "tproxy"
)

// NoProxySet is the set of the TUN and TPROXY rules that holds the IP and CIDR entries of no_proxy.
const NoProxySet = "no_proxy"

// DefaultTPROXYRules capture the DNS queries to every server, over UDP and TCP, then let the reserved blocks, the machine itself
// and no_proxy through with the rule of DefaultTUNRules, and capture every other TCP connection and UDP datagram. The UDP a machine needs
// on its local network, DHCP, NetBIOS, SSDP and mDNS, goes to broadcast, multicast or LAN addresses, all of them reserved, and a
// captured session of a VPN tunnel, such as Tailscale's WireGuard, leaves from this machine out of the capture while a plugin,
// such as tailscale, tells it apart (see tunproxy.Options.Tunnel). The rules of the enabled plugins come before them, see WithPlugins.
var DefaultTPROXYRules = []string{
	"udp->53",
	"tcp->53",
	"pass->@reserved,@local,@" + NoProxySet,
	"tcp",
	"udp",
}

// TPROXY backends.
const (
	TPROXYBackendPF        = "pf"
	TPROXYBackendIPTables  = "iptables"
	TPROXYBackendNFTables  = "nftables"
	TPROXYBackendWinDivert = "windivert"
)
