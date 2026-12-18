// Package fakeip answers the DNS queries of the TUN and TPROXY entries with fake addresses, one per domain, and turns
// those addresses back into their domain: a connection to one is dialled to its domain through a way, which resolves it
// at its far end, or to an address of the domain that the DNS servers answer, from this machine.
//
// A Pool holds the addresses: its Middleware answers the queries of a dns.Handler, Domain and Resolve turn an address
// back, and DomainDialer, RealDialer and PacketListener translate the dials and the datagrams to them. Rules are the
// rules that decide the flows to them, by their domain.
package fakeip

import (
	"container/list"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/wzshiming/netflow/handler/dns"
	"github.com/wzshiming/netflow/rule"
)

// MaxSize is the most domains a Pool holds addresses for at once.
const MaxSize = 1<<16 - 2

// ErrUnknown is the error of a fake address no domain holds: one of an earlier run, or given to another domain since.
var ErrUnknown = errors.New("fakeip: no domain holds the address")

// Pool gives each domain asked for an address of its ranges, one per family, and holds it for that domain until the
// address is given to another domain: the one whose address was not asked for nor looked up the longest goes first
// once every address is given. The addresses of a domain in both families have the same offset in their ranges, so
// the smaller range bounds how many domains hold addresses at once.
//
// The first address of each range is never given, nor the last of an IPv4 one. A Pool is safe for concurrent use.
type Pool struct {
	v4, v6 netip.Prefix
	size   int

	// filter matches the domains answered by the servers, see SetFilter.
	filter atomic.Pointer[rule.Rule]
	// next is the resolver below the Middleware, which asks the servers; nil until the Middleware answers a query.
	next atomic.Pointer[resolverBox]

	mu sync.Mutex
	// byDomain are the entries by domain, byIndex by their offset in the ranges, less one; lru holds them, the one
	// asked for or looked up last first.
	byDomain map[string]*entry
	byIndex  []*entry
	lru      list.List
}

// entry is a domain that holds the addresses of an index, with the server its last query was sent to and the
// upstreams that query was to go to, which Resolve asks.
type entry struct {
	index     int
	domain    string
	server    string
	upstreams []string
	element   *list.Element
}

// resolverBox holds a dns.Resolver in an atomic.Pointer.
type resolverBox struct{ dns.Resolver }

// New returns a Pool of ranges, networks of at most one per family, each of four addresses at least, whose addresses
// are given to no domain the filter matches, see SetFilter.
func New(ranges []netip.Prefix, filter []string) (*Pool, error) {
	p := &Pool{byDomain: map[string]*entry{}, size: MaxSize}
	for _, network := range ranges {
		network = network.Masked()
		size, ok := capacity(network)
		switch {
		case !ok:
			return nil, fmt.Errorf("fakeip: the range %s holds too few addresses", network)
		case network.Addr().Is4() && !p.v4.IsValid():
			p.v4 = network
		case network.Addr().Is6() && !network.Addr().Is4In6() && !p.v6.IsValid():
			p.v6 = network
		default:
			return nil, fmt.Errorf("fakeip: the range %s is a second one of its family, or IPv4-mapped", network)
		}
		p.size = min(p.size, size)
	}
	if !p.v4.IsValid() && !p.v6.IsValid() {
		return nil, errors.New("fakeip: no range")
	}
	p.SetFilter(filter)
	return p, nil
}

// capacity returns how many addresses of network the Pool gives, MaxSize at most, and whether it gives any: all but
// the first, and the last of IPv4.
func capacity(network netip.Prefix) (int, bool) {
	hostBits := network.Addr().BitLen() - network.Bits()
	if hostBits < 2 {
		return 0, false
	}
	if hostBits >= 17 {
		return MaxSize, true
	}
	size := 1<<hostBits - 1
	if network.Addr().Is4() {
		size--
	}
	return min(size, MaxSize), true
}

// Ranges returns the ranges of p, IPv4 first.
func (p *Pool) Ranges() []netip.Prefix {
	var ranges []netip.Prefix
	for _, network := range []netip.Prefix{p.v4, p.v6} {
		if network.IsValid() {
			ranges = append(ranges, network)
		}
	}
	return ranges
}

// SetFilter has the domains of filter answered by the servers from the next query on, in the syntax of the domains of
// the rules, see rule.CheckDomain: example.com, *.example.com, and "*" for any characters, dots included. A domain of a
// single label, as a host of the local network, is always answered by them. A pattern that is not one matches nothing.
func (p *Pool) SetFilter(filter []string) {
	p.filter.Store(&rule.Rule{Domains: filter})
}

// fakes reports whether p gives domain, a domain name in lower case without its trailing dot, its addresses.
func (p *Pool) fakes(domain string) bool {
	if !strings.Contains(domain, ".") {
		return false
	}
	filter := p.filter.Load()
	return len(filter.Domains) == 0 || !filter.Matches(rule.Traffic{Domain: domain})
}

// Contains reports whether addr is in a range of p, whether a domain holds it or not. A nil Pool contains nothing.
func (p *Pool) Contains(addr netip.Addr) bool {
	if p == nil {
		return false
	}
	addr = addr.Unmap()
	return p.v4.Contains(addr) || p.v6.Contains(addr)
}

// Domain returns the domain that holds addr, and whether one does.
func (p *Pool) Domain(addr netip.Addr) (string, bool) {
	e, ok := p.lookup(addr)
	return e.domain, ok
}

// lookup returns a copy of the entry that holds addr, which it marks as used, and whether one does.
func (p *Pool) lookup(addr netip.Addr) (entry, bool) {
	index, ok := p.indexOf(addr)
	if !ok {
		return entry{}, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if index >= len(p.byIndex) {
		return entry{}, false
	}
	e := p.byIndex[index]
	p.lru.MoveToFront(e.element)
	return *e, true
}

// give gives domain the addresses of an index, its own if it holds one, and records the server and the upstreams of
// the query that asked for it; it returns the address of the family of v4.
func (p *Pool) give(domain, server string, upstreams []string, v4 bool) netip.Addr {
	p.mu.Lock()
	defer p.mu.Unlock()
	e := p.byDomain[domain]
	switch {
	case e != nil:
		p.lru.MoveToFront(e.element)
	case len(p.byIndex) < p.size:
		e = &entry{index: len(p.byIndex)}
		e.element = p.lru.PushFront(e)
		p.byIndex = append(p.byIndex, e)
	default:
		e = p.lru.Back().Value.(*entry)
		delete(p.byDomain, e.domain)
		p.lru.MoveToFront(e.element)
	}
	e.domain, e.server, e.upstreams = domain, server, upstreams
	p.byDomain[domain] = e
	return p.addrOf(e.index, v4)
}

// addrOf returns the address of index in the range of the family of v4, which p has.
func (p *Pool) addrOf(index int, v4 bool) netip.Addr {
	// The offset fits in the host bits of the range, which are in the last 64 bits of the address, or else its last
	// 64 bits are 0: it carries no further.
	offset := uint64(index) + 1
	if v4 {
		base := p.v4.Addr().As4()
		binary.BigEndian.PutUint32(base[:], binary.BigEndian.Uint32(base[:])+uint32(offset))
		return netip.AddrFrom4(base)
	}
	base := p.v6.Addr().As16()
	binary.BigEndian.PutUint64(base[8:], binary.BigEndian.Uint64(base[8:])+offset)
	return netip.AddrFrom16(base)
}

// indexOf returns the index of addr, an address of a range of p that p gives, and whether it is one.
func (p *Pool) indexOf(addr netip.Addr) (int, bool) {
	addr = addr.Unmap()
	var offset uint64
	switch {
	case p.v4.Contains(addr):
		a, base := addr.As4(), p.v4.Addr().As4()
		offset = uint64(binary.BigEndian.Uint32(a[:]) - binary.BigEndian.Uint32(base[:]))
	case p.v6.Contains(addr):
		a, base := addr.As16(), p.v6.Addr().As16()
		if binary.BigEndian.Uint64(a[:8]) != binary.BigEndian.Uint64(base[:8]) {
			// Beyond the last 64 bits, so beyond every index.
			return 0, false
		}
		offset = binary.BigEndian.Uint64(a[8:]) - binary.BigEndian.Uint64(base[8:])
	default:
		return 0, false
	}
	if offset == 0 || offset > uint64(p.size) {
		return 0, false
	}
	return int(offset - 1), true
}
