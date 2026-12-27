package traffic

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/wzshiming/bored/client"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/translate"
)

// fakeNames are those of the rule office, which the captures run by, whose second route hands off to the rule home:
//
//	office  hop 0; routes: 0 by hop 2 of the runtime; 1 to home, whose only hop is 1 of the runtime
//	home    hop 0; routes: 0, 1
type fakeNames struct{}

func (fakeNames) Rules() []string { return []string{"office", "idle", "home"} }

func (fakeNames) Entry(name string) (translate.Entry, bool) {
	entry, ok := map[string]translate.Entry{
		"rule office":          {Kind: translate.KindProxy, Rule: "office"},
		"home":                 {Kind: translate.KindForward, Rule: "home"},
		"tun":                  {Kind: translate.KindTUN, Rule: "office"},
		"tproxy":               {Kind: translate.KindTPROXY, Rule: "office"},
		"jumpway-probe-direct": {Kind: translate.KindProbe},
	}[name]
	return entry, ok
}

func (fakeNames) Hop(entry, way string, index int) (translate.Owner, bool) {
	owners := []translate.Owner{{Rule: "home", Way: way, Index: 0}}
	if entry != "home" {
		owners = []translate.Owner{{Rule: "office", Way: way, Index: 0}, {Rule: "home", Way: way, Index: 0}, {Rule: "office", Way: way, Index: 1}}
	}
	if way != "forward" || index >= len(owners) {
		return translate.Owner{}, false
	}
	return owners[index], true
}

func (fakeNames) Route(entry, path string) (rule, route string, handoffs []api.RouteHandoff) {
	if entry == "home" {
		return "home", path, nil
	}
	rest, ok := strings.CutPrefix(path, "1.")
	switch {
	case !ok:
		return "office", path, nil
	case rest == "*":
		return "office", "1", []api.RouteHandoff{{Rule: "home", Path: []int{}}}
	}
	return "office", "1", []api.RouteHandoff{{Rule: "home", Path: []int{int(rest[0] - '0')}}}
}

func (fakeNames) URL(redacted string) string {
	return strings.Replace(redacted, "http://home", "http://home?key=~/k", 1)
}

// fakeRuntime answers what it holds, and counts the questions.
type fakeRuntime struct {
	mu                        sync.Mutex
	text                      string
	live                      []client.Connection
	err                       error
	scrapes, listings, resets int
	families                  []string
	disconnected              uint64
	during                    func()
}

func (f *fakeRuntime) Metrics(_ context.Context, families ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.scrapes++
	f.families = families
	if f.during != nil {
		f.during()
	}
	return []byte(f.text), f.err
}

func (f *fakeRuntime) Connections(context.Context, string) ([]client.Connection, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listings++
	return f.live, f.err
}

func (f *fakeRuntime) Disconnect(_ context.Context, id uint64) error {
	f.disconnected = id
	return f.err
}

func (f *fakeRuntime) Reset(context.Context) error {
	f.resets++
	return f.err
}

// series is the text of all that the runtime counts by one label set, whose numbers are all told by n.
func series(level, labels string, n int) string {
	var text strings.Builder
	for i, direction := range []string{"up", "down"} {
		for name, value := range map[string]int{
			"bytes_total": n + i, "bandwidth_bytes_per_second": 10*n + i, "peak_bandwidth_bytes_per_second": 100*n + i,
			"last_transfer_timestamp_seconds": 1000*n + i,
		} {
			fmt.Fprintf(&text, "bored_%s_%s{%s,direction=%q} %d\n", level, name, labels, direction, value)
		}
	}
	for name, value := range map[string]float64{
		"connections_total": float64(2 * n), "active_connections": float64(n), "dials_total": float64(3 * n), "dial_failures_total": float64(n),
		"last_dial_duration_seconds": float64(n) / 100, "last_activity_timestamp_seconds": float64(1000*n) + 0.25,
	} {
		fmt.Fprintf(&text, "bored_%s_%s{%s} %v\n", level, name, labels, value)
	}
	fmt.Fprintf(&text, "bored_%s_dial_duration_seconds_sum{%s} %v\nbored_%s_dial_duration_seconds_count{%s} %d\n", level, labels, float64(n)/10, level, labels, 2*n)
	return text.String()
}

// typed puts the lines of a family together after its type, as the format wants them.
func typed(text string) string {
	kinds := map[string]string{"_total": "counter", "dial_duration_seconds_sum": "summary", "dial_duration_seconds_count": "summary"}
	families := map[string][]string{}
	kindOf := map[string]string{}
	for line := range strings.Lines(text) {
		name, _, _ := strings.Cut(strings.Fields(line)[0], "{")
		kind := "gauge"
		for suffix, of := range kinds {
			if strings.HasSuffix(name, suffix) && !strings.Contains(name, "last_dial") {
				kind = of
			}
		}
		if kind == "summary" {
			name = strings.TrimSuffix(strings.TrimSuffix(name, "_sum"), "_count")
		}
		families[name], kindOf[name] = append(families[name], line), kind
	}
	var result strings.Builder
	for name, lines := range families {
		fmt.Fprintf(&result, "# TYPE %s %s\n%s", name, kindOf[name], strings.Join(lines, ""))
	}
	return result.String()
}

const sinceLine = "bored_stats_reset_timestamp_seconds 1.7e+09\n"

// recorded is of office with the TUN and TPROXY, a probe and an entry that is not known.
func recorded() string {
	text := sinceLine +
		"bored_rule_info{rule=\"tun\",address=\"\",target=\"\",tun=\"jumpway0\",tproxy=\"\"} 1\n" +
		"bored_rule_info{rule=\"tproxy\",address=\"\",target=\"\",tun=\"\",tproxy=\"nftables\"} 1\n" +
		"bored_rule_targets_evicted_total{rule=\"rule office\"} 1\nbored_rule_targets_evicted_total{rule=\"tun\"} 2\n"
	for i, entry := range []string{"rule office", "tun", "tproxy", "home", "jumpway-probe-direct", "unknown"} {
		text += series("rule", fmt.Sprintf("rule=%q", entry), i+1)
		text += series("target", fmt.Sprintf(`rule=%q,network="tcp",target="192.0.2.1:443",via=""`, entry), i+1)
	}
	text += "bored_target_info{rule=\"tun\",network=\"tcp\",target=\"192.0.2.1:443\",via=\"\",host=\"named.example\"} 1\n"
	hop := func(entry string, index int, url, parent string, n int) {
		labels := fmt.Sprintf("rule=%q,way=\"forward\",hop=\"%d\",url=%q", entry, index, url)
		text += series("hop", labels, n) + fmt.Sprintf("bored_hop_info{%s,parent=%q} 1\n", labels, parent)
	}
	for i, entry := range []string{"rule office", "tun"} {
		hop(entry, 0, "ssh://a", "local", 1+i)
		hop(entry, 0, "ssh://b", "local", 3+i)
		hop(entry, 1, "http://home", "local", 1+i)
		hop(entry, 2, `http://q"\c`, "0", 1+i)
		for j, path := range []string{"*", "0", "1.0", "1.*"} {
			text += series("route", fmt.Sprintf("rule=%q,route=%q", entry, path), 1+i+j)
		}
	}
	hop("home", 0, "http://home", "local", 10)
	text += series("route", `rule="home",route="0"`, 10)
	return typed(text)
}

func newTestSource(r Runtime) *Source {
	s := NewSource()
	s.addresses = func(device string) []netip.Addr {
		if device != "jumpway0" {
			return nil
		}
		return []netip.Addr{netip.MustParseAddr("198.18.0.1")}
	}
	if r != nil {
		s.use(r, fakeNames{})
	}
	return s
}

// TestSnapshot reads the statistics of a rule whose captures are entries of their own, and which hands off to another.
func TestSnapshot(t *testing.T) {
	route, other := "1.0", "0"
	runtime := &fakeRuntime{text: recorded(), live: []client.Connection{
		{Rule: "tun", ID: 7, Network: "udp", Client: "[::ffff:198.18.0.1]:5000", Target: "192.0.2.1:443", Host: "named.example", Path: []client.Hop{{Index: 1, URL: "http://home"}}, Route: &route, Process: &client.Process{PID: 3, Name: "curl"}, Stats: client.Stats{Up: 5}},
		{Rule: "rule office", ID: 2, Network: "udp", Client: "127.0.0.1:4000", Target: "a.example:1", Path: []client.Hop{{Index: 2}, {Index: 0, Dialed: true}}, Route: &other},
		{Rule: "jumpway-probe-direct", ID: 3, Client: "127.0.0.1:4001"},
		{Rule: "unknown", ID: 4, Client: "127.0.0.1:4002"},
		{Rule: "home", ID: 5, Client: "pipe"},
	}}
	s := newTestSource(runtime)
	snapshot := s.Snapshot()
	if want := time.Unix(1.7e9, 0); snapshot.Since != want.Format(time.RFC3339) || !s.Since().Equal(want) {
		t.Errorf("since %s, %s", snapshot.Since, s.Since())
	}
	if len(snapshot.Rules) != 2 || snapshot.Rules[0].Name != "office" || snapshot.Rules[1].Name != "home" {
		t.Fatalf("rules %+v", snapshot.Rules)
	}
	office, home := snapshot.Rules[0], snapshot.Rules[1]

	// Those of the entries 1, 2 and 3 together: the last dial is that of the last active.
	want := Stats{
		Up: 6, Down: 9, RateUp: 60, RateDown: 63, PeakRateUp: 300, PeakRateDown: 301, Active: 6, Total: 12, Dials: 18, DialFailures: 6,
		LatencyMs: 30, AvgLatencyMs: 50, LastActive: "1970-01-01T00:50:00.25Z", LastUp: "1970-01-01T00:50:00Z", LastDown: "1970-01-01T00:50:01Z",
	}
	if got := office.Stats; !closeTo(got, want) {
		t.Errorf("stats %+v, want %+v", got, want)
	}
	if office.TargetsEvicted != 3 || len(office.Targets) != 1 || !closeTo(office.Targets[0].Stats, want) || office.Targets[0].Host != "named.example" {
		t.Errorf("evicted %d, targets %+v", office.TargetsEvicted, office.Targets)
	}
	if home.Stats.Up != 4 || home.TargetsEvicted != 0 || home.Listen == nil || home.Connections == nil {
		t.Errorf("home %+v", home)
	}

	if len(office.Forward) != 2 || len(home.Forward) != 1 {
		t.Fatalf("hops %+v, %+v", office.Forward, home.Forward)
	}
	first, second := office.Forward[0], office.Forward[1]
	if first.Index != 0 || first.ParentIndex != -1 || first.Stats.Up != 1+2+3+4 || len(first.URLs) != 2 || first.URLs[0].URL != "ssh://a" || first.URLs[0].Stats.Up != 3 || first.URLs[1].Stats.Up != 7 {
		t.Errorf("the first hop %+v", first)
	}
	if second.Index != 1 || second.ParentIndex != 0 || second.URLs[0].URL != `http://q"\c` {
		t.Errorf("the hop of a route %+v", second)
	}
	if hop := home.Forward[0]; hop.Index != 0 || hop.ParentIndex != -1 || len(hop.URLs) != 1 || hop.URLs[0].URL != "http://home?key=~/k" || hop.Stats.Up != 10+1+2 {
		t.Errorf("the hop of the other rule %+v", hop)
	}

	routes := func(rule RuleStats) map[string]int64 {
		up := map[string]int64{}
		for _, route := range rule.Routes {
			up[route.Path] = route.Stats.Up
		}
		return up
	}
	if got, want := routes(office), map[string]int64{"*": 3, "0": 5, "1": 7 + 9}; !reflect.DeepEqual(got, want) {
		t.Errorf("routes %v, want %v", got, want)
	}
	if got, want := routes(home), map[string]int64{"0": 10 + 7, "*": 9}; !reflect.DeepEqual(got, want) {
		t.Errorf("routes of the other rule %v, want %v", got, want)
	}

	if len(office.Connections) != 2 || len(home.Connections) != 1 {
		t.Fatalf("connections %+v, %+v", office.Connections, home.Connections)
	}
	own, handed := office.Connections[0], office.Connections[1]
	if own.ID != 2 || own.Path[0].Index != 1 || own.Path[1] != (PathHop{Index: 0, Dialed: true}) || *own.Route != "0" || own.Process != nil {
		t.Errorf("connection %+v", own)
	}
	// The hops of the other rule come after the two of office.
	if handed.ID != 7 || handed.Path[0] != (PathHop{Index: 3, URL: "http://home?key=~/k"}) || *handed.Route != "1" || *handed.Process != (Process{PID: 3, Name: "curl"}) || handed.Stats.Up != 5 {
		t.Errorf("connection handed off %+v", handed)
	}

	clients := []LiveClient{
		{ID: 2, Rule: "office", Network: "tcp", Client: netip.MustParseAddrPort("127.0.0.1:4000"), Target: "a.example:1"},
		{ID: 7, Rule: "office", Network: "udp", Client: netip.MustParseAddrPort("198.18.0.1:5000"), Target: "192.0.2.1:443"},
	}
	if got := s.LiveClients(); !reflect.DeepEqual(got, clients) {
		t.Errorf("LiveClients() = %+v", got)
	}
	if got := s.TUNAddresses(); len(got) != 1 {
		t.Errorf("TUNAddresses() = %v", got)
	}
	if got := s.Hosts([]netip.Addr{netip.MustParseAddr("::ffff:192.0.2.1"), netip.MustParseAddr("192.0.2.2")}); !reflect.DeepEqual(got, []string{"named.example", ""}) {
		t.Errorf("Hosts() = %q", got)
	}
	summary := s.Summary()
	if summary.Since != snapshot.Since || len(summary.Rules) != 2 || summary.Rules[0].Name != "office" || !closeTo(summary.Rules[0].Stats, want) {
		t.Errorf("Summary() = %+v", summary)
	}
	if runtime.scrapes != 1 || runtime.listings != 1 {
		t.Errorf("all of that asked for the metrics %d and the connections %d times", runtime.scrapes, runtime.listings)
	}
}

// closeTo tells whether got is want, but for the rounding of the latencies.
func closeTo(got, want Stats) bool {
	near := func(a, b float64) bool { return a-b < 1e-6 && b-a < 1e-6 }
	latencies := near(got.LatencyMs, want.LatencyMs) && near(got.AvgLatencyMs, want.AvgLatencyMs)
	got.LatencyMs, got.AvgLatencyMs = want.LatencyMs, want.AvgLatencyMs
	return latencies && got == want
}

// TestReuse has several ask within a second, and after it.
func TestReuse(t *testing.T) {
	runtime := &fakeRuntime{text: recorded()}
	s := newTestSource(runtime)
	now := time.Unix(1.8e9, 0)
	s.now = func() time.Time { return now }

	s.Summary()
	if runtime.scrapes != 1 || !reflect.DeepEqual(runtime.families, summaryFamilies) {
		t.Fatalf("a summary asked %d times, for %v", runtime.scrapes, runtime.families)
	}
	if rules := s.Snapshot().Rules; len(rules) != 2 || len(rules[1].Targets) == 0 || runtime.scrapes != 2 {
		t.Errorf("a snapshot after a summary, of %d scrapes: %+v", runtime.scrapes, rules)
	}
	var group sync.WaitGroup
	now = now.Add(time.Second)
	for range 8 {
		group.Go(func() { s.Snapshot(); s.Summary(); s.LiveClients(); s.Since() })
	}
	group.Wait()
	if runtime.scrapes != 3 || runtime.listings != 2 {
		t.Errorf("a second later, %d scrapes and %d listings", runtime.scrapes, runtime.listings)
	}

	// A failure is not asked again at once either, and leaves when the statistics began.
	runtime.err = errors.New("gone")
	now = now.Add(time.Second)
	for range 3 {
		if snapshot := s.Snapshot(); snapshot.Rules == nil || len(snapshot.Rules) != 0 || snapshot.Since == "" {
			t.Errorf("of a runtime that fails, %+v", snapshot)
		}
		if summary := s.Summary(); summary.Rules == nil || len(summary.Rules) != 0 || summary.Since == "" {
			t.Errorf("of a runtime that fails, %+v", summary)
		}
	}
	if runtime.scrapes != 4 || len(s.LiveClients()) != 0 || s.TUNAddresses() != nil {
		t.Errorf("a runtime that fails was asked %d times", runtime.scrapes-3)
	}
}

// TestActions has a reset and a disconnect make the next answer a new one.
func TestActions(t *testing.T) {
	runtime := &fakeRuntime{text: recorded()}
	s := newTestSource(runtime)
	s.now = func() time.Time { return time.Unix(1.8e9, 0) }
	s.Snapshot()
	s.Reset()
	s.Snapshot()
	if runtime.resets != 1 || runtime.scrapes != 2 {
		t.Errorf("%d resets, %d scrapes", runtime.resets, runtime.scrapes)
	}
	if err := s.Disconnect(9); err != nil || runtime.disconnected != 9 {
		t.Errorf("Disconnect() = %v, of %d", err, runtime.disconnected)
	}
	s.Snapshot()
	if runtime.listings != 3 {
		t.Errorf("%d listings", runtime.listings)
	}
	runtime.err = &client.Error{Code: 404, Message: "connection 9 not found"}
	if err := s.Disconnect(9); err == nil || err.Error() != "connection 9 not found" {
		t.Errorf("Disconnect() of none = %v", err)
	}
}

// TestPeaks pins the peak of a sum, which the runtime does not tell, and that it is forgotten once the statistics begin
// anew, as a runtime that started again has them, whose counters went back.
func TestPeaks(t *testing.T) {
	text := func(since string, rate int) string {
		text := "bored_stats_reset_timestamp_seconds " + since + "\n"
		for _, entry := range []string{"rule office", "tun"} {
			text += fmt.Sprintf("bored_rule_bytes_total{rule=%q,direction=\"up\"} %d\n", entry, rate)
			text += fmt.Sprintf("bored_rule_bandwidth_bytes_per_second{rule=%q,direction=\"up\"} %d\n", entry, rate)
			text += fmt.Sprintf("bored_rule_peak_bandwidth_bytes_per_second{rule=%q,direction=\"up\"} %d\n", entry, rate)
		}
		return typed(text)
	}
	runtime := &fakeRuntime{}
	s := newTestSource(runtime)
	for _, step := range []struct {
		since          string
		rate           int
		up, rates, top int64
	}{
		{"1.7e+09", 100, 200, 200, 200},
		{"1.7e+09", 10, 20, 20, 200},
		{"1.7000001e+09", 5, 10, 10, 10},
	} {
		runtime.text = text(step.since, step.rate)
		s.stale()
		if got := s.Summary().Rules[0].Stats; got.Up != step.up || got.RateUp != step.rates || got.PeakRateUp != step.top {
			t.Errorf("%+v: %+v", step, got)
		}
	}
}

// TestNothingRuns asks a Source without a runtime.
func TestNothingRuns(t *testing.T) {
	s := newTestSource(nil)
	s.Reset()
	check := func(since string) {
		t.Helper()
		if snapshot := s.Snapshot(); snapshot.Rules == nil || len(snapshot.Rules) != 0 || snapshot.Since != since {
			t.Errorf("Snapshot() = %+v", snapshot)
		}
		if summary := s.Summary(); summary.Rules == nil || len(summary.Rules) != 0 || summary.Since != since {
			t.Errorf("Summary() = %+v", summary)
		}
		if err := s.Disconnect(1); err == nil {
			t.Error("Disconnect() closed a connection of nothing")
		}
		if len(s.LiveClients()) != 0 || len(s.TUNAddresses()) != 0 || len(s.Hosts(make([]netip.Addr, 2))) != 2 {
			t.Error("nothing told something")
		}
	}
	check("")
	if !s.Since().IsZero() {
		t.Errorf("Since() = %s", s.Since())
	}
	s.use(&fakeRuntime{text: recorded()}, fakeNames{})
	since := s.Snapshot().Since
	if since == "" {
		t.Fatal("no since")
	}
	s.Use(nil, nil)
	check(since)
}

// TestUseMeanwhile replaces the runtime while it answers: what it told is not taken for that of the next.
func TestUseMeanwhile(t *testing.T) {
	next := &fakeRuntime{text: typed(sinceLine + series("rule", `rule="home"`, 1))}
	var s *Source
	s = newTestSource(&fakeRuntime{text: recorded(), during: func() { s.use(next, fakeNames{}) }})
	if rules := s.Summary().Rules; len(rules) != 1 || rules[0].Name != "home" || next.scrapes != 1 {
		t.Errorf("after %d scrapes of the next, %+v", next.scrapes, rules)
	}
}

// TestHungRuntime bounds how long a runtime that does not answer is waited for.
func TestHungRuntime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newTestSource(hung{})
		start := time.Now()
		s.Summary()
		if took := time.Since(start); took != callTimeout {
			t.Errorf("waited %s", took)
		}
	})
}

type hung struct{ Runtime }

func (hung) Metrics(ctx context.Context, _ ...string) ([]byte, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// TestTargetHosts has the metrics alone tell the name of a target, whose connections are closed.
func TestTargetHosts(t *testing.T) {
	const tun = `rule="tun",network="tcp",target="192.0.2.1:443",via="http://home"`
	const own = `rule="rule office",network="udp",target="192.0.2.2:53",via=""`
	s := newTestSource(&fakeRuntime{text: typed(sinceLine + series("rule", `rule="tun"`, 1) + series("target", tun, 1) + series("target", own, 2) +
		"bored_target_info{" + tun + ",host=\"named.example\"} 1\n" +
		`bored_target_info{rule="unknown",network="udp",target="192.0.2.2:53",via="",host="other.example"} 1` + "\n")})
	got := map[string]string{}
	for _, target := range s.Snapshot().Rules[0].Targets {
		got[target.Address+" "+target.Via] = target.Host
	}
	if want := map[string]string{"192.0.2.1:443 http://home?key=~/k": "named.example", "192.0.2.2:53 ": ""}; !reflect.DeepEqual(got, want) {
		t.Errorf("the targets are named %q, want %q", got, want)
	}
	if names := s.Hosts([]netip.Addr{netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.2")}); !reflect.DeepEqual(names, []string{"named.example", ""}) {
		t.Errorf("Hosts() = %q", names)
	}
}

func TestHosts(t *testing.T) {
	var h hosts
	address := func(i int) netip.Addr { return netip.AddrFrom4([4]byte{10, byte(i >> 16), byte(i >> 8), byte(i)}) }
	for i := range 2*maxHosts + 1 {
		h.learn(netip.AddrPortFrom(address(i), 80).String(), fmt.Sprint(i))
	}
	h.learn("a.example:80", "a.example")
	if h.lookup(address(0)) != "" || h.lookup(address(maxHosts)) != fmt.Sprint(maxHosts) || h.lookup(address(2*maxHosts)) != fmt.Sprint(2*maxHosts) {
		t.Error("the oldest generation alone is to be forgotten")
	}
	if got := len(h.current) + len(h.previous); got != maxHosts+1 {
		t.Errorf("holds %d addresses", got)
	}
	h.learn("10.0.0.1:443", "again")
	h.learn("10.0.0.1:443", "")
	if got := h.lookup(netip.MustParseAddr("10.0.0.1")); got != "again" {
		t.Errorf("the name is %q", got)
	}
}
