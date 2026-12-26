package config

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
	// URL is an http or https URL of the file, which is downloaded every UpdateInterval into
	// a file of the runtime, see ListSource.URL; until there is one it maps nothing.
	URL string `yaml:"url,omitempty" json:"url,omitempty"`
	// UpdateInterval is how often URL is downloaded again, as a Go duration such as "24h", an hour at least; empty
	// means defaults.update_interval, or a day without one.
	UpdateInterval string `yaml:"update_interval,omitempty" json:"update_interval,omitempty"`
	// DownloadRule names the proxy rule whose forward way, with its routes, downloads URL; empty downloads it through
	// defaults.download_rule, or directly without one.
	DownloadRule string `yaml:"download_rule,omitempty" json:"download_rule,omitempty"`
	// DownloadDirect downloads URL directly even when defaults.download_rule names a rule; it is not set with
	// DownloadRule, and only with URL.
	DownloadDirect bool `yaml:"download_direct,omitempty" json:"download_direct,omitempty"`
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
