package hosts

import (
	"context"
	"net/netip"

	"github.com/wzshiming/jumpway/internal/dnsname"
	"github.com/wzshiming/netflow/handler/dns"
	"golang.org/x/net/dns/dnsmessage"
)

// TTL is the lifetime, in seconds, of the records of the replies Middleware makes: short, so that a change of the
// hosts reaches the clients soon.
const TTL = 10

// Middleware is the middleware of a dns.Handler that answers the queries of the domains source maps, which it calls
// once per query, a nil Source mapping none: an A or AAAA query of such a domain gets its addresses of that family, or
// no record when it has none, at once with a TTL of TTL; an HTTPS or SVCB query, which would tell the client of the
// servers of the domain the hosts do not name, gets no record; an ANY query gets the reply of the servers less its
// addresses; and a PTR query of an address it maps back gets that domain. The queries of the other domains and
// addresses, and of the other types, go on to next as they are.
func Middleware(source func() Source) dns.Middleware {
	return func(next dns.Resolver) dns.Resolver {
		return dns.ResolverFunc(func(ctx context.Context, q *dns.Query) ([]byte, error) {
			question, ok := q.Question()
			if !ok || question.Class != dnsmessage.ClassINET {
				return next.Resolve(ctx, q)
			}
			hosts := source()
			if hosts == nil {
				return next.Resolve(ctx, q)
			}
			domain := Normalize(question.Name.String())
			if question.Type == dnsmessage.TypePTR {
				addr, ok := dnsname.ReverseAddr(domain)
				if !ok {
					return next.Resolve(ctx, q)
				}
				name, ok := hosts.Name(addr)
				if !ok {
					return next.Resolve(ctx, q)
				}
				return answerPTR(q, question, name)
			}
			addrs, ok := hosts.Lookup(domain)
			if !ok {
				return next.Resolve(ctx, q)
			}
			switch question.Type {
			case dnsmessage.TypeA, dnsmessage.TypeAAAA:
				return answer(q, question, addrs)
			case dnsmessage.TypeHTTPS, dnsmessage.TypeSVCB:
				return q.Reply(dnsmessage.RCodeSuccess)
			case dnsmessage.TypeALL:
				reply, err := next.Resolve(ctx, q)
				if reply == nil || err != nil {
					return reply, err
				}
				return dns.WithoutAAAA(dns.WithoutA(reply)), nil
			}
			return next.Resolve(ctx, q)
		})
	}
}

// answer answers q, the A or AAAA question of a domain, with those of addrs of its family.
func answer(q *dns.Query, question dnsmessage.Question, addrs []netip.Addr) ([]byte, error) {
	v4 := question.Type == dnsmessage.TypeA
	header := dnsmessage.ResourceHeader{Name: question.Name, Type: question.Type, Class: dnsmessage.ClassINET, TTL: TTL}
	var records []dnsmessage.Resource
	for _, addr := range addrs {
		switch {
		case v4 && addr.Is4():
			records = append(records, dnsmessage.Resource{Header: header, Body: &dnsmessage.AResource{A: addr.As4()}})
		case !v4 && addr.Is6():
			records = append(records, dnsmessage.Resource{Header: header, Body: &dnsmessage.AAAAResource{AAAA: addr.As16()}})
		}
	}
	return q.Reply(dnsmessage.RCodeSuccess, records...)
}

// answerPTR answers q, a PTR question, with name, or NXDOMAIN if name is not one a DNS message can hold.
func answerPTR(q *dns.Query, question dnsmessage.Question, name string) ([]byte, error) {
	ptr, err := dnsmessage.NewName(name + ".")
	if err != nil {
		return q.Reply(dnsmessage.RCodeNameError)
	}
	header := dnsmessage.ResourceHeader{Name: question.Name, Type: dnsmessage.TypePTR, Class: dnsmessage.ClassINET, TTL: TTL}
	return q.Reply(dnsmessage.RCodeSuccess, dnsmessage.Resource{Header: header, Body: &dnsmessage.PTRResource{PTR: ptr}})
}
