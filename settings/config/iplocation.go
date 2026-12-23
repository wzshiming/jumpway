package config

import (
	"net/netip"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	bridgeconfig "github.com/wzshiming/bridge/config"
)

// IPLocation selects the databases that locate IP addresses, for the web UI and the conditions geoip and asn of the routes.
type IPLocation struct {
	// Disabled turns IP location off: no database is downloaded or used.
	Disabled bool `yaml:"disabled,omitempty" json:"disabled,omitempty"`
	// CountrySource names the country database; empty means that of the runtime.
	CountrySource string `yaml:"country_source,omitempty" json:"country_source,omitempty"`
	// ASNSource names the autonomous system database; empty means that of the runtime.
	ASNSource string `yaml:"asn_source,omitempty" json:"asn_source,omitempty"`
	// UpdateInterval is how often the databases are checked for updates, as a Go duration such
	// as "24h"; empty follows each database's upstream schedule.
	UpdateInterval string `yaml:"update_interval,omitempty" json:"update_interval,omitempty"`
	// ResolveDomains resolves domain names to IP addresses, and IP addresses back to domain names,
	// on this machine. The DNS queries bypass the proxies, and the answer may differ from what a
	// proxy's exit resolves. Unset means true.
	ResolveDomains *bool `yaml:"resolve_domains,omitempty" json:"resolve_domains,omitempty"`
	// ResolveProxyHosts resolves the domain names of the proxy servers in the rules' ways on this
	// machine, and no other names. Unset means true.
	ResolveProxyHosts *bool `yaml:"resolve_proxy_hosts,omitempty" json:"resolve_proxy_hosts,omitempty"`
	// DownloadRule names the proxy rule whose forward way, with its routes, downloads the databases;
	// empty downloads them through defaults.download_rule, or directly without one, through the HTTP_PROXY and HTTPS_PROXY environment variables if set.
	DownloadRule string `yaml:"download_rule,omitempty" json:"download_rule,omitempty"`
	// DownloadDirect downloads the databases directly even when defaults.download_rule names a
	// rule; it is not set with DownloadRule.
	DownloadDirect bool `yaml:"download_direct,omitempty" json:"download_direct,omitempty"`
}

// Resolves reports whether the domain names, and the names of the IP addresses, are looked up on this machine.
func (l IPLocation) Resolves() bool { return l.ResolveDomains == nil || *l.ResolveDomains }

// IPLocationDownloadDir is where the runtime downloads the databases, under the config directory.
func IPLocationDownloadDir(configDir string) string {
	return filepath.Join(configDir, "cache", "iplocation-downloads")
}

// ResolvedNames returns those of names, host names, that the settings have resolved on this machine to locate them: all
// with ip_location.resolve_domains, and else those of the proxy servers with ip_location.resolve_proxy_hosts.
func (c *Config) ResolvedNames(names []string) []string {
	var proxies []string
	if on := c.IPLocation.ResolveProxyHosts; on == nil || *on {
		proxies = c.ProxyHosts()
	}
	var resolved []string
	for _, name := range names {
		if validHost(name) && (c.IPLocation.Resolves() || slices.Contains(proxies, strings.ToLower(strings.TrimSuffix(name, ".")))) {
			resolved = append(resolved, name)
		}
	}
	return resolved
}

// ProxyHosts lists the host names of the proxy servers in the rules' listen and forward ways, those of the routes
// of the forward ways among them, in lower case, sorted and without duplicates. IP addresses and hops that are not URLs are left out.
func (c *Config) ProxyHosts() []string {
	var hosts []string
	for _, rule := range c.Rules {
		for _, way := range append([][]bridgeconfig.Node{rule.Listen.Way}, rule.Forward.Ways()...) {
			for _, node := range way {
				for _, raw := range node.LB {
					u, err := url.Parse(raw)
					if err != nil || u.Hostname() == "" {
						continue
					}
					host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
					if validHost(host) {
						hosts = append(hosts, host)
					}
				}
			}
		}
	}
	slices.Sort(hosts)
	return slices.Compact(hosts)
}

// validHost reports whether host looks like a DNS name, so that it is worth resolving.
func validHost(host string) bool {
	host = strings.TrimSuffix(host, ".")
	if host == "" || len(host) > 253 {
		return false
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
				return false
			}
		}
	}
	return true
}
