package traffic

import (
	"net/netip"
	"sync"
)

// maxHosts is how many addresses each of the two generations of hosts holds.
const maxHosts = 4096

// hosts maps the addresses DNS replies answered with to the names asked, as the connections to them tell, forgetting the
// oldest generation when full.
type hosts struct {
	mu                sync.RWMutex
	current, previous map[netip.Addr]string
}

// learn keeps name as that of the IP of target, a host:port.
func (h *hosts) learn(target, name string) {
	address, err := netip.ParseAddrPort(target)
	if err != nil || name == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.current[address.Addr().Unmap()]; !ok && len(h.current) >= maxHosts {
		h.previous, h.current = h.current, nil
	}
	if h.current == nil {
		h.current = make(map[netip.Addr]string)
	}
	h.current[address.Addr().Unmap()] = name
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

// host is the name the IP of target, a host:port, was last answered for, or empty.
func (h *hosts) host(target string) string {
	address, err := netip.ParseAddrPort(target)
	if err != nil {
		return ""
	}
	return h.lookup(address.Addr())
}
