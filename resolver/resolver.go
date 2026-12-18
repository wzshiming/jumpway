// Package resolver resolves domains to their addresses by DNS servers, and dials the addresses of the domain of a
// target in its place, see Dialer.
//
// A Resolver asks its servers through a dns.Handler of netflow, the one that answers the DNS queries a TUN or TPROXY
// entry captures, so that it asks them as that does: over UDP, TCP or TLS, the next when one fails, with the replies
// kept for as long as their TTLs tell. It hands the handler its queries over a TCP connection of its own, an in-memory
// pipe, which carries those of the lookups while they come, and which the handler ends once it idles: the conns to the
// servers last as long.
package resolver

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wzshiming/jumpway/hosts"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/handler/dns"
	"golang.org/x/net/dns/dnsmessage"
)

// Options configure New.
type Options struct {
	// Servers are the DNS servers asked, in their order: a query goes on to the next when one cannot be reached, does
	// not answer within its share of Idle or answers SERVFAIL, and a server that failed is asked after the others for
	// 30 seconds, see dns.Handler.Upstreams.
	Servers []dns.Upstream
	// Dialer dials the servers over TCP and TLS, and over UDP those ListenConfig opens no socket for; nil means a zero
	// net.Dialer. Its dials carry no client, as netflow.ClientAddr reads it: they serve every lookup.
	Dialer netflow.Dialer
	// ListenConfig, unless nil, opens the sockets of the servers asked over UDP that are named by their IP address.
	ListenConfig netflow.PacketListener
	// Idle bounds a lookup, which the servers split as they are asked in turn, and ends the conns to them once no
	// lookup came for as long; 0 means 10s.
	Idle time.Duration
	// TLS, unless nil, is the base of the TLS configuration of the servers asked over TLS, see dns.Handler.TLSConfig.
	TLS *tls.Config
	// Hosts, unless nil, returns the hosts that answer the domains they map before the servers, see hosts.Middleware;
	// it is called once per query, and a nil Source it returns answers none.
	Hosts func() hosts.Source
}

// defaultIdle is the Idle of Options that leave it 0, that of dns.Handler.
const defaultIdle = 10 * time.Second

// Resolver resolves domains by the servers of its Options. It is safe for concurrent use.
type Resolver struct {
	// ctx ends the sessions, and with them the conns to the servers, once it is done.
	ctx     context.Context
	handler *dns.Handler
	idle    time.Duration

	mu sync.Mutex
	// session carries the queries while it lasts; nil before the first lookup.
	session *session
}

// New returns a Resolver that asks the servers of opts until ctx is done; a lookup then fails.
func New(ctx context.Context, opts Options) *Resolver {
	upstreams := make([]string, len(opts.Servers))
	for i, server := range opts.Servers {
		upstreams[i] = server.String()
	}
	d := upstreamDialer{dialer: opts.Dialer, listen: opts.ListenConfig}
	handler := &dns.Handler{DialContext: d.DialContext, Upstreams: upstreams, IdleTimeout: opts.Idle, TLSConfig: opts.TLS}
	if opts.ListenConfig != nil {
		handler.ListenPacket = d.ListenPacket
	}
	if opts.Hosts != nil {
		handler.Middleware = append(handler.Middleware, hosts.Middleware(opts.Hosts))
	}
	idle := opts.Idle
	if idle <= 0 {
		idle = defaultIdle
	}
	return &Resolver{ctx: ctx, handler: handler, idle: idle}
}

// ErrNoServers is the error of the lookups of a Resolver without servers.
var ErrNoServers = errors.New("resolver: no DNS server to ask")

// LookupNetIP returns the addresses of host, a domain, as the servers answer its A and AAAA queries: those of IPv4
// first, then those of IPv6. An IP is its own address. It fails with a *net.DNSError: IsNotFound when neither query
// has an address, as the servers answer NXDOMAIN or no record, IsTimeout when no reply came in time, and IsTemporary
// for the other failures, as SERVFAIL. Without a deadline in ctx, a lookup waits twice Idle at most.
func (r *Resolver) LookupNetIP(ctx context.Context, host string) ([]netip.Addr, error) {
	if addr, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{addr}, nil
	}
	if len(r.handler.Upstreams) == 0 {
		return nil, &net.DNSError{Err: ErrNoServers.Error(), Name: host, UnwrapErr: ErrNoServers}
	}
	domain := strings.TrimSuffix(strings.ToLower(host), ".")
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 2*r.idle)
		defer cancel()
	}
	types := []dnsmessage.Type{dnsmessage.TypeA, dnsmessage.TypeAAAA}
	queries := make([][]byte, len(types))
	for i, typ := range types {
		query, err := NewQuery(0, domain, typ)
		if err != nil {
			return nil, &net.DNSError{Err: err.Error(), Name: host, UnwrapErr: err}
		}
		queries[i] = query
	}
	replies, err := r.exchange(ctx, queries)
	if err != nil {
		return nil, &net.DNSError{Err: err.Error(), Name: host, IsTimeout: errors.Is(err, context.DeadlineExceeded), IsTemporary: true, UnwrapErr: err}
	}
	var addrs []netip.Addr
	var errs []error
	found := true
	for i, typ := range types {
		got, rcode, err := Addresses(replies[i], typ)
		addrs = append(addrs, got...)
		switch {
		case err != nil:
			errs = append(errs, err)
			found = false
		case rcode != dnsmessage.RCodeSuccess && rcode != dnsmessage.RCodeNameError:
			errs = append(errs, &rcodeError{typ: typ, rcode: rcode})
			found = false
		}
	}
	switch {
	case len(addrs) != 0:
		return addrs, nil
	case found:
		// Both queries answered, NXDOMAIN or no record: the domain has no address.
		return nil, &net.DNSError{Err: errNoSuchHost, Name: host, IsNotFound: true}
	}
	err = errors.Join(errs...)
	return nil, &net.DNSError{Err: err.Error(), Name: host, IsTemporary: true, UnwrapErr: err}
}

// errNoSuchHost is the text of the error of a domain without an address, that of the resolver of package net.
const errNoSuchHost = "no such host"

// rcodeError is the failure a server answered a query with, as SERVFAIL or REFUSED.
type rcodeError struct {
	typ   dnsmessage.Type
	rcode dnsmessage.RCode
}

func (e *rcodeError) Error() string {
	return "the " + strings.TrimPrefix(e.typ.String(), "Type") + " query was answered " + strings.TrimPrefix(e.rcode.String(), "RCode")
}

// exchange returns the replies of the handler to queries, in their order, which it sends on the session of the moment,
// and once more on a new one should the handler end that session before it answered them all, as one that idled.
func (r *Resolver) exchange(ctx context.Context, queries [][]byte) ([][]byte, error) {
	for again := true; ; again = false {
		s, err := r.open()
		if err != nil {
			return nil, err
		}
		replies, err := s.exchange(ctx, queries)
		if err == nil || !again || !errors.Is(err, errEnded) || ctx.Err() != nil {
			return replies, err
		}
	}
}

// open returns the session of the moment, starting one once the last one ended.
func (r *Resolver) open() (*session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	if r.session != nil && !r.session.ended() {
		return r.session, nil
	}
	client, server := net.Pipe()
	s := &session{conn: client, done: make(chan struct{}), pending: map[uint16]chan []byte{}}
	r.session = s
	// The context of the flow carries none of a lookup's values, as the conns to the servers serve every lookup.
	go r.handler.ServeFlow(r.ctx, &pipeFlow{conn: server})
	go s.read()
	return s, nil
}

// errEnded is the error of the queries a session that ended left unanswered.
var errEnded = errors.New("resolver: the session with the DNS handler ended")

// session is a TCP connection to the handler, over which the queries of the lookups go, each with an ID of its own,
// which tells its reply.
type session struct {
	conn net.Conn
	// done is closed once the session ended.
	done chan struct{}
	// writing serializes the writes of the queries.
	writing sync.Mutex

	mu sync.Mutex
	// pending holds the reply of each query by its ID until a lookup takes it.
	pending map[uint16]chan []byte
	// next is the ID of the next query, which goes up by one per query, so that a late reply finds no query of its ID.
	next uint16
	err  error
}

// ended reports whether the session ended.
func (s *session) ended() bool {
	select {
	case <-s.done:
		return true
	default:
		return false
	}
}

// exchange sends queries in one write and returns their replies in their order, within ctx.
func (s *session) exchange(ctx context.Context, queries [][]byte) ([][]byte, error) {
	ids, waits, frames, err := s.register(queries)
	if err != nil {
		return nil, err
	}
	defer s.forget(ids)
	if err := s.write(ctx, frames); err != nil {
		return nil, err
	}
	replies := make([][]byte, len(queries))
	for i, wait := range waits {
		select {
		case replies[i] = <-wait:
		case <-s.done:
			return nil, errEnded
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return replies, nil
}

// register gives each query an ID of its own, which its copy in frames carries, framed as over TCP, and the channel its
// reply comes on.
func (s *session) register(queries [][]byte) (ids []uint16, waits []chan []byte, frames []byte, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return nil, nil, nil, errEnded
	}
	for _, query := range queries {
		for {
			s.next++
			if _, held := s.pending[s.next]; !held {
				break
			}
		}
		wait := make(chan []byte, 1)
		s.pending[s.next] = wait
		ids, waits = append(ids, s.next), append(waits, wait)
		frames = dns.AppendFrame(frames, query)
		binary.BigEndian.PutUint16(frames[len(frames)-len(query):], s.next)
	}
	return ids, waits, frames, nil
}

// forget drops the queries of ids, whose replies came or are no longer awaited.
func (s *session) forget(ids []uint16) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		delete(s.pending, id)
	}
}

// write writes frames to the handler, by the deadline of ctx, which LookupNetIP gives every lookup: the handler reads
// no more while it answers as many queries as it answers at once. A write that fails ends the session, as it may
// have left a frame cut.
func (s *session) write(ctx context.Context, frames []byte) error {
	s.writing.Lock()
	defer s.writing.Unlock()
	deadline, _ := ctx.Deadline()
	s.conn.SetWriteDeadline(deadline)
	_, err := s.conn.Write(frames)
	if err != nil {
		s.end(err)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errEnded
	}
	return nil
}

// read hands each reply of the handler to the query of its ID, until the session ends.
func (s *session) read() {
	for {
		var size [2]byte
		if _, err := io.ReadFull(s.conn, size[:]); err != nil {
			s.end(err)
			return
		}
		reply := make([]byte, binary.BigEndian.Uint16(size[:]))
		if _, err := io.ReadFull(s.conn, reply); err != nil {
			s.end(err)
			return
		}
		if len(reply) < 12 {
			continue
		}
		id := binary.BigEndian.Uint16(reply)
		s.mu.Lock()
		wait := s.pending[id]
		delete(s.pending, id)
		s.mu.Unlock()
		if wait != nil {
			wait <- reply
		}
	}
}

// end ends the session for err, the first time, and closes its conn.
func (s *session) end(err error) {
	s.mu.Lock()
	if s.err == nil {
		s.err = err
		close(s.done)
	}
	s.mu.Unlock()
	s.conn.Close()
}

// pipeFlow is the TCP flow of a session, as the handler serves it: the server end of its pipe.
type pipeFlow struct {
	conn net.Conn
}

var _ netflow.TCPFlow = (*pipeFlow)(nil)

func (f *pipeFlow) Network() string { return "tcp" }

// Target is the server the queries are sent to, as far as the handler knows: none, as it asks the servers of its
// Upstreams whatever it is.
func (f *pipeFlow) Target() netip.AddrPort { return netip.AddrPortFrom(netip.IPv4Unspecified(), 53) }

// Client is the client of the flow: none, see upstreamDialer.
func (f *pipeFlow) Client() netip.AddrPort { return netip.AddrPort{} }

func (f *pipeFlow) AcceptTCP() (netflow.TCPConn, error) { return pipeConn{f.conn}, nil }
func (f *pipeFlow) Reject()                             { f.conn.Close() }
func (f *pipeFlow) Drop()                               { f.conn.Close() }
func (f *pipeFlow) RejectICMP(netflow.ICMPError)        { f.conn.Close() }

// pipeConn is the conn of a pipeFlow, whose pipe has no half-close, and which a reset closes.
type pipeConn struct{ net.Conn }

func (pipeConn) CloseWrite() error { return errors.ErrUnsupported }
func (c pipeConn) Reset() error    { return c.Close() }

// upstreamDialer dials the servers for the handler, with a ctx that carries no client: the handler gives its dials
// that of the flow, a session, which is none.
type upstreamDialer struct {
	dialer netflow.Dialer
	listen netflow.PacketListener
}

func (d upstreamDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	ctx = netflow.WithClientAddr(ctx, nil)
	if d.dialer == nil {
		var dialer net.Dialer
		return dialer.DialContext(ctx, network, address)
	}
	return d.dialer.DialContext(ctx, network, address)
}

func (d upstreamDialer) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	return d.listen.ListenPacket(netflow.WithClientAddr(ctx, nil), network, address)
}

// NewQuery returns the DNS query of id for the records of typ of domain, a name without its trailing dot, with
// recursion desired.
func NewQuery(id uint16, domain string, typ dnsmessage.Type) ([]byte, error) {
	name, err := dnsmessage.NewName(domain + ".")
	if err != nil {
		return nil, err
	}
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: id, RecursionDesired: true})
	b.EnableCompression()
	if err := b.StartQuestions(); err != nil {
		return nil, err
	}
	if err := b.Question(dnsmessage.Question{Name: name, Type: typ, Class: dnsmessage.ClassINET}); err != nil {
		return nil, err
	}
	return b.Finish()
}

// Addresses returns the addresses of the records of typ, A or AAAA, in the answer section of reply, and its rcode; the
// records of a CNAME chain before them are skipped.
func Addresses(reply []byte, typ dnsmessage.Type) ([]netip.Addr, dnsmessage.RCode, error) {
	var parser dnsmessage.Parser
	header, err := parser.Start(reply)
	if err != nil {
		return nil, 0, err
	}
	if err := parser.SkipAllQuestions(); err != nil {
		return nil, header.RCode, err
	}
	var addrs []netip.Addr
	for {
		h, err := parser.AnswerHeader()
		if errors.Is(err, dnsmessage.ErrSectionDone) {
			return addrs, header.RCode, nil
		}
		if err != nil {
			return addrs, header.RCode, err
		}
		switch {
		case h.Type == typ && typ == dnsmessage.TypeA:
			r, err := parser.AResource()
			if err != nil {
				return addrs, header.RCode, err
			}
			addrs = append(addrs, netip.AddrFrom4(r.A))
		case h.Type == typ && typ == dnsmessage.TypeAAAA:
			r, err := parser.AAAAResource()
			if err != nil {
				return addrs, header.RCode, err
			}
			addrs = append(addrs, netip.AddrFrom16(r.AAAA))
		default:
			if err := parser.SkipAnswer(); err != nil {
				return addrs, header.RCode, err
			}
		}
	}
}

// Dialer dials through d with the host of each address of tcp or udp resolved by r first, unless it is an IP: it
// dials the addresses of the host in turn, those of the family of the network when it names one, until one answers,
// and fails with the error of the lookup, a *net.DNSError, without dialling when the host has none.
func Dialer(d netflow.Dialer, r *Resolver) netflow.Dialer {
	return &resolvingDialer{dialer: d, resolver: r}
}

// resolvingDialer is a pointer, as a dialer of a base compares, which a func would not.
type resolvingDialer struct {
	dialer   netflow.Dialer
	resolver *Resolver
}

func (d *resolvingDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || !resolves(network) {
		return d.dialer.DialContext(ctx, network, address)
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return d.dialer.DialContext(ctx, network, address)
	}
	addrs, err := d.resolver.LookupNetIP(ctx, host)
	if err != nil {
		return nil, err
	}
	switch network[len(network)-1] {
	case '4':
		addrs = slices.DeleteFunc(addrs, func(addr netip.Addr) bool { return !addr.Unmap().Is4() })
	case '6':
		addrs = slices.DeleteFunc(addrs, func(addr netip.Addr) bool { return addr.Unmap().Is4() })
	}
	if len(addrs) == 0 {
		return nil, &net.DNSError{Err: "no address of the network " + network, Name: host, IsNotFound: true}
	}
	var errs []error
	for _, addr := range addrs {
		conn, err := d.dialer.DialContext(ctx, network, net.JoinHostPort(addr.Unmap().String(), port))
		if err == nil {
			return conn, nil
		}
		errs = append(errs, err)
		if ctx.Err() != nil {
			break
		}
	}
	return nil, errors.Join(errs...)
}

// resolves reports whether the addresses of network are resolved: those of tcp and udp.
func resolves(network string) bool {
	switch network {
	case "tcp", "tcp4", "tcp6", "udp", "udp4", "udp6":
		return true
	}
	return false
}
