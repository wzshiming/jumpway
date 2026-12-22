package diagnostics

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/wzshiming/jumpway/engine/api"
)

const (
	// DefaultLatencyURL answers 204 with no body, which a latency test measures the round trip of alone.
	DefaultLatencyURL = "https://www.gstatic.com/generate_204"
	// probeTimeout bounds one probe, the dial of its way included.
	probeTimeout = 10 * time.Second
	// maxBody bounds what a probe reads of a response.
	maxBody = 64 << 10
	// dnsRounds are how many names of their own a DNS test asks for, so that the resolvers a system or a DNS rotates
	// among show.
	dnsRounds = 3
	// probeAgent is the User-Agent of the latency and bandwidth probes: some speed test servers stall a request that
	// names Go's client or a browser, and serve one that names itself.
	probeAgent = "JumpWay"
)

// TraceURL answers the address the request came from as Cloudflare sees it, and where.
var TraceURL = "https://www.cloudflare.com/cdn-cgi/trace"

// IPURL answers the address the request came from, should TraceURL fail.
var IPURL = "https://api.ipify.org?format=json"

// DNSURL, with %s a name of its own, answers the address of the DNS server that resolved that name for the request,
// see dnsAnswer.
var DNSURL = "https://%s.edns.ip-api.com/json"

// DiagnosticsService tests the latency of the ways of the rules and the nodes, and what they leak. A test ends with the
// request that asked for it: a page stopped or closed leaves none running
// #path:"/diagnostics/"#
type DiagnosticsService struct {
	prober api.Prober
}

// NewDiagnosticsService returns the service that probes through prober.
func NewDiagnosticsService(prober api.Prober) *DiagnosticsService {
	return &DiagnosticsService{prober: prober}
}

// ListVias lists the rules and the nodes a probe can go through
// #route:"GET /vias"#
func (s *DiagnosticsService) ListVias() (vias *api.ProbeVias, err error) {
	v := s.prober.ProbeVias()
	return &v, nil
}

// LatencyRequest is a latency test of URL through Via.
type LatencyRequest struct {
	Via api.ProbeVia `json:"via"`
	// URL is what is asked for, an http or https URL; empty asks for DefaultLatencyURL.
	URL string `json:"url,omitempty"`
}

// Latency is how long one request took, in milliseconds from its start; each phase is 0 when it did not come.
type Latency struct {
	Via api.ProbeVia `json:"via"`
	URL string       `json:"url"`
	// Connect is when the connection to the host of URL was open, through every hop of the way.
	Connect float64 `json:"connect,omitempty"`
	// TLS is how long the TLS handshake with the host took, for https.
	TLS float64 `json:"tls,omitempty"`
	// FirstByte is when the first byte of the response came.
	FirstByte float64 `json:"first_byte,omitempty"`
	// Total is when the response was read, or the request failed.
	Total float64 `json:"total"`
	// Status is the HTTP status of the response; 0 when there was none.
	Status int `json:"status,omitempty"`
	// Error is why the request failed.
	Error string `json:"error,omitempty"`
}

// TestLatency measures a request through the way of a rule, a node or directly, on a connection of its own
// #route:"POST /latency"#
func (s *DiagnosticsService) TestLatency(ctx context.Context, request *LatencyRequest) (latency *Latency, err error) {
	if request == nil {
		return nil, errors.New("no latency test requested")
	}
	target := strings.TrimSpace(request.URL)
	if target == "" {
		target = DefaultLatencyURL
	}
	if err := checkURL(target); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	result := &Latency{Via: request.Via, URL: target}
	transport, err := s.prober.ProbeTransport(ctx, request.Via)
	if err != nil {
		result.Error = err.Error()
		return result, nil
	}
	var mu sync.Mutex
	start := time.Now()
	since := func() float64 { return float64(time.Since(start).Microseconds()) / 1000 }
	var tlsStart time.Time
	trace := &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) {
			mu.Lock()
			if result.Connect == 0 {
				result.Connect = since()
				// Over https the handshake follows the connection, which GotConn is told of only after it.
				if !tlsStart.IsZero() {
					result.Connect = float64(tlsStart.Sub(start).Microseconds()) / 1000
				}
			}
			mu.Unlock()
		},
		TLSHandshakeStart: func() {
			mu.Lock()
			tlsStart = time.Now()
			mu.Unlock()
		},
		TLSHandshakeDone: func(tls.ConnectionState, error) {
			mu.Lock()
			if !tlsStart.IsZero() {
				result.TLS = float64(time.Since(tlsStart).Microseconds()) / 1000
			}
			mu.Unlock()
		},
		GotFirstResponseByte: func() {
			mu.Lock()
			result.FirstByte = since()
			mu.Unlock()
		},
	}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("User-Agent", probeAgent)
	resp, err := transport.RoundTrip(req)
	if err == nil {
		_, err = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody))
		_ = resp.Body.Close()
		result.Status = resp.StatusCode
	}
	mu.Lock()
	defer mu.Unlock()
	result.Total = since()
	if err != nil {
		result.Error = probeError(ctx, err)
	}
	return result, nil
}

// checkURL fails for what is no http or https URL with a host.
func checkURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("url %q: %w", raw, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("url %q is no http or https URL", raw)
	}
	return nil
}

// probeError tells why a probe failed, a timeout by its bound.
func probeError(ctx context.Context, err error) string {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Sprintf("no answer within %s", probeTimeout)
	}
	return err.Error()
}

// ViaRequest names the way a probe goes through.
type ViaRequest struct {
	Via api.ProbeVia `json:"via"`
}

// ExitIP is the address the sites see the requests through a way come from.
type ExitIP struct {
	Via api.ProbeVia `json:"via"`
	// IP is the address; empty when no service answered.
	IP string `json:"ip,omitempty"`
	// Country is where Cloudflare places it, its ISO 3166-1 alpha-2 code, when it answered.
	Country string `json:"country,omitempty"`
	// Colo is the Cloudflare data center that answered, by the IATA code of its airport, near where the way leaves.
	Colo string `json:"colo,omitempty"`
	// Source is the service that answered.
	Source string `json:"source,omitempty"`
	// Error is why none answered.
	Error string `json:"error,omitempty"`
}

// TestExitIP tells the address the sites see the requests through the way of a rule, a node or directly come from
// #route:"POST /ip"#
func (s *DiagnosticsService) TestExitIP(ctx context.Context, request *ViaRequest) (exit *ExitIP, err error) {
	if request == nil {
		return nil, errors.New("no way to test")
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	result := &ExitIP{Via: request.Via}
	transport, err := s.prober.ProbeTransport(ctx, request.Via)
	if err != nil {
		result.Error = err.Error()
		return result, nil
	}
	body, err := fetch(ctx, transport, TraceURL, "")
	if err == nil {
		fields := traceFields(body)
		if fields["ip"] != "" {
			result.IP, result.Country, result.Colo, result.Source = fields["ip"], fields["loc"], fields["colo"], TraceURL
			return result, nil
		}
		err = errors.New("the answer holds no address")
	}
	traceErr := err
	if body, err = fetch(ctx, transport, IPURL, ""); err == nil {
		var answer struct {
			IP string `json:"ip"`
		}
		if err = json.Unmarshal(body, &answer); err == nil && answer.IP != "" {
			result.IP, result.Source = answer.IP, IPURL
			return result, nil
		}
		if err == nil {
			err = errors.New("the answer holds no address")
		}
	}
	result.Error = fmt.Sprintf("%s: %s; %s: %s", hostOf(TraceURL), probeError(ctx, traceErr), hostOf(IPURL), probeError(ctx, err))
	return result, nil
}

// traceFields reads the key=value lines of the answer of TraceURL.
func traceFields(body []byte) map[string]string {
	fields := map[string]string{}
	scanner := bufio.NewScanner(strings.NewReader(string(body)))
	for scanner.Scan() {
		if key, value, ok := strings.Cut(scanner.Text(), "="); ok {
			fields[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	return fields
}

// DNSServer is a DNS server seen resolving a name asked for through a way.
type DNSServer struct {
	// IP is its address, as the authoritative server of the name saw it.
	IP string `json:"ip"`
	// Geo is where and whose it is, as the service tells it.
	Geo string `json:"geo,omitempty"`
}

// DNSLeak are the DNS servers seen resolving the names asked for through a way. A server near this machine, of its
// ISP, where the requests go through a proxy afar, tells that the way leaks the domains it is asked for.
type DNSLeak struct {
	Via api.ProbeVia `json:"via"`
	// Servers are the DNS servers seen, each once, in the order they were.
	Servers []DNSServer `json:"servers"`
	// ClientSubnet is the network of the client, as EDNS Client Subnet told it the servers, when one did.
	ClientSubnet *DNSServer `json:"client_subnet,omitempty"`
	// Error is why no round answered.
	Error string `json:"error,omitempty"`
}

// dnsAnswer is the answer of DNSURL.
type dnsAnswer struct {
	DNS  *DNSServer `json:"dns"`
	EDNS *DNSServer `json:"edns"`
}

// TestDNSLeak tells the DNS servers that resolve the domains asked for through the way of a rule, a node or directly
// #route:"POST /dns"#
func (s *DiagnosticsService) TestDNSLeak(ctx context.Context, request *ViaRequest) (leak *DNSLeak, err error) {
	if request == nil {
		return nil, errors.New("no way to test")
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	result := &DNSLeak{Via: request.Via, Servers: []DNSServer{}}
	transport, err := s.prober.ProbeTransport(ctx, request.Via)
	if err != nil {
		result.Error = err.Error()
		return result, nil
	}
	answers := make([]dnsAnswer, dnsRounds)
	errs := make([]error, dnsRounds)
	var wg sync.WaitGroup
	for i := range dnsRounds {
		wg.Go(func() {
			body, err := fetch(ctx, transport, fmt.Sprintf(DNSURL, randomLabel()), "")
			if err == nil {
				err = json.Unmarshal(body, &answers[i])
			}
			errs[i] = err
		})
	}
	wg.Wait()
	seen := map[string]bool{}
	var failure error
	for i, answer := range answers {
		if errs[i] != nil {
			failure = errs[i]
			continue
		}
		if answer.DNS != nil && answer.DNS.IP != "" && !seen[answer.DNS.IP] {
			seen[answer.DNS.IP] = true
			result.Servers = append(result.Servers, *answer.DNS)
		}
		if answer.EDNS != nil && answer.EDNS.IP != "" && result.ClientSubnet == nil {
			result.ClientSubnet = answer.EDNS
		}
	}
	if len(result.Servers) == 0 {
		if failure == nil {
			failure = errors.New("the answers hold no DNS server")
		}
		result.Error = hostOf(DNSURL) + ": " + probeError(ctx, failure)
	}
	return result, nil
}

// randomLabel is a name no resolver has cached.
func randomLabel() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// fetch reads the body of a GET of target through transport, as agent asks for it when given.
func fetch(ctx context.Context, transport http.RoundTripper, target, agent string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cache-Control", "no-cache")
	if agent != "" {
		req.Header.Set("User-Agent", agent)
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	}
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("answered %s", resp.Status)
	}
	return body, nil
}

// hostOf is the host of a URL, %s of DNSURL left as it is.
func hostOf(raw string) string {
	if u, err := url.Parse(strings.ReplaceAll(raw, "%s", "x")); err == nil && u.Host != "" {
		return strings.Replace(u.Host, "x.", "*.", 1)
	}
	return raw
}
