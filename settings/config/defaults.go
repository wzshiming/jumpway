package config

import (
	"fmt"
	"time"
)

// MinUpdateInterval is the shortest update_interval accepted, to keep the load on the servers low.
const MinUpdateInterval = time.Hour

// Defaults are what the items of the config that leave a field empty take for it, in place of the default of their
// own: a field of an item always wins over the default here, and a default left empty here leaves each item its own.
type Defaults struct {
	// DownloadRule names the proxy rule whose forward way, with its routes, downloads what names no download_rule of
	// its own and is not download_direct: the IP location databases, the URL sources of the lists and the URL hosts
	// files of the DNS. Empty downloads them directly, through the HTTP_PROXY and HTTPS_PROXY environment variables if
	// set.
	DownloadRule string `yaml:"download_rule,omitempty" json:"download_rule,omitempty"`
	// UpdateInterval is how often the URL sources of the lists and the URL hosts files of the DNS that set no
	// update_interval of their own are downloaded again, as a Go duration such as "12h", an hour at least; empty means
	// a day. The IP location databases keep to ip_location.update_interval, which follows the schedule of each
	// database when empty: one interval for all would fetch a database that changes twice a month every day.
	UpdateInterval string `yaml:"update_interval,omitempty" json:"update_interval,omitempty"`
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
	if interval < MinUpdateInterval {
		return fmt.Errorf("%s.update_interval %s is shorter than %s", prefix, interval, MinUpdateInterval)
	}
	return nil
}
