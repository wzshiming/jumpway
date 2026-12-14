package geoip

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/wzshiming/iplocation"
	"github.com/wzshiming/iplocation/source"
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

// aliases are names in source.Sources that repeat another database: deprecated
// sapics names and alternative spellings of tdulcet ones.
var aliases = map[string]bool{
	"sapics-routeviewsasndbip-asn": true,
	"sapics-asn-country":           true,
	"sapics-geoasn-country":        true,
	"sapics-geowhoisasn-country":   true,
	"tdulcet-geowhoisasn-country":  true,
	"tdulcet-geolite2-en-city":     true,
}

// CountrySources lists the databases that tell an address's country: country
// and city databases, and the ip2asn database whose AS records carry a country.
func CountrySources() []string {
	return sourceNames(func(name string) bool {
		return strings.HasSuffix(name, "-country") || strings.HasSuffix(name, "-city")
	})
}

// ASNSources lists the databases that tell an address's autonomous system.
func ASNSources() []string {
	return sourceNames(func(name string) bool { return strings.HasSuffix(name, "-asn") })
}

func sourceNames(match func(string) bool) []string {
	var names []string
	for name := range source.Sources {
		if match(name) && !aliases[name] {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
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

// open makes private copies of the selected sources, cached under CachePath.
func (s Settings) open() (*lookups, error) {
	s = s.Normalize()
	if err := s.Validate(); err != nil {
		return nil, err
	}
	if s.CachePath == "" {
		return nil, errors.New("geoip: no cache path")
	}
	opts := []iplocation.LazyDBOption{
		iplocation.WithCachePath(s.CachePath),
		iplocation.WithUpdateInterval(s.UpdateInterval),
	}
	if s.Transport != nil {
		opts = append(opts, iplocation.WithTransport(s.Transport))
	}
	country, err := source.New(s.CountrySource, opts...)
	if err != nil {
		return nil, err
	}
	asn, err := source.New(s.ASNSource, opts...)
	if err != nil {
		return nil, err
	}
	return &lookups{country: lookupCountry(country), asn: lookupASN(asn)}, nil
}

// record holds the fields geoip reads from any of the iplocation models,
// which share these JSON names.
type record struct {
	CountryCode    string `json:"countryCode"`
	AsNumber       string `json:"asNumber"`
	AsOrganization string `json:"asOrganization"`
	Name           string `json:"name"`
}

// lookup returns a zero record without an error when the database has no record of addr.
func lookup(src source.Source, addr netip.Addr) (record, error) {
	var rec record
	v, err := src.Lookup(addr)
	if err != nil {
		if errors.Is(err, iplocation.ErrNotFound) {
			return rec, nil
		}
		return rec, err
	}
	data, err := json.Marshal(v)
	if err != nil {
		return rec, err
	}
	return rec, json.Unmarshal(data, &rec)
}

func lookupCountry(src source.Source) func(netip.Addr) (string, error) {
	return func(addr netip.Addr) (string, error) {
		rec, err := lookup(src, addr)
		return normalizeCountry(rec.CountryCode), err
	}
}

func lookupASN(src source.Source) func(netip.Addr) (uint32, string, error) {
	return func(addr netip.Addr) (uint32, string, error) {
		rec, err := lookup(src, addr)
		if err != nil {
			return 0, "", err
		}
		asn, _ := strconv.ParseUint(strings.TrimPrefix(strings.ToUpper(rec.AsNumber), "AS"), 10, 32)
		if asn == 0 {
			return 0, "", nil
		}
		org := rec.AsOrganization
		if org == "" {
			org = rec.Name
		}
		return uint32(asn), org, nil
	}
}

// normalizeCountry keeps two-letter codes; databases mark unknown countries with placeholders such as "None" or "ZZ".
func normalizeCountry(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	if len(code) != 2 || code == "ZZ" {
		return ""
	}
	return code
}
