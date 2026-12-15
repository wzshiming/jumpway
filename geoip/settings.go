package geoip

import (
	"fmt"
	"net/http"
	"slices"
	"time"
)

// Default databases: GeoLite2 countries and the ASN originating each prefix.
const (
	DefaultCountrySource = "sapics-geolite2-country"
	DefaultASNSource     = "sapics-origin-asn"
)

// MinUpdateInterval is the shortest update interval accepted, to keep the load on the upstream servers low.
const MinUpdateInterval = time.Hour

// Settings selects the databases and where and how often they are downloaded.
type Settings struct {
	// Disabled turns IP location off: no database is opened or downloaded, no name is resolved,
	// and lookups report StatusDisabled.
	Disabled bool
	// CountrySource names one of CountrySources; empty means DefaultCountrySource.
	CountrySource string
	// ASNSource names one of ASNSources; empty means DefaultASNSource.
	ASNSource string
	// UpdateInterval is how often the databases are checked for updates;
	// 0 follows each database's upstream schedule.
	UpdateInterval time.Duration
	// CachePath is the directory the databases are downloaded into.
	CachePath string
	// ResolveNames resolves host names on this machine, to locate the addresses they point to,
	// and names addresses by the host names seen resolving to them and by reverse DNS.
	// The DNS queries do not go through any proxy.
	ResolveNames bool
	// ResolveProxyHosts resolves the names given to SetProxyHosts even when ResolveNames is off:
	// jumpway connects to those proxy servers anyway.
	ResolveProxyHosts bool
	// Transport downloads the databases; nil uses the default, which honors the HTTP_PROXY and
	// HTTPS_PROXY environment variables. Pass the same one on every Configure, and switch where it
	// connects behind it, so changing it does not reload the databases.
	Transport http.RoundTripper
}

// databases is s without the settings that leave the databases alone.
func (s Settings) databases() Settings {
	s.ResolveNames = false
	s.ResolveProxyHosts = false
	return s
}

// Normalize fills in the default sources.
func (s Settings) Normalize() Settings {
	if s.CountrySource == "" {
		s.CountrySource = DefaultCountrySource
	}
	if s.ASNSource == "" {
		s.ASNSource = DefaultASNSource
	}
	return s
}

// Validate reports sources that are not listed and update intervals that are too short.
func (s Settings) Validate() error {
	s = s.Normalize()
	if !slices.Contains(CountrySources(), s.CountrySource) {
		return fmt.Errorf("unknown country source %q", s.CountrySource)
	}
	if !slices.Contains(ASNSources(), s.ASNSource) {
		return fmt.Errorf("unknown ASN source %q", s.ASNSource)
	}
	if s.UpdateInterval < 0 || s.UpdateInterval > 0 && s.UpdateInterval < MinUpdateInterval {
		return fmt.Errorf("update interval %s is shorter than %s", s.UpdateInterval, MinUpdateInterval)
	}
	return nil
}
