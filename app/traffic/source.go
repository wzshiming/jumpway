package traffic

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"sync"
	"time"

	"github.com/wzshiming/bored/client"

	"github.com/wzshiming/jumpway/app/boredapi"
	"github.com/wzshiming/jumpway/app/translate"
	"github.com/wzshiming/jumpway/log"
)

// Runtime is what a Source reads; a boredapi.Client is one.
type Runtime interface {
	Metrics(ctx context.Context, families ...string) ([]byte, error)
	Connections(ctx context.Context, rule string) ([]client.Connection, error)
	Disconnect(ctx context.Context, id uint64) error
	Reset(ctx context.Context) error
}

var _ Runtime = (*boredapi.Client)(nil)
var _ names = (*translate.Names)(nil)

// reuse is how long an answer of the runtime answers further questions, whoever asks: less than the second those who ask
// all the time do so in, which would find an answer of nearly a second still good, and be told each thing twice.
const reuse = 900 * time.Millisecond

// callTimeout bounds a request to the runtime, which itself takes up to two seconds to find the processes of the
// connections.
const callTimeout = 5 * time.Second

// Source tells the statistics of the rules that a Runtime runs. What it returns is shared, and not to be changed.
type Source struct {
	mu      sync.Mutex
	runtime Runtime
	names   names
	// turn counts what makes the answers so far stale: another runtime or other names, a reset, a disconnect.
	turn  uint64
	since time.Time

	hosts hosts

	// asking is held while the runtime is asked, once for all that wait for the answer, and guards what follows.
	asking      sync.Mutex
	metrics     answer[scrape]
	connections answer[[]client.Connection]
	peaks       peaks
	// failed tells that the last answer was an error, which is logged once.
	failed bool

	// Overridden in tests.
	now       func() time.Time
	addresses func(device string) []netip.Addr
}

// answer is the last one of the runtime to a question; the zero value after it failed to.
type answer[T any] struct {
	value T
	// names are those value is told in.
	names names
	taken time.Time
	turn  uint64
}

// NewSource returns a Source of nothing, see Use.
func NewSource() *Source { return &Source{now: time.Now, addresses: addressesOf} }

// Use has s read the runtime r, whose names n translates; without r nothing runs, and s answers empty.
func (s *Source) Use(r Runtime, n *translate.Names) {
	if r == nil || n == nil {
		s.use(nil, nil)
		return
	}
	s.use(r, n)
}

func (s *Source) use(r Runtime, n names) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runtime, s.names = r, n
	s.turn++
}

func (s *Source) current() (Runtime, names, uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runtime, s.names, s.turn
}

// stale has the next question ask the runtime.
func (s *Source) stale() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.turn++
}

// ask is what kept holds while that is new and serves, else what read answers, of the runtime and the names in use when it
// ends, and those names, nil while nothing runs. Call it with s.asking held.
func ask[T any](s *Source, kept *answer[T], serves func(T) bool, read func(context.Context, Runtime, names) (T, error)) (T, names) {
	for {
		r, n, turn := s.current()
		if r == nil {
			var none T
			return none, nil
		}
		if !kept.taken.IsZero() && kept.turn == turn && s.now().Sub(kept.taken) < reuse && serves(kept.value) {
			return kept.value, kept.names
		}
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		value, err := read(ctx, r, n)
		cancel()
		if _, _, now := s.current(); now != turn {
			continue
		}
		if err != nil && !s.failed {
			log.Warn("Ask the runtime for its statistics", "err", err)
		}
		s.failed = err != nil
		*kept = answer[T]{value: value, names: n, taken: s.now(), turn: turn}
		return value, n
	}
}

// askMetrics are the statistics, whole or those of the rules alone.
func (s *Source) askMetrics(whole bool) scrape {
	answer, _ := ask(s, &s.metrics, func(kept scrape) bool { return kept.whole || !whole }, func(ctx context.Context, r Runtime, n names) (scrape, error) {
		// A failure answers both.
		failed := scrape{whole: true}
		families := summaryFamilies
		if whole {
			families = nil
		}
		text, err := r.Metrics(ctx, families...)
		if err != nil {
			return failed, err
		}
		read, err := readMetrics(text, n, &s.hosts, &s.peaks)
		if err != nil {
			return failed, err
		}
		read.whole = whole
		s.mu.Lock()
		s.since = read.since
		s.mu.Unlock()
		return read, nil
	})
	return answer
}

// askConnections are the live connections, those of the tests among them, by the names of the runtime, and what translates
// those.
func (s *Source) askConnections() ([]client.Connection, names) {
	return ask(s, &s.connections, func([]client.Connection) bool { return true }, func(ctx context.Context, r Runtime, n names) ([]client.Connection, error) {
		connections, err := r.Connections(ctx, "")
		for _, connection := range connections {
			s.hosts.learn(connection.Target, connection.Host)
		}
		return connections, err
	})
}

// summary asks for the statistics of the rules alone.
func (s *Source) summary() scrape {
	s.asking.Lock()
	defer s.asking.Unlock()
	return s.askMetrics(false)
}

// Snapshot is the statistics of every enabled rule, with those of its hops, targets and live connections.
func (s *Source) Snapshot() Snapshot {
	s.asking.Lock()
	defer s.asking.Unlock()
	// The connections first: they tell the names of the targets.
	live, n := s.askConnections()
	rules := s.askMetrics(true).rules
	snapshot := Snapshot{Since: s.sinceText(), Rules: append([]RuleStats{}, rules...)}
	byRule := map[string][]Connection{}
	for _, connection := range live {
		if entry, ok := n.Entry(connection.Rule); ok && entry.Kind != translate.KindProbe {
			byRule[entry.Rule] = append(byRule[entry.Rule], connectionOf(connection, entry.Rule, n))
		}
	}
	for i := range snapshot.Rules {
		if connections := byRule[snapshot.Rules[i].Name]; connections != nil {
			sort.Slice(connections, func(left, right int) bool { return connections[left].ID < connections[right].ID })
			snapshot.Rules[i].Connections = connections
		}
	}
	return snapshot
}

// connectionOf is c, a connection of rule, with the hops and routes numbered as those of the rule. Those of a rule it was
// handed off to come after them.
func connectionOf(c client.Connection, rule string, n names) Connection {
	connection := Connection{
		ID: c.ID, Network: c.Network, Client: c.Client, Process: (*Process)(c.Process), Target: c.Target, Host: c.Host, Via: n.URL(c.Via),
		Path: make([]PathHop, len(c.Path)), Started: c.Started.Format(time.RFC3339Nano), Stats: statsOf(c.Stats),
	}
	for i, hop := range c.Path {
		connection.Path[i] = PathHop{Index: hop.Index, URL: n.URL(hop.URL), Dialed: hop.Dialed}
		if owner, ok := n.Hop(c.Rule, "forward", hop.Index); ok && owner.Rule == rule {
			connection.Path[i].Index = owner.Index
		} else if ok {
			connection.Path[i].Index = ownHops(c.Rule, rule, n) + hop.Index
		}
	}
	if c.Route != nil {
		if of, route, _ := n.Route(c.Rule, *c.Route); of != "" {
			connection.Route = &route
		}
	}
	return connection
}

// statsOf is s with its times as text, empty for none.
func statsOf(s client.Stats) Stats {
	text := func(at time.Time) string {
		if at.IsZero() {
			return ""
		}
		return at.Format(time.RFC3339Nano)
	}
	return Stats{
		Up: s.Up, Down: s.Down, RateUp: s.RateUp, RateDown: s.RateDown, PeakRateUp: s.PeakRateUp, PeakRateDown: s.PeakRateDown,
		Active: s.Active, Total: s.Total, Dials: s.Dials, DialFailures: s.DialFailures, LatencyMs: s.LatencyMs, AvgLatencyMs: s.AvgLatencyMs,
		LastActive: text(s.LastActive), LastUp: text(s.LastUp), LastDown: text(s.LastDown),
	}
}

// ownHops is the number of the forward hops of entry that are of rule itself.
func ownHops(entry, rule string, n names) int {
	own := 0
	for index := 0; ; index++ {
		owner, ok := n.Hop(entry, "forward", index)
		if !ok {
			return own
		}
		if owner.Rule == rule {
			own++
		}
	}
}

// Summary is the totals of every enabled rule.
func (s *Source) Summary() Summary {
	rules := s.summary().rules
	summary := Summary{Since: s.sinceText(), Rules: make([]RuleSummary, len(rules))}
	for i, rule := range rules {
		summary.Rules[i] = RuleSummary{Name: rule.Name, Stats: rule.Stats}
	}
	return summary
}

// Reset begins the statistics anew.
func (s *Source) Reset() {
	r, _, _ := s.current()
	if r == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	if err := r.Reset(ctx); err != nil {
		log.Warn("Reset the statistics", "err", err)
	}
	s.stale()
}

// Disconnect closes the live connection id.
func (s *Source) Disconnect(id uint64) error {
	r, _, _ := s.current()
	if r == nil {
		return fmt.Errorf("connection %d not found", id)
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	defer s.stale()
	return boredapi.Reason(r.Disconnect(ctx, id))
}

// LiveClients lists the current connections whose client address is known, without their processes.
func (s *Source) LiveClients() []LiveClient {
	s.asking.Lock()
	live, n := s.askConnections()
	s.asking.Unlock()
	clients := make([]LiveClient, 0, len(live))
	for _, connection := range live {
		entry, ok := n.Entry(connection.Rule)
		client, err := netip.ParseAddrPort(connection.Client)
		if !ok || entry.Kind == translate.KindProbe || err != nil {
			continue
		}
		// The runtime tells the network of the target: the clients of a listener come by TCP, those of SOCKS5 UDP too.
		network := "tcp"
		if entry.Kind == translate.KindTUN || entry.Kind == translate.KindTPROXY {
			network = connection.Network
		}
		clients = append(clients, LiveClient{
			ID: connection.ID, Rule: entry.Rule, Network: network,
			Client: netip.AddrPortFrom(client.Addr().Unmap(), client.Port()), Target: connection.Target,
		})
	}
	sort.Slice(clients, func(i, j int) bool { return clients[i].ID < clients[j].ID })
	return clients
}

// TUNAddresses are the addresses of the TUN, while it is up.
func (s *Source) TUNAddresses() []netip.Addr {
	device := s.summary().tun
	if device == "" {
		return nil
	}
	return s.addresses(device)
}

// addressesOf are the addresses of the interface device, but those of its link alone, which it has by itself.
func addressesOf(device string) []netip.Addr {
	at, err := net.InterfaceByName(device)
	if err != nil {
		return nil
	}
	prefixes, err := at.Addrs()
	if err != nil {
		return nil
	}
	var addresses []netip.Addr
	for _, prefix := range prefixes {
		if prefix, err := netip.ParsePrefix(prefix.String()); err == nil && !prefix.Addr().IsLinkLocalUnicast() {
			addresses = append(addresses, prefix.Addr().Unmap())
		}
	}
	return addresses
}

// Hosts are the names a DNS reply last answered with each of addrs, or empty, as far as connections to them told.
func (s *Source) Hosts(addrs []netip.Addr) []string {
	names := make([]string, len(addrs))
	for i, address := range addrs {
		names[i] = s.hosts.lookup(address)
	}
	return names
}

// Since is when the statistics were last reset, as the runtime last told.
func (s *Source) Since() time.Time {
	s.summary()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.since
}

// sinceText is what the runtime last told of Since, or empty when it never did.
func (s *Source) sinceText() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.since.IsZero() {
		return ""
	}
	return s.since.Format(time.RFC3339)
}
