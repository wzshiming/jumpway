package config

import (
	"encoding/json"
	"net/url"

	bridgeconfig "github.com/wzshiming/bridge/config"
)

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

// MarshalJSON writes Way with every hop as an object, see hopsJSON.
func (l Listen) MarshalJSON() ([]byte, error) {
	type plain Listen
	return json.Marshal(struct {
		plain
		Way hopsJSON `json:"way,omitempty"`
	}{plain(l), hopsJSON(l.Way)})
}

// hopsJSON writes every hop as {"lb":[...]}. bridge writes a hop of one URL as a bare string, which it reads back
// split at "|": a URL holding one, as a cmd: hop with a pipe does, came back from the API as two URLs.
type hopsJSON []bridgeconfig.Node

func (hops hopsJSON) MarshalJSON() ([]byte, error) {
	type hop struct {
		LB []string `json:"lb"`
	}
	out := make([]hop, len(hops))
	for i, node := range hops {
		out[i] = hop{LB: node.LB}
	}
	return json.Marshal(out)
}

// Protocol is one proxy scheme served on the entry; empty credentials inherit the shared Listen ones.
type Protocol struct {
	Type     string `yaml:"type" json:"type"`
	Username string `yaml:"username,omitempty" json:"username,omitempty"`
	Password string `yaml:"password,omitempty" json:"password,omitempty"`
	Cipher   string `yaml:"cipher,omitempty" json:"cipher,omitempty"`
}

// Protocol types, the schemes a proxy rule's listener can serve.
const (
	ProtocolHTTP        = "http"
	ProtocolSOCKS5      = "socks5"
	ProtocolSOCKS4      = "socks4"
	ProtocolSSH         = "ssh"
	ProtocolShadowsocks = "ss"
)

// DefaultProtocols is served when Protocols is empty, plus Shadowsocks when Cipher is set.
var DefaultProtocols = []string{ProtocolHTTP, ProtocolSOCKS5, ProtocolSOCKS4, ProtocolSSH}

// Address is the host:port of the entry, or the display form of its in-process channel.
func (l Listen) Address() string {
	if l.Virtual != "" {
		return VirtualScheme + l.Virtual
	}
	return (Address{Host: l.Host, Port: l.Port}).String()
}

// Remote reports whether the entry is bound by the first hop of Way rather than by this machine.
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
	// Routes, of a proxy rule, fork the way after its hops: the first that matches a connection decides how it goes
	// on from there, through more hops, which may fork again, from this machine or nowhere; a connection none
	// matches leaves after the hops of Way. See Route.
	Routes []Route `yaml:"routes,omitempty" json:"routes,omitempty"`
	// DNS, unless empty, names the DNS of dns.groups that resolves the domain of every target the rule dials through
	// Way and the ways of its Routes, or from this machine without one, to the addresses then dialled in its place,
	// see DNSGroup: the routes match a connection by its domain first, and the hops they send it through are asked
	// for the addresses. A target no_proxy, or a route of action direct, lets through is dialled as it is. Empty
	// leaves the domains to the way. It is not set with Virtual.
	DNS string `yaml:"dns,omitempty" json:"dns,omitempty"`
}

// MarshalJSON writes Way with every hop as an object, see hopsJSON.
func (f Forward) MarshalJSON() ([]byte, error) {
	type plain Forward
	return json.Marshal(struct {
		plain
		Way hopsJSON `json:"way,omitempty"`
	}{plain(f), hopsJSON(f.Way)})
}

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
