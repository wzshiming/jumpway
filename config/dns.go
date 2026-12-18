package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

// DNS is how the TUN and TPROXY entries serve the DNS queries they capture, over UDP and TCP to port 53; every empty
// field means the default behaviour: JumpWay answers the queries, asking the server each was sent to over TCP through
// the way of the rule that carries the entry. Mode udp asks that server over UDP instead, and mode pass has JumpWay
// leave the queries alone.
type DNS struct {
	// Servers are the DNS servers every query is sent to instead of the server it was sent to, each udp://host[:port]
	// or host[:port] for DNS over UDP, tcp://host[:port] for DNS over TCP, or tls://host[:port][?sni=name] for DNS over
	// TLS, its certificate verified for the sni name or else the host; the port is 853 for TLS and 53 otherwise, and a
	// UDP server is an IP. A query goes to the first and on to the next when one cannot be reached, does not answer in
	// time or answers SERVFAIL, and a server that failed is asked after the others for 30 seconds.
	Servers []string `yaml:"servers,omitempty" json:"servers,omitempty"`
	// Rule names the proxy rule whose way carries the queries to the servers; empty means the rule that carries the entry.
	Rule string `yaml:"rule,omitempty" json:"rule,omitempty"`
	// Direct sends the queries to the servers from this machine rather than through a way; it is not set with Rule.
	Direct bool `yaml:"direct,omitempty" json:"direct,omitempty"`
	// Idle is the seconds a query waits for its answer, and a DNS session for queries, before it ends; 0 means 10.
	Idle uint32 `yaml:"idle,omitempty" json:"idle,omitempty"`
	// Server is the one server of earlier configurations, a host:port asked over TCP; it is not set with Servers.
	Server string `yaml:"server,omitempty" json:"server,omitempty"`
	// Mode is how JumpWay serves the queries: tcp, or empty, answers them, asking the server each was sent to over
	// TCP; udp answers them, asking that server over UDP, and over TCP again for a reply it truncated; pass leaves them
	// alone, port 53 being handled like any other port, and every other field is unset. The servers of Servers and
	// Server are asked over their own protocol in either answering mode.
	Mode string `yaml:"mode,omitempty" json:"mode,omitempty"`
}

// DNSServers are the servers of dns, those of Servers or else Server, which Validate checked.
func (dns DNS) DNSServers() []DNSServer {
	if dns.Server != "" && len(dns.Servers) == 0 {
		server, err := parseLegacyDNSServer(dns.Server)
		if err != nil {
			return nil
		}
		return []DNSServer{server}
	}
	servers := make([]DNSServer, 0, len(dns.Servers))
	for _, text := range dns.Servers {
		if server, err := ParseDNSServer(text); err == nil {
			servers = append(servers, server)
		}
	}
	return servers
}

// DNSRule returns the rule dns.rule names, false when it names none.
func (c *Config) DNSRule() (Rule, bool) {
	return c.RuleNamed(c.DNS.Rule)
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

// parseLegacyDNSServer parses DNS.Server, a host:port asked over TCP.
func parseLegacyDNSServer(server string) (DNSServer, error) {
	if err := checkTrimmed(server); err != nil {
		return DNSServer{}, err
	}
	address, err := dnsAddress(server, "")
	if err != nil {
		return DNSServer{}, err
	}
	return DNSServer{Address: address, Protocol: DNSProtocolTCP}, nil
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

// DNS modes, the values of DNS.Mode.
const (
	DNSModeTCP  = "tcp"
	DNSModeUDP  = "udp"
	DNSModePass = "pass"
)

// DefaultDNSIdle is the seconds an absent or 0 DNS.Idle stands for.
const DefaultDNSIdle = 10
