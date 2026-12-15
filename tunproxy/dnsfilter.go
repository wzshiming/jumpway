package tunproxy

import (
	"context"
	"net"
	"sync"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/handler/dns"
)

// familyFilter returns what takes the addresses of the families noIPv4 and noIPv6 out of a DNS reply, as dns.FilterA
// and dns.FilterAAAA do to the replies of DNS over TCP, or nil when neither is set. It returns a reply that does not
// parse, or holds none of those addresses, as it is.
func familyFilter(noIPv4, noIPv6 bool) func(reply []byte) []byte {
	filters := familyMiddleware(noIPv4, noIPv6)
	if len(filters) == 0 {
		return nil
	}
	return func(reply []byte) []byte {
		var resolver dns.Resolver = dns.ResolverFunc(func(context.Context, *dns.Query) ([]byte, error) { return reply, nil })
		for _, filter := range filters {
			resolver = filter(resolver)
		}
		// A query of no message has no question, so the filters answer nothing themselves and filter the reply alone.
		filtered, err := resolver.Resolve(context.Background(), &dns.Query{})
		if err != nil || filtered == nil {
			return reply
		}
		return filtered
	}
}

// familyMiddleware is the middleware of a dns.Handler that takes the addresses of the families noIPv4 and noIPv6 out
// of its replies, none when neither is set.
func familyMiddleware(noIPv4, noIPv6 bool) []dns.Middleware {
	var filters []dns.Middleware
	if noIPv4 {
		filters = append(filters, dns.FilterA(nil))
	}
	if noIPv6 {
		filters = append(filters, dns.FilterAAAA(nil))
	}
	return filters
}

// filterDNSReplies wraps the conn of f so that the DNS replies its client gets, the datagrams of a UDP session from
// port 53 and the messages of a TCP connection to port 53, pass through filter first.
func filterDNSReplies(f netflow.Flow, conn net.Conn, filter func([]byte) []byte) net.Conn {
	switch f.Network() {
	case "udp":
		if packet, ok := conn.(net.PacketConn); ok {
			return dnsFilterPacketConn{Conn: conn, packet: packet, filter: filter}
		}
	case "tcp":
		if f.Target().Port() == 53 {
			return &dnsFilterStreamConn{Conn: conn, filter: filter}
		}
	}
	return conn
}

// dnsFilterStreamConn is a TCP connection carrying DNS, each message of two bytes of length and the message, whose
// messages to its client pass through filter: it holds the bytes of a message until it has it whole.
type dnsFilterStreamConn struct {
	net.Conn
	filter func([]byte) []byte
	// mu guards pending, the bytes of the message not yet whole.
	mu      sync.Mutex
	pending []byte
}

func (c *dnsFilterStreamConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pending = append(c.pending, p...)
	var out []byte
	rest := c.pending
	for {
		message, next, ok := nextDNSFrame(rest)
		if !ok {
			break
		}
		out = appendDNSFrame(out, c.filter(message))
		rest = next
	}
	c.pending = append(c.pending[:0], rest...)
	if len(out) != 0 {
		if _, err := c.Conn.Write(out); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}
