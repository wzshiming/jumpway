package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	bridgeconfig "github.com/wzshiming/bridge/config"
)

type Config struct {
	WebUI      Address    `yaml:"web_ui" json:"web_ui"`
	Rules      []Rule     `yaml:"rules" json:"rules"`
	NoProxy    NoProxy    `yaml:"no_proxy" json:"no_proxy"`
	IPLocation IPLocation `yaml:"ip_location,omitempty" json:"ip_location"`
	// UDP is how the TUN and TPROXY entries carry the UDP they capture, whichever rule carries them, and, once its
	// mode is set, how every rule's SOCKS5 listener carries the UDP of its associations.
	UDP UDP `yaml:"udp,omitempty" json:"udp,omitempty,omitzero"`
	// DNS is how the TUN and TPROXY entries serve the DNS queries they capture, whichever rule carries them.
	DNS DNS `yaml:"dns,omitempty" json:"dns,omitempty,omitzero"`
	// IP is the IP families the traffic of the TUN and TPROXY entries uses, whichever rule carries them.
	IP IP `yaml:"ip,omitempty" json:"ip,omitempty,omitzero"`
	// TUN is the device the TUN entry opens and what it captures.
	TUN TUN `yaml:"tun,omitempty" json:"tun,omitempty,omitzero"`
	// TPROXY is the packet filter capture the TPROXY entry installs.
	TPROXY TPROXY `yaml:"tproxy,omitempty" json:"tproxy,omitempty,omitzero"`
	// Capture is the entry, TUN or TPROXY, that captures this machine's traffic, and the rule that carries it; absent, neither does.
	Capture Capture `yaml:"capture,omitempty" json:"capture,omitempty,omitzero"`
	// Tray tells whether JumpWay shows its tray; absent, it does. With false it runs headless: the rules, the capture
	// and the web UI alone. It takes effect at the next start. The system service of Linux and Windows, with no desktop, runs headless whatever it is.
	Tray *bool `yaml:"tray,omitempty" json:"tray,omitempty"`
}

// ShowTray tells whether JumpWay shows its tray, see Tray.
func (c *Config) ShowTray() bool { return c.Tray == nil || *c.Tray }

// Address is a local TCP listen address; an empty Host means 127.0.0.1.
type Address struct {
	Host string `yaml:"host" json:"host"`
	Port uint32 `yaml:"port" json:"port"`
}

func (a Address) String() string {
	if a.Host == "" {
		a.Host = "127.0.0.1"
	}
	return net.JoinHostPort(a.Host, fmt.Sprint(a.Port))
}

// Rule is one entry: where connections come in and where they go out.
type Rule struct {
	Name     string  `yaml:"name" json:"name"`
	Disabled bool    `yaml:"disabled,omitempty" json:"disabled,omitempty"`
	Listen   Listen  `yaml:"listen,omitempty" json:"listen"`
	Forward  Forward `yaml:"forward,omitempty" json:"forward"`
}

// Listen is the entry: Host:Port is bound by the first hop of Way, or by this machine when Way is empty; Virtual names an in-process channel instead.
type Listen struct {
	Host      string              `yaml:"host,omitempty" json:"host"`
	Port      uint32              `yaml:"port" json:"port"`
	Virtual   string              `yaml:"virtual,omitempty" json:"virtual,omitempty"`
	Way       []bridgeconfig.Node `yaml:"way,omitempty" json:"way,omitempty"`
	Username  string              `yaml:"username,omitempty" json:"username,omitempty"`
	Password  string              `yaml:"password,omitempty" json:"password,omitempty"`
	Cipher    string              `yaml:"cipher,omitempty" json:"cipher,omitempty"`
	Protocols []Protocol          `yaml:"protocols,omitempty" json:"protocols,omitempty"`
}

// Protocol is one proxy scheme served on the entry; empty credentials inherit the shared Listen ones.
type Protocol struct {
	Type     string `yaml:"type" json:"type"`
	Username string `yaml:"username,omitempty" json:"username,omitempty"`
	Password string `yaml:"password,omitempty" json:"password,omitempty"`
	Cipher   string `yaml:"cipher,omitempty" json:"cipher,omitempty"`
}

const (
	ProtocolHTTP        = "http"
	ProtocolSOCKS5      = "socks5"
	ProtocolSOCKS4      = "socks4"
	ProtocolSSH         = "ssh"
	ProtocolShadowsocks = "ss"
)

// DefaultProtocols is served when Protocols is empty, plus Shadowsocks when Cipher is set.
var DefaultProtocols = []string{ProtocolHTTP, ProtocolSOCKS5, ProtocolSOCKS4, ProtocolSSH}

func (l Listen) Address() string {
	if l.Virtual != "" {
		return VirtualScheme + l.Virtual
	}
	return (Address{Host: l.Host, Port: l.Port}).String()
}

func (l Listen) Remote() bool {
	return len(l.Way) > 0
}

// Schemes is the served protocol list with shared credentials filled in; the receiver's slices are left untouched.
func (l Listen) Schemes() []Protocol {
	protocols := l.Protocols
	if len(protocols) == 0 {
		protocols = make([]Protocol, 0, len(DefaultProtocols)+1)
		for _, typ := range DefaultProtocols {
			protocols = append(protocols, Protocol{Type: typ})
		}
		if l.Cipher != "" {
			protocols = append(protocols, Protocol{Type: ProtocolShadowsocks})
		}
	}
	schemes := make([]Protocol, len(protocols))
	for index, protocol := range protocols {
		if protocol.Username == "" {
			protocol.Username = l.Username
		}
		if protocol.Password == "" {
			protocol.Password = l.Password
		}
		if protocol.Type == ProtocolShadowsocks && protocol.Cipher == "" {
			protocol.Cipher = l.Cipher
		}
		schemes[index] = protocol
	}
	return schemes
}

// User is the proxy URL userinfo: cipher:password for ss, username only for socks4, nil when unauthenticated.
func (p Protocol) User() *url.Userinfo {
	switch {
	case p.Type == ProtocolShadowsocks:
		if p.Cipher == "" {
			return nil
		}
		return url.UserPassword(p.Cipher, p.Password)
	case p.Username == "":
		return nil
	case p.Password == "" || p.Type == ProtocolSOCKS4:
		return url.User(p.Username)
	}
	return url.UserPassword(p.Username, p.Password)
}

// Forward is the exit: connections are dialed through Way (empty = from this machine) to Host:Port, to the in-process channel Virtual, or to the proxy client's own target when both are empty.
type Forward struct {
	Host    string              `yaml:"host,omitempty" json:"host,omitempty"`
	Port    uint32              `yaml:"port,omitempty" json:"port,omitempty"`
	Virtual string              `yaml:"virtual,omitempty" json:"virtual,omitempty"`
	Way     []bridgeconfig.Node `yaml:"way,omitempty" json:"way,omitempty"`
}

// UDP is how UDP is carried through a rule's way; every empty field means the default behaviour.
type UDP struct {
	// Mode is where UDP goes: proxy (through Way, the default), direct (from this machine) or block.
	Mode string `yaml:"mode,omitempty" json:"mode,omitempty"`
	// NAT is full-cone (one socket per client session) or symmetric (one connection per destination); empty picks automatically.
	NAT string `yaml:"nat,omitempty" json:"nat,omitempty"`
	// Idle is the seconds without datagrams after which a session or destination connection ends; 0 means 60.
	Idle uint32 `yaml:"idle,omitempty" json:"idle,omitempty"`
}

const (
	UDPModeProxy  = "proxy"
	UDPModeDirect = "direct"
	UDPModeBlock  = "block"

	NATFullCone  = "full-cone"
	NATSymmetric = "symmetric"
)

// DNS is how the TUN and TPROXY entries serve UDP port 53; every empty field means the default behaviour.
type DNS struct {
	// Mode is tcp (relayed as DNS over TCP through the way of the rule that carries the entry, the default) or udp (handled like any other UDP port).
	Mode string `yaml:"mode,omitempty" json:"mode,omitempty"`
	// Servers, in tcp mode, are the DNS servers every query is sent to instead of the addressed server, each host:port or
	// tcp://host[:port] for DNS over TCP, port 53 by default, or tls://host[:port][?sni=name] for DNS over TLS, port 853
	// by default, its certificate verified for the sni name or else the host: a query goes to the first and on to the
	// next when one cannot be reached, does not answer in time or answers SERVFAIL, and a server that failed is asked
	// after the others for 30 seconds.
	Servers []string `yaml:"servers,omitempty" json:"servers,omitempty"`
	// Server is the one server of the configurations before Servers, the same as Servers holding it alone; it is not set with Servers.
	Server string `yaml:"server,omitempty" json:"server,omitempty"`
	// Idle, in tcp mode, is the seconds without queries or replies after which a DNS session ends; 0 means 10.
	Idle uint32 `yaml:"idle,omitempty" json:"idle,omitempty"`
}

// Upstreams are the servers of dns, those of Servers or else Server.
func (dns DNS) Upstreams() []string {
	if len(dns.Servers) == 0 && dns.Server != "" {
		return []string{dns.Server}
	}
	return dns.Servers
}

// DNSServer is a server of DNS.Servers, which is written host:port or tcp://host[:port] for DNS over TCP, port 53 by
// default, or tls://host[:port][?sni=name] for DNS over TLS, port 853 by default; an IPv6 host is in brackets.
type DNSServer struct {
	// Address is the host:port dialled.
	Address string
	// TLS asks the server over TLS rather than over plain TCP.
	TLS bool
	// ServerName, with TLS, is the name the certificate of the server is verified for and sent as SNI; empty means the host of Address.
	ServerName string
}

// DNS server schemes and their default ports.
const (
	DNSSchemeTCP = "tcp"
	DNSSchemeTLS = "tls"

	DefaultDNSPort    = "53"
	DefaultDNSTLSPort = "853"
)

// ParseDNSServer parses a server of DNS.Servers.
func ParseDNSServer(server string) (DNSServer, error) {
	if strings.TrimSpace(server) != server {
		return DNSServer{}, fmt.Errorf("must not start or end with whitespace")
	}
	scheme, rest, found := strings.Cut(server, "://")
	if !found {
		address, err := dnsAddress(server, "")
		return DNSServer{Address: address}, err
	}
	var parsed DNSServer
	var port string
	switch scheme {
	case DNSSchemeTCP:
		port = DefaultDNSPort
	case DNSSchemeTLS:
		parsed.TLS, port = true, DefaultDNSTLSPort
	default:
		return DNSServer{}, fmt.Errorf("scheme %q is unknown, use %s:// or %s://", scheme, DNSSchemeTCP, DNSSchemeTLS)
	}
	hostPort, query, _ := strings.Cut(rest, "?")
	if strings.ContainsAny(hostPort, "/@#") {
		return DNSServer{}, fmt.Errorf("must be %s://host[:port]", scheme)
	}
	address, err := dnsAddress(hostPort, port)
	if err != nil {
		return DNSServer{}, err
	}
	parsed.Address = address
	if query == "" {
		return parsed, nil
	}
	values, err := url.ParseQuery(query)
	if err != nil {
		return DNSServer{}, fmt.Errorf("has an invalid query: %w", err)
	}
	for key, value := range values {
		if key != "sni" || !parsed.TLS {
			return DNSServer{}, fmt.Errorf("has an unknown parameter %q", key)
		}
		if len(value) != 1 || value[0] == "" || strings.TrimSpace(value[0]) != value[0] {
			return DNSServer{}, fmt.Errorf("must give sni one name")
		}
		parsed.ServerName = value[0]
	}
	return parsed, nil
}

// dnsAddress is the host:port of hostPort, which may leave the port out when defaultPort is set.
func dnsAddress(hostPort, defaultPort string) (string, error) {
	form := "host:port"
	if defaultPort != "" {
		form = "host or host:port"
	}
	host, port, err := net.SplitHostPort(hostPort)
	if err != nil && defaultPort != "" && !strings.HasSuffix(hostPort, ":") {
		// A host alone, an IPv6 one in brackets.
		host, port, err = hostPort, defaultPort, nil
		if inner, bracketed := strings.CutPrefix(hostPort, "["); bracketed {
			var closed bool
			if host, closed = strings.CutSuffix(inner, "]"); !closed || !strings.Contains(host, ":") {
				err = errors.New(form)
			}
		} else if strings.ContainsAny(host, ":[]") {
			err = errors.New(form)
		}
	}
	if err != nil || host == "" {
		return "", fmt.Errorf("must be %s", form)
	}
	if number, err := strconv.ParseUint(port, 10, 16); err != nil || number == 0 {
		return "", fmt.Errorf("port must be a number from 1 to 65535")
	}
	return net.JoinHostPort(host, port), nil
}

// IP is the IP families the TUN and TPROXY entries use, as when the way or the network has no IPv6; at most one is disabled.
type IP struct {
	// DisableIPv4 keeps IPv4 out, so that clients connect over IPv6 alone: the DNS replies, in either dns mode, come
	// without IPv4 addresses (A queries get no records, A records and ipv4hint leave other replies), and the captured
	// connections and datagrams to IPv4 addresses, but those to port 53, are refused at once.
	DisableIPv4 bool `yaml:"disable_ipv4,omitempty" json:"disable_ipv4,omitempty"`
	// DisableIPv6 keeps IPv6 out, so that clients connect over IPv4 alone: the DNS replies, in either dns mode, come
	// without IPv6 addresses (AAAA queries get no records, AAAA records and ipv6hint leave other replies), and the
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
}

// TUN stacks.
const (
	TUNStackGVisor = "gvisor"
	TUNStackMixed  = "mixed"
)

// OverlayNetworks are the shared address space 100.64.0.0/10 and the IPv6 block of Tailscale, fd7a:115c:a1e0::/48, where Tailscale
// and other overlay networks put their hosts: their own interfaces route them, and JumpWay's own connections to such a host, a hop
// or the DNS server 100.100.100.100, leave through those interfaces rather than the default one.
var OverlayNetworks = []string{"100.64.0.0/10", "fd7a:115c:a1e0::/48"}

// DefaultTUNRules let the overlay networks and no_proxy through, which keeps them out of the routes of the TUN, and capture
// every other TCP connection and UDP flow: the TUN routes every destination a route reaches but those, and captures all it routes.
var DefaultTUNRules = []string{
	"pass->" + strings.Join(OverlayNetworks, ",") + ",@" + NoProxySet,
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

// DefaultTPROXYRules capture the DNS queries to every server, over UDP and TCP, then let the reserved blocks, the machine itself, no_proxy
// and the UDP the machine needs on its local network or Tailscale its WireGuard tunnels through, and capture every other
// TCP connection and UDP datagram.
var DefaultTPROXYRules = []string{
	"udp->53",
	"tcp->53",
	"pass->@reserved,@local,@" + NoProxySet,
	"pass:udp->67..68,137..138,1900,5353,41641",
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

const (
	DNSModeTCP = "tcp"
	DNSModeUDP = "udp"
)

// IsProxy reports whether the rule serves proxy protocols instead of forwarding to a fixed target.
func (f Forward) IsProxy() bool { return f.Port == 0 && f.Virtual == "" }

// Target is the fixed destination, empty in proxy mode; an empty Host means 127.0.0.1 on the exit node.
func (f Forward) Target() string {
	if f.Virtual != "" {
		return VirtualScheme + f.Virtual
	}
	if f.IsProxy() {
		return ""
	}
	return (Address{Host: f.Host, Port: f.Port}).String()
}

// VirtualScheme prefixes the display form of an in-process channel endpoint.
const VirtualScheme = "virtual://"

type NoProxy struct {
	List     []string `yaml:"list" json:"list"`
	FromEnv  []string `yaml:"from_env" json:"from_env"`
	FromFile []string `yaml:"from_file" json:"from_file"`
}

// The seconds an absent or 0 idle stands for.
const (
	DefaultUDPIdle = 60
	DefaultDNSIdle = 10
)
