package config

import (
	"fmt"
	"time"

	"github.com/wzshiming/jumpway/lists"
)

// Defaults are what the items of the config that leave a field empty take for it, in place of the default of their
// own: a field of an item always wins over the default here, and a default left empty here leaves each item its own.
type Defaults struct {
	// DownloadRule names the proxy rule whose forward way, with its routes, downloads what names no download_rule of
	// its own and is not download_direct: the IP location databases, the URL sources of the lists and the URL hosts
	// files of the DNS, see Config.DownloadVia. Empty downloads them directly, through the HTTP_PROXY and HTTPS_PROXY
	// environment variables if set.
	DownloadRule string `yaml:"download_rule,omitempty" json:"download_rule,omitempty"`
	// UpdateInterval is how often the URL sources of the lists and the URL hosts files of the DNS that set no
	// update_interval of their own are downloaded again, as a Go duration such as "12h", an hour at least; empty means
	// a day. The IP location databases keep to ip_location.update_interval, which follows the schedule of each
	// database when empty: one interval for all would fetch a database that changes twice a month every day.
	UpdateInterval string `yaml:"update_interval,omitempty" json:"update_interval,omitempty"`
}

// DownloadVia names the rule whose forward way, with its routes, carries a download that names rule as its own
// download_rule and is download_direct or not: rule, when it names one; else none, when it is direct; else the default,
// Defaults.DownloadRule. Empty downloads directly. Every download of the config goes through the rule it tells: the IP
// location databases, the URL sources of the lists and the URL hosts files of the DNS.
func (c *Config) DownloadVia(rule string, direct bool) string {
	switch {
	case rule != "":
		return rule
	case direct:
		return ""
	}
	return c.Defaults.DownloadRule
}

// UpdateIntervalOf is how often a URL source of a list or a URL hosts file of a DNS whose own update_interval is
// interval is downloaded again: interval, or else the default, Defaults.UpdateInterval; empty means a day.
func (c *Config) UpdateIntervalOf(interval string) string {
	if interval != "" {
		return interval
	}
	return c.Defaults.UpdateInterval
}

// validateDefaults checks the defaults of the config, named prefix: a download rule that is empty or names a proxy
// rule, and an update interval that is empty or a duration of an hour at least.
func (c *Config) validateDefaults(prefix string) error {
	if err := c.validateProxyRule(prefix+".download_rule", c.Defaults.DownloadRule); err != nil {
		return err
	}
	if c.Defaults.UpdateInterval == "" {
		return nil
	}
	interval, err := time.ParseDuration(c.Defaults.UpdateInterval)
	if err != nil {
		return fmt.Errorf("%s.update_interval %q is not a duration such as \"24h\"", prefix, c.Defaults.UpdateInterval)
	}
	if interval < lists.MinInterval {
		return fmt.Errorf("%s.update_interval %s is shorter than %s", prefix, interval, lists.MinInterval)
	}
	return nil
}
