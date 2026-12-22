package diagnostics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/wzshiming/jumpway/engine/api"
)

// browserAgent is the User-Agent of the probes that ask the services made for browsers, some of which turn away a
// client that names no browser.
const browserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// ExitSource is a service that tells the address a request came from, and what it knows of it.
type ExitSource struct {
	// Name names the service in the answers.
	Name string
	// Region tells where the service is: "global" for one served from everywhere, else its area ("east-asia",
	// "southeast-asia", "south-west-asia", "oceania", "north-america", "south-america", "europe" or "africa"). The
	// routes of a rule commonly send the services of some regions directly and the others through a proxy: regions
	// seeing different addresses tells how the routes split.
	Region string
	// URL is what is asked for.
	URL string
	// Parse reads the answer into exit.
	Parse func(body []byte, exit *SourceExit) error
}

// ExitSources are the services POST /exits asks, in the order it answers them.
var ExitSources = []ExitSource{
	{Name: "cloudflare", Region: "global", URL: "https://www.cloudflare.com/cdn-cgi/trace", Parse: func(body []byte, exit *SourceExit) error {
		fields := traceFields(body)
		exit.IP, exit.Country = fields["ip"], fields["loc"]
		return nil
	}},
	{Name: "ipinfo", Region: "north-america", URL: "https://ipinfo.io/json", Parse: func(body []byte, exit *SourceExit) error {
		var answer struct{ IP, Country, Region, City, Org string }
		if err := json.Unmarshal(body, &answer); err != nil {
			return err
		}
		exit.IP, exit.Country, exit.Location, exit.Org = answer.IP, answer.Country, joinPlace(answer.City, answer.Region), answer.Org
		return nil
	}},
	{Name: "ip.sb", Region: "global", URL: "https://api.ip.sb/geoip", Parse: func(body []byte, exit *SourceExit) error {
		var answer struct {
			IP          string `json:"ip"`
			CountryCode string `json:"country_code"`
			Region      string `json:"region"`
			City        string `json:"city"`
			ISP         string `json:"isp"`
			ASN         int    `json:"asn"`
		}
		if err := json.Unmarshal(body, &answer); err != nil {
			return err
		}
		exit.IP, exit.Country, exit.Location, exit.Org = answer.IP, answer.CountryCode, joinPlace(answer.City, answer.Region), answer.ISP
		if answer.ASN != 0 {
			exit.Org = strings.TrimSpace(fmt.Sprintf("AS%d %s", answer.ASN, answer.ISP))
		}
		return nil
	}},
	{Name: "ident.me", Region: "europe", URL: "https://ident.me/json", Parse: func(body []byte, exit *SourceExit) error {
		var answer struct {
			IP   string `json:"ip"`
			CC   string `json:"cc"`
			City string `json:"city"`
			ASN  int    `json:"asn"`
			ASO  string `json:"aso"`
		}
		if err := json.Unmarshal(body, &answer); err != nil {
			return err
		}
		exit.IP, exit.Country, exit.Location, exit.Org = answer.IP, answer.CC, answer.City, answer.ASO
		if answer.ASN != 0 {
			exit.Org = strings.TrimSpace(fmt.Sprintf("AS%d %s", answer.ASN, answer.ASO))
		}
		return nil
	}},
	{Name: "yandex", Region: "europe", URL: "https://yandex.ru/internet/api/v0/ip", Parse: func(body []byte, exit *SourceExit) error {
		return json.Unmarshal(body, &exit.IP)
	}},
	{Name: "inet-ip.info", Region: "east-asia", URL: "https://inet-ip.info/json", Parse: func(body []byte, exit *SourceExit) error {
		var answer struct {
			IPAddress string `json:"ipAddress"`
			ASN       struct {
				AutonomousSystemNumber       int
				AutonomousSystemOrganization string
			} `json:"asn"`
		}
		if err := json.Unmarshal(body, &answer); err != nil {
			return err
		}
		exit.IP, exit.Org = answer.IPAddress, answer.ASN.AutonomousSystemOrganization
		if n := answer.ASN.AutonomousSystemNumber; n != 0 {
			exit.Org = strings.TrimSpace(fmt.Sprintf("AS%d %s", n, exit.Org))
		}
		return nil
	}},
	{Name: "ip.pe.kr", Region: "east-asia", URL: "https://api.ip.pe.kr/json/", Parse: func(body []byte, exit *SourceExit) error {
		var answer struct {
			IP          string `json:"ip"`
			CountryCode string `json:"country_code"`
		}
		if err := json.Unmarshal(body, &answer); err != nil {
			return err
		}
		exit.IP, exit.Country = answer.IP, answer.CountryCode
		return nil
	}},
	{Name: "zxinc", Region: "east-asia", URL: "https://ip.zxinc.org/api.php?type=json", Parse: func(body []byte, exit *SourceExit) error {
		var answer struct {
			Data struct {
				MyIP    string `json:"myip"`
				Country string `json:"country"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &answer); err != nil {
			return err
		}
		exit.IP, exit.Location = answer.Data.MyIP, answer.Data.Country
		return nil
	}},
	{Name: "bilibili", Region: "east-asia", URL: "https://api.live.bilibili.com/xlive/web-room/v1/index/getIpInfo", Parse: func(body []byte, exit *SourceExit) error {
		var answer struct {
			Code int `json:"code"`
			Data struct{ Addr, Country, Province, City, ISP string }
		}
		if err := json.Unmarshal(body, &answer); err != nil {
			return err
		}
		if answer.Code != 0 {
			return fmt.Errorf("answered code %d", answer.Code)
		}
		exit.IP, exit.Location, exit.Org = answer.Data.Addr, joinPlace(answer.Data.Country, answer.Data.Province, answer.Data.City), answer.Data.ISP
		return nil
	}},
	{Name: "ipip", Region: "east-asia", URL: "https://myip.ipip.net/json", Parse: func(body []byte, exit *SourceExit) error {
		var answer struct {
			Ret  string `json:"ret"`
			Data struct {
				IP       string   `json:"ip"`
				Location []string `json:"location"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &answer); err != nil {
			return err
		}
		exit.IP = answer.Data.IP
		if n := len(answer.Data.Location); n > 0 {
			exit.Location = joinPlace(answer.Data.Location[:min(n, 3)]...)
			if n > 4 {
				exit.Org = answer.Data.Location[4]
			}
		}
		return nil
	}},
	vultrExit("southeast-asia", "sgp"),
	vultrExit("south-west-asia", "bom-in"),
	vultrExit("south-west-asia", "tlv-il"),
	vultrExit("oceania", "syd-au"),
	vultrExit("south-america", "sao-br"),
	vultrExit("africa", "jnb-za"),
}

// vultrExit is the looking glass of a Vultr data center, a page that shows the address it is asked from: Vultr has
// one in the areas that have no address service of their own.
func vultrExit(region, zone string) ExitSource {
	return ExitSource{Name: "vultr-" + zone, Region: region, URL: "https://" + zone + "-ping.vultr.com/", Parse: func(body []byte, exit *SourceExit) error {
		found := vultrUserIP.FindSubmatch(body)
		if found == nil {
			return errors.New("the page shows no address")
		}
		exit.IP = string(found[1])
		return nil
	}}
}

var vultrUserIP = regexp.MustCompile(`id="userip">\s*([0-9A-Fa-f.:]+)\s*<`)

// joinPlace joins the names of a place, from the widest, leaving out the empty and the repeated.
func joinPlace(names ...string) string {
	var out []string
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name != "" && (len(out) == 0 || out[len(out)-1] != name) {
			out = append(out, name)
		}
	}
	return strings.Join(out, " ")
}

// SourceExit is the address one service saw a request through a way come from.
type SourceExit struct {
	// Source is the name of the service.
	Source string `json:"source"`
	// Region is where the service is, see ExitSource.
	Region string `json:"region,omitempty"`
	IP     string `json:"ip,omitempty"`
	// Country is its ISO 3166-1 alpha-2 code, when the service tells it.
	Country string `json:"country,omitempty"`
	// Location is the place, as the service names it.
	Location string `json:"location,omitempty"`
	// Org is the network the address is of, its ISP or its AS, as the service names it.
	Org string `json:"org,omitempty"`
	// Error is why the service did not answer.
	Error string `json:"error,omitempty"`
}

// Exits are the addresses the services saw the requests through a way come from.
type Exits struct {
	Via     api.ProbeVia `json:"via"`
	Sources []SourceExit `json:"sources"`
	// Error is why no service could be asked.
	Error string `json:"error,omitempty"`
}

// ExitsRequest names the way the services are asked through, and the regions whose services to ask.
type ExitsRequest struct {
	Via api.ProbeVia `json:"via"`
	// Regions are the regions of ExitSource to ask; empty asks them all.
	Regions []string `json:"regions,omitempty"`
}

// TestExits asks several services, each in another region of the world, the address the requests through the way of a rule,
// a node or directly come from: through a rule whose routes split, they see different ones
// #route:"POST /exits"#
func (s *DiagnosticsService) TestExits(ctx context.Context, request *ExitsRequest) (exits *Exits, err error) {
	if request == nil {
		return nil, errors.New("no way to test")
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	result := &Exits{Via: request.Via, Sources: []SourceExit{}}
	transport, err := s.prober.ProbeTransport(ctx, request.Via)
	if err != nil {
		result.Error = err.Error()
		return result, nil
	}
	sources := ExitSources
	if len(request.Regions) > 0 {
		sources = nil
		for _, source := range ExitSources {
			if slices.Contains(request.Regions, source.Region) {
				sources = append(sources, source)
			}
		}
	}
	result.Sources = make([]SourceExit, len(sources))
	var wg sync.WaitGroup
	for i, source := range sources {
		wg.Go(func() {
			exit := &result.Sources[i]
			exit.Source, exit.Region = source.Name, source.Region
			body, err := fetch(ctx, transport, source.URL, browserAgent)
			if err == nil {
				err = source.Parse(body, exit)
			}
			if err == nil {
				// A service behind a forwarder of its own may answer the address of that, which tells nothing.
				if addr, perr := netip.ParseAddr(exit.IP); perr != nil {
					err = errors.New("the answer holds no address")
				} else if addr.IsLoopback() || addr.IsPrivate() || addr.IsUnspecified() {
					err = fmt.Errorf("the answer holds the address %s, which is not public", addr)
				}
			}
			if err != nil {
				*exit = SourceExit{Source: source.Name, Region: source.Region, Error: probeError(ctx, err)}
			}
		})
	}
	wg.Wait()
	return result, nil
}

// IPv6URL answers, over IPv6 alone, the address the request came from.
var IPv6URL = "https://api6.ipify.org?format=json"

// IPv6 is the IPv6 address the requests through a way come from, when the way reaches IPv6.
type IPv6 struct {
	Via api.ProbeVia `json:"via"`
	// IP is the address; empty when the way reached no IPv6 host.
	IP string `json:"ip,omitempty"`
	// Error is why the way reached no IPv6 host.
	Error string `json:"error,omitempty"`
}

// TestIPv6 tells whether the way of a rule, a node or directly reaches a host that has an IPv6 address alone, and
// the address it then comes from
// #route:"POST /ipv6"#
func (s *DiagnosticsService) TestIPv6(ctx context.Context, request *ViaRequest) (ipv6 *IPv6, err error) {
	if request == nil {
		return nil, errors.New("no way to test")
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	result := &IPv6{Via: request.Via}
	transport, err := s.prober.ProbeTransport(ctx, request.Via)
	if err != nil {
		result.Error = err.Error()
		return result, nil
	}
	body, err := fetch(ctx, transport, IPv6URL, "")
	if err == nil {
		var answer struct {
			IP string `json:"ip"`
		}
		if err = json.Unmarshal(body, &answer); err == nil && answer.IP == "" {
			err = errors.New("the answer holds no address")
		}
		result.IP = answer.IP
	}
	if err != nil {
		result.IP, result.Error = "", hostOf(IPv6URL)+": "+probeError(ctx, err)
	}
	return result, nil
}
