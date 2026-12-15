package geo

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"

	"github.com/wzshiming/jumpway/geoip"
)

// maxAddresses bounds one request.
const maxAddresses = 512

// Source looks addresses up without blocking.
type Source interface {
	Lookup(addr netip.Addr) (geoip.Info, geoip.Status)
	LookupHost(host string) ([]netip.Addr, geoip.Status)
	LookupNames(addr netip.Addr) ([]string, geoip.Status)
	Database() geoip.DatabaseStatus
	Settings() geoip.Settings
}

// GeoService tells where IP addresses are
// #path:"/geo/"#
type GeoService struct {
	source Source
}

// NewGeoService returns the service that locates addresses with source.
func NewGeoService(source Source) *GeoService {
	return &GeoService{source: source}
}

// Query lists the addresses to look up.
type Query struct {
	// Addresses are IP addresses or host names, optionally with a port
	// ("1.2.3.4:443", "[2001:db8::1]:443", "example.com:443").
	Addresses []string `json:"addresses"`
}

// Location is what is known of one address.
type Location struct {
	geoip.Info
	// Status is "found", "pending" (ask again shortly), "local" (not a public address, see Scope),
	// "failed" (the databases, or for a host name the resolution, failed) or "disabled".
	Status geoip.Status `json:"status"`
	// Scope classifies IP: "public", "loopback", "private", "link-local", "shared", "multicast",
	// "unspecified" or "broadcast".
	Scope geoip.Scope `json:"scope,omitempty"`
	// IP is the address described. For a host name it is the address it resolved to on this
	// machine, the first public one if any.
	IP string `json:"ip,omitempty"`
	// Resolved lists every address a host name resolved to on this machine.
	Resolved []string `json:"resolved,omitempty"`
	// Names are the domain names of an IP address: those seen resolving to it on this machine,
	// latest first, then its reverse DNS names. Empty while they are being looked up.
	Names []string `json:"names,omitempty"`
	// NamesPending means reverse DNS has not answered yet: ask again shortly for more names.
	NamesPending bool `json:"names_pending,omitempty"`
	// Error is why the databases could not be read, for status "failed".
	Error string `json:"error,omitempty"`
}

// Result maps each queried address, as given, to its location. Host names are left out
// while resolving them is turned off, as are addresses that are neither.
type Result struct {
	Locations map[string]Location `json:"locations"`
}

// Lookup returns the country and autonomous system of IP addresses; the first
// request may answer "pending" while the databases download
// #route:"POST /"#
func (s *GeoService) Lookup(query *Query) (result *Result, err error) {
	if query == nil {
		return nil, errors.New("no addresses to look up")
	}
	if len(query.Addresses) > maxAddresses {
		return nil, fmt.Errorf("at most %d addresses can be looked up at once", maxAddresses)
	}
	result = &Result{Locations: make(map[string]Location, len(query.Addresses))}
	for _, raw := range query.Addresses {
		if addr, ok := ParseAddr(raw); ok {
			location := s.locate(addr)
			names, status := s.source.LookupNames(addr)
			location.Names, location.NamesPending = names, status == geoip.StatusPending
			result.Locations[raw] = location
			continue
		}
		if location, ok := s.lookupHost(raw); ok {
			result.Locations[raw] = location
		}
	}
	return result, nil
}

// lookupHost locates raw as a host name, resolved on this machine. It reports false when raw is no
// host name or resolving host names is turned off, so the result leaves raw out.
func (s *GeoService) lookupHost(raw string) (Location, bool) {
	host := HostOf(raw)
	// URLs such as virtual://name are not host names.
	if strings.ContainsAny(raw, "/@") || !geoip.ValidHost(host) {
		return Location{}, false
	}
	addrs, status := s.source.LookupHost(host)
	switch status {
	case geoip.StatusDisabled:
		return Location{}, false
	case geoip.StatusFound:
		if len(addrs) == 0 {
			return Location{Status: geoip.StatusFailed}, true
		}
	default:
		return Location{Status: status}, true
	}
	location := s.locate(pick(addrs))
	location.Resolved = make([]string, len(addrs))
	for i, addr := range addrs {
		location.Resolved[i] = addr.String()
	}
	return location, true
}

// locate looks up one IP address.
func (s *GeoService) locate(addr netip.Addr) Location {
	info, status := s.source.Lookup(addr)
	location := Location{Info: info, Status: status, IP: addr.String()}
	if status != geoip.StatusDisabled {
		location.Scope = geoip.ScopeOf(addr)
	}
	if status == geoip.StatusFailed {
		location.Error = s.source.Database().Error
	}
	return location
}

// pick is the address worth locating: the first public one, else the first.
func pick(addrs []netip.Addr) netip.Addr {
	for _, addr := range addrs {
		if geoip.Public(addr) {
			return addr
		}
	}
	return addrs[0]
}

// HostOf strips the port and brackets from an address.
func HostOf(s string) string {
	s = strings.TrimSpace(s)
	if host, _, err := net.SplitHostPort(s); err == nil {
		return host
	}
	return strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")
}

// Sources lists the databases IP location can use.
type Sources struct {
	Country        []string `json:"country"`
	ASN            []string `json:"asn"`
	DefaultCountry string   `json:"default_country"`
	DefaultASN     string   `json:"default_asn"`
	// MinUpdateInterval is the shortest update interval accepted, as a Go duration.
	MinUpdateInterval string `json:"min_update_interval"`
	// CacheDir is where the databases are downloaded.
	CacheDir string `json:"cache_dir,omitempty"`
}

// ListSources lists the country and autonomous system databases to choose from
// #route:"GET /sources"#
func (s *GeoService) ListSources() (sources *Sources, err error) {
	return &Sources{
		Country:           geoip.CountrySources(),
		ASN:               geoip.ASNSources(),
		DefaultCountry:    geoip.DefaultCountrySource,
		DefaultASN:        geoip.DefaultASNSource,
		MinUpdateInterval: geoip.MinUpdateInterval.String(),
		CacheDir:          s.source.Settings().CachePath,
	}, nil
}

// Status tells how far the databases are
// #route:"GET /status"#
func (s *GeoService) Status() (status *geoip.DatabaseStatus, err error) {
	db := s.source.Database()
	return &db, nil
}

// ParseAddr reads an IP address, with or without a port or brackets.
func ParseAddr(s string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(HostOf(s))
	if err != nil || addr.Zone() != "" && !addr.Is6() {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}
