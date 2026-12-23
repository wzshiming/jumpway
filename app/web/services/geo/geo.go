package geo

import (
	"errors"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"slices"
	"strings"

	"github.com/wzshiming/bored/client"
	boredconfig "github.com/wzshiming/bored/config"

	"github.com/wzshiming/jumpway/settings/config"
)

// maxAddresses bounds one request.
const maxAddresses = 512

// Source locates addresses by the runtime, see api.Inspector.
type Source interface {
	Locate(addresses []string) map[string]client.Located
	GeoIP() client.GeoIP
}

// GeoService tells where IP addresses are
// #path:"/geo/"#
type GeoService struct {
	source Source
	// dir is the config directory.
	dir string
}

// NewGeoService returns the service that locates addresses with source, the runtime of the config directory dir.
func NewGeoService(source Source, dir string) *GeoService {
	return &GeoService{source: source, dir: dir}
}

// Query lists the addresses to look up.
type Query struct {
	// Addresses are IP addresses or host names, optionally with a port
	// ("1.2.3.4:443", "[2001:db8::1]:443", "example.com:443").
	Addresses []string `json:"addresses"`
}

// Status says whether an address is located.
type Status string

const (
	// StatusFound means the answer is there; its fields are empty when the databases have no record of the address.
	StatusFound Status = "found"
	// StatusPending means it is being looked up, or no runtime runs to do so: ask again shortly, and less often in time.
	StatusPending Status = "pending"
	// StatusLocal means the address is not public, so it has no location.
	StatusLocal Status = "local"
	// StatusFailed means the databases could not be read, or a host name not be resolved.
	StatusFailed Status = "failed"
	// StatusDisabled means IP location is turned off.
	StatusDisabled Status = "disabled"
)

// Location is what is known of one address.
type Location struct {
	// Country is the ISO 3166-1 alpha-2 code of the country, empty when unknown.
	Country string `json:"country,omitempty"`
	// ASN is the number of the autonomous system, 0 when unknown.
	ASN uint32 `json:"asn,omitempty"`
	// Org is the organization of the autonomous system, empty when unknown.
	Org string `json:"org,omitempty"`
	// Status is "found", "pending" (ask again shortly), "local" (not a public address, see Scope),
	// "failed" (the databases, or for a host name the resolution, failed) or "disabled".
	Status Status `json:"status"`
	// Scope classifies IP: "public", "loopback", "private", "link-local", "shared", "multicast",
	// "unspecified" or "broadcast".
	Scope Scope `json:"scope,omitempty"`
	// IP is the address described. For a host name it is the address it resolved to on this
	// machine, the first public one if any.
	IP string `json:"ip,omitempty"`
	// Resolved lists every address a host name resolved to on this machine.
	Resolved []string `json:"resolved,omitempty"`
	// Names are the domain names of an IP address reverse DNS tells. Empty while they are being looked up.
	Names []string `json:"names,omitempty"`
	// NamesPending means reverse DNS has not answered yet: ask again shortly for more names.
	NamesPending bool `json:"names_pending,omitempty"`
	// Error is why the databases could not be read, or a host name not be resolved.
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
	hosts := make(map[string]string, len(query.Addresses))
	for _, raw := range query.Addresses {
		// URLs such as virtual://name are not host names.
		if host := HostOf(raw); !strings.ContainsAny(raw, "/@") {
			hosts[raw] = host
		}
	}
	located := s.source.Locate(slices.Compact(slices.Sorted(maps.Values(hosts))))
	result = &Result{Locations: make(map[string]Location, len(hosts))}
	for raw, host := range hosts {
		addr, isAddr := ParseAddr(host)
		known, ok := located[host]
		switch {
		case ok:
			result.Locations[raw] = locationOf(known, addr)
		case isAddr:
			result.Locations[raw] = Location{Status: StatusDisabled, IP: addr.String()}
		}
	}
	return result, nil
}

// locationOf is what the runtime knows of addr, or, when that is not valid, of a host name, with the scope of the address.
func locationOf(known client.Located, addr netip.Addr) Location {
	if !addr.IsValid() {
		addr, _ = netip.ParseAddr(known.IP)
	}
	location := Location{
		Country: known.Country, ASN: known.ASN, Org: known.Org, Status: Status(known.Status), Scope: ScopeOf(addr),
		Resolved: known.Resolved, Names: known.Names, Error: known.Error,
	}
	if addr.IsValid() {
		location.IP = addr.String()
	}
	switch location.Scope {
	case ScopePublic:
		location.NamesPending = known.NamesPending
	case ScopePrivate, ScopeShared:
		location.Status, location.NamesPending = StatusLocal, known.NamesPending
	case "":
	default:
		// Reverse DNS names no other.
		location.Status = StatusLocal
	}
	return location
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
	country, asn := databases()
	defaults := boredconfig.Default().GeoIP
	return &Sources{
		Country:           country,
		ASN:               asn,
		DefaultCountry:    defaults.Country,
		DefaultASN:        defaults.ASN,
		MinUpdateInterval: config.MinUpdateInterval.String(),
		CacheDir:          config.IPLocationDownloadDir(s.dir),
	}, nil
}

// Status tells how far the databases are
// #route:"GET /status"#
func (s *GeoService) Status() (status *client.GeoIP, err error) {
	return new(s.source.GeoIP()), nil
}

// ParseAddr reads an IP address, with or without a port or brackets.
func ParseAddr(s string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(HostOf(s))
	if err != nil || addr.Zone() != "" && !addr.Is6() {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}
