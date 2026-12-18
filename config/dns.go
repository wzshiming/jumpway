package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// DNS is the DNS of JumpWay: Groups, each a DNS of its own by name, one of which may be the default. The TUN and TPROXY
// entries answer the DNS queries they capture, over UDP and TCP to port 53, by the DNS their dns names,
// or else by the default one, and a rule resolves the domains it dials by the DNS its forward.dns names, if any. With
// no DNS for them, the entries ask the server each captured query was sent to, over TCP through the way of the rule
// that carries the entry.
type DNS struct {
	// Groups are the DNS, each with a name of its own, which the entries and the rules name it by, see DNSGroup; at
	// most one is the default.
	Groups []DNSGroup `yaml:"groups,omitempty" json:"groups,omitempty"`
}

// UnmarshalYAML takes the DNS of earlier configurations, whose servers, server, rule, direct, idle, hosts and
// system_hosts were those of dns itself, as a group named EarlierDNSGroup, or another name no group has, before the
// others, the default unless one of them is: a config of then loads, and is saved as one of now.
func (dns *DNS) UnmarshalYAML(value *yaml.Node) error {
	type plain DNS
	var earlier struct {
		plain       `yaml:",inline"`
		Servers     []string                 `yaml:"servers"`
		Server      string                   `yaml:"server"`
		Rule        string                   `yaml:"rule"`
		Direct      bool                     `yaml:"direct"`
		Idle        uint32                   `yaml:"idle"`
		Hosts       map[string]HostAddresses `yaml:"hosts"`
		SystemHosts bool                     `yaml:"system_hosts"`
	}
	if err := value.Decode(&earlier); err != nil {
		return err
	}
	*dns = DNS(earlier.plain)
	if len(earlier.Servers) == 0 && earlier.Server == "" && earlier.Rule == "" && !earlier.Direct && earlier.Idle == 0 &&
		len(earlier.Hosts) == 0 && !earlier.SystemHosts {
		return nil
	}
	group := DNSGroup{
		Name: freeGroupName(EarlierDNSGroup, dns.Groups), Servers: earlier.Servers, Rule: earlier.Rule,
		Direct: earlier.Direct, Idle: earlier.Idle, Hosts: earlier.Hosts, SystemHosts: earlier.SystemHosts,
	}
	if len(group.Servers) == 0 && earlier.Server != "" {
		// The one server of the configurations before them, asked over TCP.
		group.Servers = []string{DNSProtocolTCP + "://" + earlier.Server}
	}
	_, hasDefault := dns.Default()
	group.Default = !hasDefault
	dns.Groups = append([]DNSGroup{group}, dns.Groups...)
	return nil
}

// EarlierDNSGroup names the DNS of earlier configurations, see DNS.UnmarshalYAML.
const EarlierDNSGroup = "default"

// freeGroupName is name, or name-2, name-3 and on, the first no group of groups has.
func freeGroupName(name string, groups []DNSGroup) string {
	taken := func(candidate string) bool {
		return slices.ContainsFunc(groups, func(group DNSGroup) bool { return group.Name == candidate })
	}
	free := name
	for n := 2; taken(free); n++ {
		free = name + "-" + strconv.Itoa(n)
	}
	return free
}

// parseDNSServers parses each server of a validated list, written as those of DNS.Servers, skipping any that does not parse.
func parseDNSServers(texts []string) []DNSServer {
	servers := make([]DNSServer, 0, len(texts))
	for _, text := range texts {
		if server, err := ParseDNSServer(text); err == nil {
			servers = append(servers, server)
		}
	}
	return servers
}

// DNSRule returns the rule whose way carries the queries the entry of mode, tun or tproxy, captures, that the rule of
// the DNS it answers by names, see CaptureDNS; false when it names none.
func (c *Config) DNSRule(mode string) (Rule, bool) {
	return c.RuleNamed(c.CaptureDNS(mode).Rule)
}

// DNSServer is a server of DNS.Servers.
type DNSServer struct {
	// Address is the host:port dialled.
	Address string
	// Protocol is DNSProtocolUDP, DNSProtocolTCP or DNSProtocolTLS.
	Protocol string
	// ServerName, over TLS, is the name the certificate of the server is verified for and sent as SNI; empty means the host of Address.
	ServerName string
}

// DNS server protocols, the schemes of DNS.Servers, and their default ports.
const (
	DNSProtocolUDP = "udp"
	DNSProtocolTCP = "tcp"
	DNSProtocolTLS = "tls"

	DefaultDNSPort    = "53"
	DefaultDNSTLSPort = "853"
)

// ParseDNSServer parses a server of DNS.Servers.
func ParseDNSServer(server string) (DNSServer, error) {
	if err := checkTrimmed(server); err != nil {
		return DNSServer{}, err
	}
	scheme, rest, found := strings.Cut(server, "://")
	if !found {
		// A server without a scheme is asked over UDP, as udp:// would ask it.
		address, err := dnsAddress(server, DefaultDNSPort)
		if err != nil {
			return DNSServer{}, err
		}
		return udpDNSServer(address)
	}
	port := DefaultDNSPort
	switch scheme {
	case DNSProtocolUDP, DNSProtocolTCP:
	case DNSProtocolTLS:
		port = DefaultDNSTLSPort
	default:
		return DNSServer{}, fmt.Errorf("scheme %q is unknown, use %s://, %s:// or %s://", scheme, DNSProtocolUDP, DNSProtocolTCP, DNSProtocolTLS)
	}
	hostPort, query, _ := strings.Cut(rest, "?")
	if strings.ContainsAny(hostPort, "/@#") {
		return DNSServer{}, fmt.Errorf("must be %s://host[:port]", scheme)
	}
	address, err := dnsAddress(hostPort, port)
	if err != nil {
		return DNSServer{}, err
	}
	parsed := DNSServer{Address: address, Protocol: scheme}
	if scheme == DNSProtocolUDP {
		if parsed, err = udpDNSServer(address); err != nil {
			return DNSServer{}, err
		}
	}
	if query == "" {
		return parsed, nil
	}
	values, err := url.ParseQuery(query)
	if err != nil {
		return DNSServer{}, fmt.Errorf("has an invalid query: %w", err)
	}
	for key, value := range values {
		if key != "sni" || scheme != DNSProtocolTLS {
			return DNSServer{}, fmt.Errorf("has an unknown parameter %q", key)
		}
		if len(value) != 1 || value[0] == "" || strings.TrimSpace(value[0]) != value[0] {
			return DNSServer{}, errors.New("must give sni one name")
		}
		parsed.ServerName = value[0]
	}
	return parsed, nil
}

// udpDNSServer is the server asked over UDP at address, whose host must be an IP: a name would be resolved on this machine, by the DNS it serves.
func udpDNSServer(address string) (DNSServer, error) {
	host, _, _ := net.SplitHostPort(address)
	if _, err := netip.ParseAddr(host); err != nil {
		return DNSServer{}, errors.New("is a UDP server, whose host must be an IP: ask a name over tcp:// or tls://")
	}
	return DNSServer{Address: address, Protocol: DNSProtocolUDP}, nil
}

// checkTrimmed fails when text starts or ends with whitespace, which a server never does.
func checkTrimmed(text string) error {
	if strings.TrimSpace(text) != text {
		return errors.New("must not start or end with whitespace")
	}
	return nil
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
		return "", errors.New("port must be a number from 1 to 65535")
	}
	return net.JoinHostPort(host, port), nil
}

// DefaultDNSIdle is the seconds an absent or 0 DNSGroup.Idle stands for.
const DefaultDNSIdle = 10
