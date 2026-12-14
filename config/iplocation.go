package config

import (
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/geoip"
)

// IPLocation selects the databases that locate IP addresses, for the web UI and geographic routing.
type IPLocation struct {
	Disabled bool `yaml:"disabled,omitempty" json:"disabled,omitempty"`
	// CountrySource names the country database; empty means geoip.DefaultCountrySource.
	CountrySource string `yaml:"country_source,omitempty" json:"country_source,omitempty"`
	// ASNSource names the autonomous system database; empty means geoip.DefaultASNSource.
	ASNSource string `yaml:"asn_source,omitempty" json:"asn_source,omitempty"`
	// UpdateInterval is how often the databases are checked for updates, as a Go duration such as
	// "24h"; empty follows each database's upstream schedule.
	UpdateInterval string `yaml:"update_interval,omitempty" json:"update_interval,omitempty"`
	// ResolveDomains resolves domain names to IP addresses, and IP addresses back to domain names,
	// on this machine. The DNS queries bypass the proxies, and the answer may differ from what a
	// proxy's exit resolves. Unset means true.
	ResolveDomains *bool `yaml:"resolve_domains,omitempty" json:"resolve_domains,omitempty"`
	// ResolveProxyHosts resolves the domain names of the proxy servers in the rules' ways on this
	// machine, and no other names. Unset means true.
	ResolveProxyHosts *bool `yaml:"resolve_proxy_hosts,omitempty" json:"resolve_proxy_hosts,omitempty"`
	// DownloadRule names the proxy rule whose forward way downloads the databases; empty downloads
	// them directly, through the HTTP_PROXY and HTTPS_PROXY environment variables if set.
	DownloadRule string `yaml:"download_rule,omitempty" json:"download_rule,omitempty"`
}

// IPLocationCacheDir is where the databases are downloaded, under the config directory.
func IPLocationCacheDir(configDir string) string {
	return filepath.Join(configDir, "cache", "iplocation")
}

// Settings converts the config for geoip, caching under configDir.
func (l IPLocation) Settings(configDir string) (geoip.Settings, error) {
	s := geoip.Settings{
		Disabled:      l.Disabled,
		CountrySource: l.CountrySource,
		ASNSource:     l.ASNSource,
		CachePath:     IPLocationCacheDir(configDir),
		ResolveNames:  l.ResolveDomains == nil || *l.ResolveDomains,
		// Unset means true.
		ResolveProxyHosts: l.ResolveProxyHosts == nil || *l.ResolveProxyHosts,
	}
	if l.UpdateInterval != "" {
		d, err := time.ParseDuration(l.UpdateInterval)
		if err != nil {
			return s, fmt.Errorf("ip_location.update_interval %q is not a duration such as \"24h\"", l.UpdateInterval)
		}
		s.UpdateInterval = d
	}
	if err := s.Validate(); err != nil {
		return s, fmt.Errorf("ip_location: %w", err)
	}
	return s.Normalize(), nil
}

// DownloadRule returns the rule that downloads the IP location databases, false when they are
// downloaded directly.
func (c *Config) DownloadRule() (Rule, bool) {
	if c.IPLocation.DownloadRule == "" {
		return Rule{}, false
	}
	for _, rule := range c.Rules {
		if rule.Name == c.IPLocation.DownloadRule {
			return rule, true
		}
	}
	return Rule{}, false
}

// validateDownloadRule checks that ip_location.download_rule names a proxy rule.
func (c *Config) validateDownloadRule() error {
	name := c.IPLocation.DownloadRule
	if name == "" {
		return nil
	}
	rule, ok := c.DownloadRule()
	if !ok {
		return fmt.Errorf("ip_location.download_rule %q is not a rule", name)
	}
	if !rule.Forward.IsProxy() {
		return fmt.Errorf("ip_location.download_rule %q forwards to a fixed target, not a proxy rule", name)
	}
	return nil
}

// ProxyHosts lists the host names of the proxy servers in the rules' listen and forward ways,
// in lower case, sorted and without duplicates. IP addresses and hops that are not URLs are left out.
func (c *Config) ProxyHosts() []string {
	var hosts []string
	for _, rule := range c.Rules {
		for _, way := range [][]bridgeconfig.Node{rule.Listen.Way, rule.Forward.Way} {
			for _, node := range way {
				for _, raw := range node.LB {
					u, err := url.Parse(raw)
					if err != nil || u.Hostname() == "" {
						continue
					}
					host := strings.ToLower(u.Hostname())
					if geoip.ValidHost(host) {
						hosts = append(hosts, host)
					}
				}
			}
		}
	}
	slices.Sort(hosts)
	return slices.Compact(hosts)
}
