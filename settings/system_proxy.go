package settings

import (
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"

	"github.com/wzshiming/jumpway/settings/config"
)

// SystemProxy is how the system proxy, which the tray and the web UI point at a local HTTP proxy rule, is set, and
// what Copy Proxy Command of the tray copies for such a rule.
type SystemProxy struct {
	// Protocols are the proxies of the system set to the rule: http, https, socks and ftp; absent, http and https.
	// SOCKS is set only for a rule that serves SOCKS5 too; macOS has no FTP proxy. The proxies it leaves out keep what
	// the system had, unless Exclusive.
	Protocols []string `yaml:"protocols,omitempty" json:"protocols,omitempty"`
	// Bypass, when true, makes the hosts and networks of no_proxy the hosts that bypass the system proxy while it is
	// on; absent or false, the system's own list is kept. Windows takes no CIDR there: the IPv4 networks are written as
	// wildcards there, such as 192.168.* for 192.168.0.0/16, the domains with their subdomains, and <local> is added.
	Bypass bool `yaml:"bypass,omitempty" json:"bypass,omitempty"`
	// PAC is the URL of a proxy auto-config file the system proxy sets while it is on, in which {address}, {host} and
	// {port} stand for those of the rule; empty keeps the system's own, unless Exclusive.
	PAC string `yaml:"pac,omitempty" json:"pac,omitempty"`
	// AutoDetect turns on the automatic detection of the proxy (WPAD) while the system proxy is on; false keeps the
	// system's own, unless Exclusive. On Linux the desktop has one of the proxies, the PAC and the automatic detection
	// in effect, the first of them that is set.
	AutoDetect bool `yaml:"auto_detect,omitempty" json:"auto_detect,omitempty"`
	// Exclusive turns off, while the system proxy is on, every proxy setting of the system the fields above do not
	// set: the other proxies, the PAC, the automatic detection and the bypass list. They are put back when it is off.
	Exclusive bool `yaml:"exclusive,omitempty" json:"exclusive,omitempty"`
	// CopyCommands are what Copy Proxy Command offers for each local HTTP proxy rule, in order; absent, the commands
	// of DefaultCopyCommands.
	CopyCommands []CopyCommand `yaml:"copy_commands,omitempty" json:"copy_commands,omitempty"`
}

// CopyCommand is an item of Copy Proxy Command: its name in the menu, and the text it copies, in which {address},
// {host} and {port} stand for the address of the rule, its host and its port, {no_proxy} for the no_proxy list,
// separated by commas, and {pac} for the PAC URL of SystemProxy.PAC.
type CopyCommand struct {
	Name    string `yaml:"name" json:"name"`
	Command string `yaml:"command" json:"command"`
}

// The proxies of the system, the values of SystemProxy.Protocols.
const (
	SystemProxyHTTP  = "http"
	SystemProxyHTTPS = "https"
	SystemProxySOCKS = "socks"
	SystemProxyFTP   = "ftp"
)

// DefaultSystemProxyProtocols are the proxies of the system an absent SystemProxy.Protocols sets.
var DefaultSystemProxyProtocols = []string{SystemProxyHTTP, SystemProxyHTTPS}

// DefaultCopyCommands are what Copy Proxy Command offers when SystemProxy.CopyCommands is absent: the proxy and the
// no_proxy list for the shells, in lower case, and in upper case too where the names of the variables are not
// case-insensitive as on Windows, since some programs read only one of them. The list is quoted, as *.local would be a
// pattern of the shell.
var DefaultCopyCommands = []CopyCommand{
	{Name: "Shell", Command: statements(shellProxy...)},
	{Name: "Shell git", Command: statements(append([]string{`export GIT_SSH_COMMAND='ssh -o ProxyCommand="nc -x {address} %h %p"'`}, shellProxy...)...)},
	{Name: "Cmd", Command: statements(cmdProxy...)},
	{Name: "Cmd git", Command: statements(append([]string{`set "GIT_SSH_COMMAND=ssh -o ProxyCommand='connect -S {address} %h %p'"`}, cmdProxy...)...)},
	{Name: "PowerShell", Command: statements(powerShellProxy...)},
	{Name: "PowerShell git", Command: statements(append([]string{`$env:GIT_SSH_COMMAND='ssh -o ProxyCommand="connect -S {address} %h %p"'`}, powerShellProxy...)...)},
}

// The statements of the default commands that set the proxy variables, one variable each. A shell reads both cases
// of the names, as programs differ in which they look up; Windows has a single case for both.
var (
	shellProxy = []string{
		"export http_proxy=http://{address}",
		"export https_proxy=http://{address}",
		"export no_proxy='{no_proxy}'",
		"export HTTP_PROXY=http://{address}",
		"export HTTPS_PROXY=http://{address}",
		"export NO_PROXY='{no_proxy}'",
	}
	cmdProxy = []string{
		`set "http_proxy=http://{address}"`,
		`set "https_proxy=http://{address}"`,
		`set "no_proxy={no_proxy}"`,
	}
	powerShellProxy = []string{
		"$env:http_proxy='http://{address}'",
		"$env:https_proxy='http://{address}'",
		"$env:no_proxy='{no_proxy}'",
	}
)

// statements is a command of the statements, a line each, as sh, cmd and PowerShell all run them pasted; the last
// has no line end, so that pasting leaves it to Enter.
func statements(lines ...string) string { return strings.Join(lines, "\n") }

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

// CopyValues are what the placeholders of a CopyCommand stand for.
type CopyValues struct {
	// Address is the host:port of the rule.
	Address string
	// NoProxy is the no_proxy list.
	NoProxy []string
	// PAC is SystemProxy.PAC, its own placeholders not yet expanded.
	PAC string
}

// Expand is the text the command copies for values.
func (c CopyCommand) Expand(values CopyValues) string {
	address := addressReplacer(values.Address)
	return strings.NewReplacer(
		"{address}", values.Address, "{host}", hostOf(values.Address), "{port}", portOf(values.Address),
		"{no_proxy}", strings.Join(values.NoProxy, ","), "{pac}", address.Replace(values.PAC),
	).Replace(c.Command)
}

// ExpandPAC is the PAC URL of s for a rule at address, empty when s sets none.
func (s SystemProxy) ExpandPAC(address string) string {
	return addressReplacer(address).Replace(s.PAC)
}

// addressReplacer replaces {address}, {host} and {port} with those of address, a host:port.
func addressReplacer(address string) *strings.Replacer {
	return strings.NewReplacer("{address}", address, "{host}", hostOf(address), "{port}", portOf(address))
}

func hostOf(address string) string {
	if host, _, err := net.SplitHostPort(address); err == nil {
		return host
	}
	return address
}

func portOf(address string) string {
	_, port, _ := net.SplitHostPort(address)
	return port
}

// validateSystemProxy checks the system proxy settings s, named prefix: known protocols, each once, and commands with
// a name, each once, and a text.
func validateSystemProxy(prefix string, s SystemProxy) error {
	for i, protocol := range s.Protocols {
		field := fmt.Sprintf("%s.protocols[%d]", prefix, i)
		if err := config.CheckEnum(field, protocol, SystemProxyHTTP, SystemProxyHTTPS, SystemProxySOCKS, SystemProxyFTP); err != nil {
			return err
		}
		if slices.Index(s.Protocols, protocol) != i {
			return fmt.Errorf("%s %q is listed twice", field, protocol)
		}
	}
	if s.PAC != "" {
		// As sysproxy.OnPAC checks it, for an address of a rule.
		pac := s.ExpandPAC("127.0.0.1:1")
		u, err := url.Parse(pac)
		switch {
		case err != nil:
			return fmt.Errorf("%s.pac %q is not a URL: %w", prefix, s.PAC, err)
		case u.Scheme == "":
			return fmt.Errorf("%s.pac %q has no scheme", prefix, s.PAC)
		case (u.Scheme == "http" || u.Scheme == "https") && u.Host == "":
			return fmt.Errorf("%s.pac %q has no host", prefix, s.PAC)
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
