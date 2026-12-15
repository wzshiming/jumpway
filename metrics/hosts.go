package metrics

import (
	"net/netip"
	"strings"
	"sync"

	"golang.org/x/net/dns/dnsmessage"
)

// maxHosts is how many addresses each of the two generations of hosts holds.
const maxHosts = 4096

// hosts maps the addresses DNS replies answered with to the names asked, forgetting the oldest generation when full.
type hosts struct {
	mu       sync.RWMutex
	current  map[netip.Addr]string
	previous map[netip.Addr]string
}

// record learns the A and AAAA answers of reply, a DNS response, as addresses of its question's name.
func (h *hosts) record(reply []byte) {
	var parser dnsmessage.Parser
	header, err := parser.Start(reply)
	if err != nil || !header.Response || header.RCode != dnsmessage.RCodeSuccess {
		return
	}
	question, err := parser.Question()
	if err != nil {
		return
	}
	name := strings.TrimSuffix(strings.ToLower(question.Name.String()), ".")
	if name == "" || parser.SkipAllQuestions() != nil {
		return
	}
	var addresses []netip.Addr
	for {
		answer, err := parser.AnswerHeader()
		if err != nil {
			break
		}
		switch answer.Type {
		case dnsmessage.TypeA:
			resource, err := parser.AResource()
			if err != nil {
				return
			}
			addresses = append(addresses, netip.AddrFrom4(resource.A))
		case dnsmessage.TypeAAAA:
			resource, err := parser.AAAAResource()
			if err != nil {
				return
			}
			addresses = append(addresses, netip.AddrFrom16(resource.AAAA).Unmap())
		default:
			if parser.SkipAnswer() != nil {
				return
			}
		}
	}
	if len(addresses) == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, address := range addresses {
		if _, ok := h.current[address]; !ok && len(h.current) >= maxHosts {
			h.previous, h.current = h.current, nil
		}
		if h.current == nil {
			h.current = make(map[netip.Addr]string)
		}
		h.current[address] = name
	}
}

// lookup is the name address was last answered for, or empty.
func (h *hosts) lookup(address netip.Addr) string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if name, ok := h.current[address.Unmap()]; ok {
		return name
	}
	return h.previous[address.Unmap()]
}

// host is the name the IP of address, a host:port, was last answered for, or empty.
func (h *hosts) host(address string) string {
	addrPort, err := netip.ParseAddrPort(address)
	if err != nil {
		return ""
	}
	return h.lookup(addrPort.Addr())
}
