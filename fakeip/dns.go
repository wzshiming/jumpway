package fakeip

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/wzshiming/netflow/handler/dns"
	"golang.org/x/net/dns/dnsmessage"
)

// TTL is the lifetime, in seconds, of the fake addresses in the replies: a client asks again soon, so that an address
// given to another domain once every address is given is not taken for the domain it held.
const TTL = 1

// resolveTimeout bounds how long Resolve waits for the servers when its ctx does not.
const resolveTimeout = 10 * time.Second

// Middleware is the middleware of a dns.Handler that answers its queries with the addresses of p: the A and AAAA
// queries of a domain p gives addresses to, see SetFilter, get an address of its family, or no record for a family p
// has no range of, at once with a TTL of TTL; the other queries of such a domain are answered by the servers less
// their addresses, as the ipv4hint and ipv6hint of an HTTPS record, so that the client asks for those it gets fake;
// and a PTR query of an address of p is answered with the domain that holds it, or NXDOMAIN. The queries of the other
// domains and classes go on to next as they are.
//
// next asks the servers: Resolve asks it the real addresses of a domain. A Pool serves one dns.Handler.
func (p *Pool) Middleware(next dns.Resolver) dns.Resolver {
	p.next.Store(&resolverBox{next})
	return dns.ResolverFunc(func(ctx context.Context, q *dns.Query) ([]byte, error) {
		question, ok := q.Question()
		if !ok || question.Class != dnsmessage.ClassINET {
			return next.Resolve(ctx, q)
		}
		domain := domainName(question.Name)
		switch question.Type {
		case dnsmessage.TypePTR:
			if addr, ok := reverseAddr(domain); ok && p.Contains(addr) {
				return p.answerPTR(q, question, addr)
			}
			return next.Resolve(ctx, q)
		case dnsmessage.TypeA, dnsmessage.TypeAAAA:
			if !p.fakes(domain) {
				return next.Resolve(ctx, q)
			}
			return p.answer(q, question, domain)
		}
		if !p.fakes(domain) {
			return next.Resolve(ctx, q)
		}
		reply, err := next.Resolve(ctx, q)
		if reply == nil || err != nil {
			return reply, err
		}
		return dns.WithoutAAAA(dns.WithoutA(reply)), nil
	})
}

// answer answers q, the A or AAAA question of domain, with the fake address of domain of its family, or with no
// record when p has no range of that family.
func (p *Pool) answer(q *dns.Query, question dnsmessage.Question, domain string) ([]byte, error) {
	v4 := question.Type == dnsmessage.TypeA
	if v4 && !p.v4.IsValid() || !v4 && !p.v6.IsValid() {
		return q.Reply(dnsmessage.RCodeSuccess)
	}
	addr := p.give(domain, q.Server, q.Upstreams, v4)
	header := dnsmessage.ResourceHeader{Name: question.Name, Type: question.Type, Class: dnsmessage.ClassINET, TTL: TTL}
	if v4 {
		return q.Reply(dnsmessage.RCodeSuccess, dnsmessage.Resource{Header: header, Body: &dnsmessage.AResource{A: addr.As4()}})
	}
	return q.Reply(dnsmessage.RCodeSuccess, dnsmessage.Resource{Header: header, Body: &dnsmessage.AAAAResource{AAAA: addr.As16()}})
}

// answerPTR answers q, the PTR question of addr, an address of p, with the domain that holds addr, or NXDOMAIN.
func (p *Pool) answerPTR(q *dns.Query, question dnsmessage.Question, addr netip.Addr) ([]byte, error) {
	domain, ok := p.Domain(addr)
	if !ok {
		return q.Reply(dnsmessage.RCodeNameError)
	}
	name, err := dnsmessage.NewName(domain + ".")
	if err != nil {
		return q.Reply(dnsmessage.RCodeNameError)
	}
	header := dnsmessage.ResourceHeader{Name: question.Name, Type: dnsmessage.TypePTR, Class: dnsmessage.ClassINET, TTL: TTL}
	return q.Reply(dnsmessage.RCodeSuccess, dnsmessage.Resource{Header: header, Body: &dnsmessage.PTRResource{PTR: name}})
}

// Resolve returns the real addresses of the domain that holds addr, as the servers its last query was sent to answer
// them, through the resolver below the Middleware, which keeps them in its cache: those of the family of addr, or else
// those of the other family. It fails with ErrUnknown for an address no domain holds.
func (p *Pool) Resolve(ctx context.Context, addr netip.Addr) ([]netip.Addr, error) {
	e, ok := p.lookup(addr)
	box := p.next.Load()
	if !ok || box == nil {
		return nil, fmt.Errorf("%w: %s", ErrUnknown, addr)
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, resolveTimeout)
		defer cancel()
	}
	types := []dnsmessage.Type{dnsmessage.TypeA, dnsmessage.TypeAAAA}
	if !addr.Unmap().Is4() {
		types[0], types[1] = types[1], types[0]
	}
	var errs []error
	for _, typ := range types {
		addrs, err := resolve(ctx, box.Resolver, e, typ)
		if len(addrs) != 0 {
			return addrs, nil
		}
		if err != nil {
			errs = append(errs, err)
		}
		if ctx.Err() != nil {
			break
		}
	}
	if len(errs) == 0 {
		return nil, fmt.Errorf("fakeip: %s has no address", e.domain)
	}
	return nil, fmt.Errorf("fakeip: resolve %s: %w", e.domain, errors.Join(errs...))
}

// resolve asks r the addresses of typ, A or AAAA, of the domain of e, of the server and the upstreams of e.
func resolve(ctx context.Context, r dns.Resolver, e entry, typ dnsmessage.Type) ([]netip.Addr, error) {
	name, err := dnsmessage.NewName(e.domain + ".")
	if err != nil {
		return nil, err
	}
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: uint16(rand.Uint32()), RecursionDesired: true})
	b.EnableCompression()
	if err := b.StartQuestions(); err != nil {
		return nil, err
	}
	if err := b.Question(dnsmessage.Question{Name: name, Type: typ, Class: dnsmessage.ClassINET}); err != nil {
		return nil, err
	}
	message, err := b.Finish()
	if err != nil {
		return nil, err
	}
	reply, err := r.Resolve(ctx, &dns.Query{Message: message, Server: e.server, Upstreams: e.upstreams})
	if err != nil {
		return nil, err
	}
	if reply == nil {
		return nil, errors.New("no reply")
	}
	return addresses(reply, typ)
}

// addresses returns the addresses of the records of typ, A or AAAA, in the answer of reply.
func addresses(reply []byte, typ dnsmessage.Type) ([]netip.Addr, error) {
	var parser dnsmessage.Parser
	header, err := parser.Start(reply)
	if err != nil {
		return nil, err
	}
	if header.RCode != dnsmessage.RCodeSuccess {
		return nil, fmt.Errorf("the server answered %s", header.RCode)
	}
	if err := parser.SkipAllQuestions(); err != nil {
		return nil, err
	}
	var addrs []netip.Addr
	for {
		h, err := parser.AnswerHeader()
		if errors.Is(err, dnsmessage.ErrSectionDone) {
			return addrs, nil
		}
		if err != nil {
			return addrs, err
		}
		switch {
		case h.Type == typ && typ == dnsmessage.TypeA:
			r, err := parser.AResource()
			if err != nil {
				return addrs, err
			}
			addrs = append(addrs, netip.AddrFrom4(r.A))
		case h.Type == typ && typ == dnsmessage.TypeAAAA:
			r, err := parser.AAAAResource()
			if err != nil {
				return addrs, err
			}
			addrs = append(addrs, netip.AddrFrom16(r.AAAA))
		default:
			if err := parser.SkipAnswer(); err != nil {
				return addrs, err
			}
		}
	}
}

// domainName is name in lower case without its trailing dot.
func domainName(name dnsmessage.Name) string {
	return strings.TrimSuffix(strings.ToLower(name.String()), ".")
}

// reverseAddr returns the address a PTR query of domain, a name under in-addr.arpa or ip6.arpa in lower case without
// its trailing dot, asks for, and whether it asks for one.
func reverseAddr(domain string) (netip.Addr, bool) {
	if rest, ok := strings.CutSuffix(domain, ".in-addr.arpa"); ok {
		labels := strings.Split(rest, ".")
		if len(labels) != 4 {
			return netip.Addr{}, false
		}
		var a [4]byte
		for i, label := range labels {
			n, err := strconv.ParseUint(label, 10, 8)
			if err != nil || len(label) > 1 && label[0] == '0' {
				return netip.Addr{}, false
			}
			a[3-i] = byte(n)
		}
		return netip.AddrFrom4(a), true
	}
	if rest, ok := strings.CutSuffix(domain, ".ip6.arpa"); ok {
		labels := strings.Split(rest, ".")
		if len(labels) != 32 {
			return netip.Addr{}, false
		}
		var a [16]byte
		for i, label := range labels {
			n, err := strconv.ParseUint(label, 16, 4)
			if err != nil || len(label) != 1 {
				return netip.Addr{}, false
			}
			// The first label is the last nibble.
			nibble := 31 - i
			a[nibble/2] |= byte(n) << (4 * (1 - nibble%2))
		}
		return netip.AddrFrom16(a), true
	}
	return netip.Addr{}, false
}
