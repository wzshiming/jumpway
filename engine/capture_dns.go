package engine

import (
	"net"
	"net/netip"
	"slices"
	"sync/atomic"

	"github.com/wzshiming/netflow/rule"
)

// dnsDirect tells the DNS servers the rules let a TCP connection to port 53 of reach, the sets they name those of sets, as
// those of the reserved blocks, the machine itself and no_proxy by default: the queries captured to them are relayed over
// TCP from this machine, since the far side of the way cannot reach them, and through the way to every other server.
func dnsDirect(rules []rule.Rule, sets rule.Sets) func(netip.AddrPort) bool {
	// The rules that capture port 53 alone are those of the DNS queries themselves, such as tcp->53: they tell
	// nothing of how the server is reached.
	rules = slices.DeleteFunc(slices.Clone(rules), func(r rule.Rule) bool {
		return r.Action == rule.Capture && len(r.Ports) == 1 && r.Ports[0].First == 53 && r.Ports[0].Last == 53
	})
	return func(server netip.AddrPort) bool {
		addr := server.Addr().Unmap()
		traffic := rule.Traffic{Network: rule.TCP, Dst: netip.AddrPortFrom(addr, server.Port()), Local: localAddr(addr)}
		return rule.Decide(rules, sets, traffic) == rule.Pass
	}
}

// localAddr reports whether addr is an address of this machine.
func localAddr(addr netip.Addr) bool {
	if addr.IsLoopback() {
		return true
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if prefix, ok := a.(*net.IPNet); ok {
			if ip, ok := netip.AddrFromSlice(prefix.IP); ok && ip.Unmap() == addr {
				return true
			}
		}
	}
	return false
}

// liveDNSDirect tells the DNS servers queried from this machine by the rules of a capture, see dnsDirect, following
// the rules as an update changes them.
type liveDNSDirect struct {
	direct atomic.Pointer[func(netip.AddrPort) bool]
}

func newLiveDNSDirect(rules []rule.Rule, sets rule.Sets) *liveDNSDirect {
	d := &liveDNSDirect{}
	d.set(rules, sets)
	return d
}

func (d *liveDNSDirect) set(rules []rule.Rule, sets rule.Sets) {
	direct := dnsDirect(rules, sets)
	d.direct.Store(&direct)
}

func (d *liveDNSDirect) match(server netip.AddrPort) bool { return (*d.direct.Load())(server) }
