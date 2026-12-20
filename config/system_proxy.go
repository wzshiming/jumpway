package config

import (
	"fmt"
	"net"
	"slices"
	"strings"
)

// SystemProxy is how the system proxy, which the tray and the web UI point at a local HTTP proxy rule, is set, and
// what Copy Proxy Command of the tray copies for such a rule.
type SystemProxy struct {
	// Protocols are the proxies of the system set to the rule: http, https and socks; absent, http and https. SOCKS is
	// set only for a rule that serves SOCKS5 too. The proxies it leaves out keep what the system had.
	Protocols []string `yaml:"protocols,omitempty" json:"protocols,omitempty"`
	// Bypass, when true, makes the hosts and networks of no_proxy the hosts that bypass the system proxy while it is
	// on; absent or false, the system's own list is kept. Windows takes no CIDR there, but wildcards such as 192.168.*.
	Bypass bool `yaml:"bypass,omitempty" json:"bypass,omitempty"`
	// CopyCommands are what Copy Proxy Command offers for each local HTTP proxy rule, in order; absent, the commands
	// of DefaultCopyCommands.
	CopyCommands []CopyCommand `yaml:"copy_commands,omitempty" json:"copy_commands,omitempty"`
}

// CopyCommand is an item of Copy Proxy Command: its name in the menu, and the text it copies, in which {address},
// {host} and {port} stand for the address of the rule, its host and its port.
type CopyCommand struct {
	Name    string `yaml:"name" json:"name"`
	Command string `yaml:"command" json:"command"`
}

// The proxies of the system, the values of SystemProxy.Protocols.
const (
	SystemProxyHTTP  = "http"
	SystemProxyHTTPS = "https"
	SystemProxySOCKS = "socks"
)

// DefaultSystemProxyProtocols are the proxies of the system an absent SystemProxy.Protocols sets.
var DefaultSystemProxyProtocols = []string{SystemProxyHTTP, SystemProxyHTTPS}

// DefaultCopyCommands are what Copy Proxy Command offers when SystemProxy.CopyCommands is absent.
var DefaultCopyCommands = []CopyCommand{
	{Name: "Shell", Command: "export http_proxy=http://{address} https_proxy=http://{address}; "},
	{Name: "Shell git", Command: `export GIT_SSH_COMMAND='ssh -o ProxyCommand="nc -x {address} %h %p"' http_proxy=http://{address} https_proxy=http://{address}; `},
	{Name: "Cmd", Command: `set "http_proxy=http://{address}" && set "https_proxy=http://{address}"`},
	{Name: "Cmd git", Command: `set "GIT_SSH_COMMAND=ssh -o ProxyCommand='connect -S {address} %h %p'" && set "http_proxy=http://{address}" && set "https_proxy=http://{address}"`},
	{Name: "PowerShell", Command: "$env:http_proxy='http://{address}'; $env:https_proxy='http://{address}'; "},
	{Name: "PowerShell git", Command: `$env:GIT_SSH_COMMAND='ssh -o ProxyCommand="connect -S {address} %h %p"'; $env:http_proxy='http://{address}'; $env:https_proxy='http://{address}'; `},
}

// ProtocolsOrDefault are the proxies of the system to set, see Protocols.
func (s SystemProxy) ProtocolsOrDefault() []string {
	if len(s.Protocols) == 0 {
		return DefaultSystemProxyProtocols
	}
	return s.Protocols
}

// CopyCommandsOrDefault are the items of Copy Proxy Command, see CopyCommands.
func (s SystemProxy) CopyCommandsOrDefault() []CopyCommand {
	if len(s.CopyCommands) == 0 {
		return DefaultCopyCommands
	}
	return s.CopyCommands
}

// Expand is the text the command copies for a rule at address, a host:port.
func (c CopyCommand) Expand(address string) string {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		host = address
	}
	return strings.NewReplacer("{address}", address, "{host}", host, "{port}", port).Replace(c.Command)
}

// validateSystemProxy checks the system proxy settings s, named prefix: known protocols, each once, and commands with
// a name, each once, and a text.
func validateSystemProxy(prefix string, s SystemProxy) error {
	for i, protocol := range s.Protocols {
		field := fmt.Sprintf("%s.protocols[%d]", prefix, i)
		if err := checkEnum(field, protocol, SystemProxyHTTP, SystemProxyHTTPS, SystemProxySOCKS); err != nil {
			return err
		}
		if slices.Index(s.Protocols, protocol) != i {
			return fmt.Errorf("%s %q is listed twice", field, protocol)
		}
	}
	names := make(map[string]bool, len(s.CopyCommands))
	for i, command := range s.CopyCommands {
		field := fmt.Sprintf("%s.copy_commands[%d]", prefix, i)
		name := strings.TrimSpace(command.Name)
		switch {
		case name == "":
			return fmt.Errorf("%s.name is empty", field)
		case names[name]:
			return fmt.Errorf("%s.name %q is used twice", field, name)
		case strings.TrimSpace(command.Command) == "":
			return fmt.Errorf("%s.command is empty", field)
		}
		names[name] = true
	}
	return nil
}
