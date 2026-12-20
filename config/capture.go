package config

import (
	"net/netip"
	"slices"

	"github.com/wzshiming/jumpway/plugin"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/netflow/rule"
)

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
	// MTU is the device's MTU, 1280 to 65535; 0 means 9000, see DefaultTUNMTU.
	MTU uint32 `yaml:"mtu,omitempty" json:"mtu,omitempty"`
	// Rules decide, in their order, what the TUN captures, in the syntax of the TPROXY rules: the first rule that matches decides
	// whether a flow is captured, let through or refused, and the flows no rule matches are let through. Empty means DefaultTUNRules.
	Rules []string `yaml:"rules,omitempty" json:"rules,omitempty"`
	// Sets name sets of IPs and CIDRs the Rules match by name.
	Sets map[string][]string `yaml:"sets,omitempty" json:"sets,omitempty"`
	// StrictRoutes, on Linux, takes the routes of the rules even where a route of the main table narrower than a default, such as a LAN's or a VPN's, would keep them.
	StrictRoutes bool `yaml:"strict_routes,omitempty" json:"strict_routes,omitempty"`
	// Stack chooses what terminates the captured flows: gvisor, a gVisor netstack for TCP, UDP and ICMP, or mixed, the
	// system's TCP, through a listener on the TUN's address, with UDP and ICMP in gVisor; mixed needs
	// an address with a peer; empty means gvisor, see DefaultTUNStack.
	Stack string `yaml:"stack,omitempty" json:"stack,omitempty"`
	// DNS names the DNS of dns.groups the TUN answers the queries it captures by, whose servers, way, idle and hosts it
	// takes; empty means the default DNS, see CaptureDNS. A DNS of no rule and not direct goes through the way of the
	// rule that carries the TUN.
	DNS string `yaml:"dns,omitempty" json:"dns,omitempty"`
}

// TUN stacks.
const (
	TUNStackGVisor = "gvisor"
	TUNStackMixed  = "mixed"
)

// DefaultTUNStack is the stack of an empty TUN.Stack: gvisor, which moved TCP faster than mixed on Windows and macOS, and
// about as fast on Linux, in the Benchmarks workflow, and serves a TUN whatever its addresses.
const DefaultTUNStack = TUNStackGVisor

// DefaultTUNMTU is the MTU of a zero TUN.MTU. The packets of the TUN never leave this machine, so a large one costs the
// network nothing, and each of them carries more: TCP is several times as fast as with 1500 on Windows and macOS.
const DefaultTUNMTU = 9000

// DefaultTUNRules let the blocks the IANA reserves, the machine itself and no_proxy through, which keeps them out of the routes of the
// TUN, and capture every other TCP connection and UDP flow: the TUN routes every destination a route reaches but those, and captures
// all it routes. The machine's own addresses take no route of the TUN in any case; @local is there so that both entries let the same
// destinations through with the same rule, and a public address of the machine, which no reserved block holds, stays out of either.
// Unlike DefaultTPROXYRules they capture no DNS query to a server they let through, such as a router on the LAN: a rule of port 53
// before the pass may match any destination, so the TUN would route every one, the reserved blocks among them. The
// TPROXY entry beside the TUN catches them, as the preset auto runs it.
// The reserved blocks hold, besides the private networks, the shared address space 100.64.0.0/10 and fc00::/7, where Tailscale and
// other overlay networks put their hosts: their own interfaces route them, and JumpWay's own connections to such a host, a hop or
// the DNS server 100.100.100.100, leave through those interfaces rather than the default one. TPROXY lets the same traffic through.
// The defaults of the TUN put the rule of the fake addresses and those of the enabled plugins before them, see TUNDefaultRules.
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
	// DNS names the DNS the TPROXY entry answers the queries it captures by, as TUN.DNS does for the TUN.
	DNS string `yaml:"dns,omitempty" json:"dns,omitempty"`
}

// Capture is the transparent proxy, which captures this machine's traffic through the TUN entry, the TPROXY entry or
// both, and the rule that carries it: one switch, Rule, and Mode, which entries run. What each entry captures is its
// rules, tun.rules and tproxy.rules, as they are written; an entry without rules of its own takes the default rules of
// Mode, see TUNDefaultRules and TPROXYDefaultRules. A rule that is missing, disabled, remote or virtual carries none:
// the transparent proxy stays off until the rule can carry it again or another is selected.
type Capture struct {
	// Mode is the preset of the entries that run, one of CapturePresetNames: tun, the TUN alone; tproxy, the TPROXY
	// entry alone; auto, both, each with default rules that take what it does best. Empty is tun.
	Mode string `yaml:"mode,omitempty" json:"mode,omitempty"`
	// Rule names the rule that carries the transparent proxy; empty turns it off, keeping Mode.
	Rule string `yaml:"rule,omitempty" json:"rule,omitempty"`
}

// The capture entries and the presets of Capture.Mode.
const (
	CaptureTUN    = "tun"
	CaptureTPROXY = "tproxy"
	// CaptureAuto runs both entries: the TUN takes all that the system routes into it, and the TPROXY entry what never
	// reaches the TUN, the traffic of sockets bound to another interface and the DNS queries to a server on the LAN or
	// the machine itself.
	CaptureAuto = "auto"
)

// CapturePresetNames are the presets of Capture.Mode in the order they are offered.
var CapturePresetNames = []string{CaptureTUN, CaptureTPROXY, CaptureAuto}

// Entries are the entries that run, tproxy before tun, the order they start in.
func (c Capture) Entries() []string {
	switch c.Mode {
	case CaptureTPROXY:
		return []string{CaptureTPROXY}
	case CaptureAuto:
		return []string{CaptureTPROXY, CaptureTUN}
	}
	return []string{CaptureTUN}
}

// Uses reports whether entry runs.
func (c Capture) Uses(entry string) bool {
	for _, e := range c.Entries() {
		if e == entry {
			return true
		}
	}
	return false
}

// Shared reports whether both entries run.
func (c Capture) Shared() bool { return len(c.Entries()) == 2 }

// TUNRoutesSet is the set of the TPROXY entry that holds the routes of the TUN while both entries run, which the
// helper of the TPROXY entry keeps its own sockets off of; no rule names it.
const TUNRoutesSet = "tun_routes"

// NoProxySet is the set of the TUN and TPROXY rules that holds the IP and CIDR entries of no_proxy.
const NoProxySet = "no_proxy"

// FakeIPSet is the set of the TUN and TPROXY rules that holds the ranges of the fake addresses, see FakeIP: none while
// fake IP is off, when a rule that names it alone matches nothing and is left out.
const FakeIPSet = "fake_ip"

// TUNAddressesSet is the set of the TUN and TPROXY rules that holds the TUN's own addresses, those of tun.addresses or
// DefaultTUNAddresses, whether the TUN runs or not. What the system routes into the TUN leaves from one of them, unless
// its socket is bound to another; a socket bound to an interface, as WebRTC binds one to each, leaves through that
// interface past the routes of the TUN. Beside the TUN, the TPROXY entry lets through only what comes from these
// addresses of the share of the TUN, AutoTUNShareRule, and captures the rest wherever it leaves.
const TUNAddressesSet = "tun_addresses"

// TUNAddressHosts are the TUN's own addresses of addresses, those of tun.addresses, as host prefixes, the set
// TUNAddressesSet; DefaultTUNAddresses when addresses holds none.
func TUNAddressHosts(addresses []string) []netip.Prefix {
	var hosts []netip.Prefix
	for _, text := range addresses {
		if p, err := netip.ParsePrefix(text); err == nil {
			hosts = append(hosts, netip.PrefixFrom(p.Addr(), p.Addr().BitLen()))
		}
	}
	if len(hosts) == 0 && len(addresses) == 0 {
		return TUNAddressHosts(DefaultTUNAddresses)
	}
	return hosts
}

// DefaultTPROXYRules capture the DNS queries to every server, over UDP and TCP, then let the reserved blocks, the machine itself
// and no_proxy through with the rule of DefaultTUNRules, and capture every other TCP connection and UDP datagram. The UDP a machine needs
// on its local network, DHCP, NetBIOS, SSDP and mDNS, goes to broadcast, multicast or LAN addresses, all of them reserved, and a
// captured session of a VPN tunnel, such as Tailscale's WireGuard, leaves from this machine out of the capture while a plugin,
// such as tailscale, tells it apart (see tunproxy.Options.Tunnel). The defaults of the TPROXY entry put the rule of the fake
// addresses and those of the enabled plugins before them, see TPROXYDefaultRules.
var DefaultTPROXYRules = []string{
	"udp->53",
	"tcp->53",
	"pass->@reserved,@local,@" + NoProxySet,
	"tcp",
	"udp",
}

// AutoTUNShareRule is the first rule of the TPROXY entry under the preset auto: the traffic from the TUN's addresses,
// which is what the system routes into the TUN, DNS queries and the fake addresses included, is left to the TUN, which
// carries TCP and UDP faster than the relay of the TPROXY entry; that of a socket bound elsewhere, which leaves past the
// TUN, and the DNS queries the system does not route into the TUN, such as those to a router on the LAN or to this
// machine, come from another address and are captured here. It is one rule for both IP families and every system: macOS
// takes no answer of the TPROXY relay to a TUN's IPv6 address, which comes through lo0, so the UDP of these addresses
// must reach the TUN rather than the relay.
const AutoTUNShareRule = "pass<-@" + TUNAddressesSet

// DefaultAutoTPROXYRules are the rules of the TPROXY entry under the preset auto: AutoTUNShareRule, then
// DefaultTPROXYRules.
var DefaultAutoTPROXYRules = slices.Concat([]string{AutoTUNShareRule}, DefaultTPROXYRules)

// FamilyRejectRules are the rules that refuse the traffic of the families ip disables, "reject->::/0" for IPv6 and
// "reject->0.0.0.0/0" for IPv4: the packet filter refuses a connection at its first packet, so that a client falls
// back to the other family at once, instead of connecting to the relay of the TPROXY entry, which only then refuses it.
// A datagram is dropped, as the relay would.
//
// They reject the public addresses of the family, @public_ipv4 or @public_ipv6, not all of it: the rules before them let
// some of the reserved blocks through that the packet filter does not match, as 192.0.2.0/24 or ::1/128, which tproxy
// leaves to the relay, and a reject of the whole family after them would be left to the relay as well, see
// PublicIPv4Set. The reserved blocks of a disabled family are let through, as they were.
func FamilyRejectRules(ip IP) []string {
	var rules []string
	if ip.DisableIPv4 {
		rules = append(rules, "reject->@"+PublicIPv4Set)
	}
	if ip.DisableIPv6 {
		rules = append(rules, "reject->@"+PublicIPv6Set)
	}
	return rules
}

// PublicIPv4Set and PublicIPv6Set are the sets of the TUN and TPROXY rules that hold the public addresses of a family,
// all of it but the blocks reserved by the IANA, @reserved, see PublicPrefixes.
const (
	PublicIPv4Set = "public_ipv4"
	PublicIPv6Set = "public_ipv6"
)

// PublicPrefixes returns the networks of the set PublicIPv6Set when is6, PublicIPv4Set otherwise: the blocks reserved
// by the IANA taken out of the whole of IPv4, or of 2000::/3, the global unicast addresses of IPv6, which the Internet
// routes. The rest of IPv6 is unassigned or reserved, and splitting ::/0 around its narrow reserved blocks, as ::1/128,
// would take hundreds of networks.
func PublicPrefixes(is6 bool) []netip.Prefix {
	all := netip.MustParsePrefix("0.0.0.0/0")
	if is6 {
		all = netip.MustParsePrefix("2000::/3")
	}
	var reserved []netip.Prefix
	for _, p := range rule.ReservedPrefixes() {
		if p.Addr().Is6() == is6 {
			reserved = append(reserved, p)
		}
	}
	return netset.PrefixesOf(all).Difference(netset.PrefixesOf(reserved...)).Prefixes()
}

// PublicSets are the sets PublicIPv4Set and PublicIPv6Set with their networks.
func PublicSets() map[string][]netip.Prefix {
	return map[string][]netip.Prefix{PublicIPv4Set: PublicPrefixes(false), PublicIPv6Set: PublicPrefixes(true)}
}

// TPROXYBaseRules are DefaultTPROXYRules with FamilyRejectRules after the rules that capture the DNS queries and let
// the reserved blocks, the machine itself and no_proxy through, which a disabled family keeps, and before the rules
// that capture the rest.
func TPROXYBaseRules(ip IP) []string {
	const kept = 3
	return slices.Concat(DefaultTPROXYRules[:kept], FamilyRejectRules(ip), DefaultTPROXYRules[kept:])
}

// FakeIPRule is the rule of the defaults that captures the connections and datagrams to the fake addresses: the entry
// that captures them decides the flows by their domain.
const FakeIPRule = "->@" + FakeIPSet

// TUNDefaultRules are the rules of a TUN without rules of its own: FakeIPRule, the rules of plugins, then
// DefaultTUNRules. mode is that of Capture, which changes nothing for the TUN.
func TUNDefaultRules(mode string, plugins []plugin.Plugin) []string {
	return slices.Concat([]string{FakeIPRule}, plugin.TUNRules(plugins), DefaultTUNRules)
}

// TPROXYDefaultRules are the rules of a TPROXY capture without rules of its own: FakeIPRule, the rules of plugins, then
// DefaultTPROXYRules with the rejects of the families ip disables, see TPROXYBaseRules, all after AutoTUNShareRule under
// the preset auto.
func TPROXYDefaultRules(mode string, ip IP, plugins []plugin.Plugin) []string {
	rules := slices.Concat([]string{FakeIPRule}, plugin.TPROXYRules(plugins), TPROXYBaseRules(ip))
	if mode == CaptureAuto {
		return slices.Concat([]string{AutoTUNShareRule}, rules)
	}
	return rules
}

// TPROXY backends.
const (
	TPROXYBackendPF        = "pf"
	TPROXYBackendIPTables  = "iptables"
	TPROXYBackendNFTables  = "nftables"
	TPROXYBackendWinDivert = "windivert"
)
