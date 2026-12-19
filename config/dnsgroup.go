package config

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/wzshiming/jumpway/lists"
)

// DNSGroup is a DNS of its own, by name: a group of DNS servers, with the hosts that answer before them. The TUN or
// TPROXY entry whose dns names it, or every entry whose dns names none if it is the default, answers the queries it
// captures by it; a rule whose forward.dns names it asks it the addresses of the domain of every target it dials
// through its way, or from this machine without one, and dials them in its place, so that no domain reaches the way.
type DNSGroup struct {
	// Name names the DNS in tun.dns, tproxy.dns and forward.dns.
	Name string `yaml:"name" json:"name"`
	// Default makes the DNS the one the TUN and TPROXY entries answer by when their dns names none; at most one is.
	Default bool `yaml:"default,omitempty" json:"default,omitempty"`
	// Servers are the DNS servers every query is sent to, each udp://host[:port] or host[:port] for DNS over UDP,
	// tcp://host[:port] for DNS over TCP, or tls://host[:port][?sni=name] for DNS over TLS, its certificate verified
	// for the sni name or else the host; the port is 853 for TLS and 53 otherwise, and a UDP server is an IP. A query
	// goes to the first and on to the next when one cannot be reached, does not answer in time or answers SERVFAIL,
	// and a server that failed is asked after the others for 30 seconds. None has a captured query asked of the server
	// it was sent to, over TCP, which no rule's dial has: no rule resolves by such a DNS.
	Servers []string `yaml:"servers,omitempty" json:"servers"`
	// Rule names the proxy rule whose way carries the queries to the servers; empty means the way of the rule that
	// uses the DNS, the rule carrying the entry or the rule that resolves by it. A server asked over UDP through a way
	// needs one that carries UDP.
	Rule string `yaml:"rule,omitempty" json:"rule,omitempty"`
	// Direct sends the queries to the servers from this machine rather than through a way; it is not set with Rule.
	Direct bool `yaml:"direct,omitempty" json:"direct,omitempty"`
	// Idle is the seconds a query waits for its answer, and a DNS session of an entry for queries, before it ends; 0
	// means 10.
	Idle uint32 `yaml:"idle,omitempty" json:"idle,omitempty"`
	// Hosts maps domains to their addresses, as a hosts file does, answered before the servers: the A and AAAA queries
	// of such a domain are answered at once with its addresses of their family, or with no record when it has none,
	// and before fake IP, and the PTR query of such an address with the first domain, in order, it is an address of;
	// see package hosts. A domain may be a pattern, in the syntax of the domains of the rules, as *.example.com for
	// those under example.com, with "*" for any characters, dots included: it maps the domains no domain of Hosts is,
	// the pattern with the most characters other than "*" first. A change takes effect at once, without restarting
	// what answers by the DNS.
	Hosts map[string]HostAddresses `yaml:"hosts,omitempty" json:"hosts,omitempty"`
	// HostsFiles are hosts files the DNS answers by as well, after Hosts, the first that maps a domain answering for
	// it: files of this machine, read at every reload, and downloads, as the blocklists published as hosts files,
	// which are kept and downloaded again as the sources of the lists are.
	HostsFiles []HostsFile `yaml:"hosts_files,omitempty" json:"hosts_files,omitempty"`
	// SystemHosts answers by the hosts file of the system as well, after Hosts and HostsFiles: /etc/hosts, or
	// drivers\etc\hosts under the System32 folder of Windows, read again when it changes, see hosts.SystemPath.
	SystemHosts bool `yaml:"system_hosts,omitempty" json:"system_hosts,omitempty"`
}

// HostsFile is a hosts file of a DNS: a file or a URL, exactly one of the two, as a ListSource without a format.
type HostsFile struct {
	// File is the path of the file; a leading tilde is the home directory and a leading dot the config directory.
	File string `yaml:"file,omitempty" json:"file,omitempty"`
	// URL is an http or https URL of the file, downloaded in the background, kept under the config directory and
	// downloaded again every UpdateInterval; until its first download it maps nothing.
	URL string `yaml:"url,omitempty" json:"url,omitempty"`
	// UpdateInterval is how often URL is downloaded again, as a Go duration such as "24h", an hour at least; empty
	// means defaults.update_interval, see Config.UpdateIntervalOf, or a day without one.
	UpdateInterval string `yaml:"update_interval,omitempty" json:"update_interval,omitempty"`
	// DownloadRule names the proxy rule whose forward way, with its routes, downloads URL; empty downloads it through
	// defaults.download_rule, see Config.DownloadVia, or directly without one.
	DownloadRule string `yaml:"download_rule,omitempty" json:"download_rule,omitempty"`
	// DownloadDirect downloads URL directly even when defaults.download_rule names a rule; it is not set with
	// DownloadRule, and only with URL.
	DownloadDirect bool `yaml:"download_direct,omitempty" json:"download_direct,omitempty"`
}

// HostsCacheDir is where the hosts files of the DNS are downloaded, under the config directory.
func HostsCacheDir(configDir string) string {
	return filepath.Join(configDir, "cache", "hosts")
}

// HostsList is the hosts files of the group for package lists, see lists.NewHosts, their files resolved against
// configDir and their URLs downloaded through the rule each names, or directly, as often as each tells; Config.HostsLists
// has a URL that names neither take the defaults of the config, see Config.downloadSource.
func (group DNSGroup) HostsList(configDir string) (lists.List, error) {
	return hostsList(group.hostsSources(), configDir)
}

// hostsSources are the hosts files of the group as sources of a list, of no format.
func (group DNSGroup) hostsSources() []ListSource {
	sources := make([]ListSource, len(group.HostsFiles))
	for i, file := range group.HostsFiles {
		sources[i] = ListSource{File: file.File, URL: file.URL, UpdateInterval: file.UpdateInterval, DownloadRule: file.DownloadRule, DownloadDirect: file.DownloadDirect}
	}
	return sources
}

// hostsList converts sources, the hosts files of a DNS, for package lists, their files resolved against configDir.
func hostsList(sources []ListSource, configDir string) (lists.List, error) {
	var list lists.List
	for i, s := range sources {
		source, err := s.Source(configDir)
		if err == nil {
			err = source.Check()
		}
		if err != nil {
			return list, fmt.Errorf("hosts_files[%d] %w", i, err)
		}
		list.Sources = append(list.Sources, source)
	}
	return list, nil
}

// HostsLists are the hosts files of the DNS of c for package lists, by the name of the DNS, of those that have any,
// each URL downloaded through the rule DownloadVia tells, as often as UpdateIntervalOf tells; one that Validate would
// refuse is left out.
func (c *Config) HostsLists(configDir string) map[string]lists.List {
	converted := map[string]lists.List{}
	for _, group := range c.DNS.Groups {
		if list, err := hostsList(c.downloading(group.hostsSources()), configDir); err == nil && len(list.Sources) != 0 {
			converted[group.Name] = list
		}
	}
	return converted
}

// DNSServers are the servers of the group, which Validate checked.
func (group DNSGroup) DNSServers() []DNSServer {
	return parseDNSServers(group.Servers)
}

// Default is the default DNS, false when no DNS is.
func (dns DNS) Default() (DNSGroup, bool) {
	for _, group := range dns.Groups {
		if group.Default {
			return group, true
		}
	}
	return DNSGroup{}, false
}

// CaptureDNS is the DNS the entry of mode, tun or tproxy, answers the queries it captures by: the one its dns names, or
// else the default one; or none, the zero DNSGroup, which asks the server each query was sent to.
func (c *Config) CaptureDNS(mode string) DNSGroup {
	var name string
	switch mode {
	case CaptureTUN:
		name = c.TUN.DNS
	case CaptureTPROXY:
		name = c.TPROXY.DNS
	}
	if group, ok := c.DNSGroupNamed(name); ok {
		return group
	}
	if name == "" {
		if group, ok := c.DNS.Default(); ok {
			return group
		}
	}
	return DNSGroup{}
}

// DNSGroupNamed returns the DNS called name, false when none is; an empty name names none.
func (c *Config) DNSGroupNamed(name string) (DNSGroup, bool) {
	if name == "" {
		return DNSGroup{}, false
	}
	for _, group := range c.DNS.Groups {
		if group.Name == name {
			return group, true
		}
	}
	return DNSGroup{}, false
}

// DNSChange replaces the DNS of a config, see Apply: the web API takes it in place of DNS, which it holds whole.
type DNSChange struct {
	DNS
	// Renamed maps the name of each group renamed, as the config has it, to its name among the Groups of DNS: the rules
	// whose forward.dns names the group by the first name it by the second.
	Renamed map[string]string `json:"renamed,omitempty"`
}

// Apply replaces the DNS of c with that of change, and has what names a group it renamed follow it: the rules, by
// forward.dns, and the TUN and TPROXY entries, by their dns. A name it renames from that nothing names changes nothing.
func (change DNSChange) Apply(c *Config) {
	follow := func(name *string) {
		if to, ok := change.Renamed[*name]; ok && *name != "" {
			*name = to
		}
	}
	for i := range c.Rules {
		follow(&c.Rules[i].Forward.DNS)
	}
	follow(&c.TUN.DNS)
	follow(&c.TPROXY.DNS)
	c.DNS = change.DNS
	c.DNS.Groups = slices.Clone(change.Groups)
}
