package geoip

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"
)

const (
	// nameTTL is how long a resolved name is reused; DNS answers change, so it is short.
	nameTTL = 5 * time.Minute
	// nameFailedTTL is how long a failed resolution is reported before it is tried again.
	nameFailedTTL = time.Minute
	// nameTimeout bounds one resolution.
	nameTimeout = 5 * time.Second
	// nameWorkers bounds the resolutions in flight.
	nameWorkers = 8
	// nameCacheSize bounds the names kept in memory.
	nameCacheSize = 4096
	// maxResolved bounds the addresses kept per name.
	maxResolved = 8
	// maxNames bounds the names kept per address.
	maxNames = 8
)

// ErrNamesDisabled is returned by ResolveHost while resolving names is turned off.
var ErrNamesDisabled = errors.New("geoip: resolving host names is disabled")

// nameCache holds the resolved host names and reverse DNS answers, and the resolutions in flight.
type nameCache struct {
	// queryHost and queryAddr ask DNS; tests replace them before use.
	queryHost func(ctx context.Context, host string) ([]netip.Addr, error)
	queryAddr func(ctx context.Context, addr netip.Addr) ([]string, error)

	names map[string]nameEntry
	// byAddr lists the names in names that resolved to each address.
	byAddr      map[netip.Addr][]string
	ptr         map[netip.Addr]ptrEntry
	ptrPending  map[netip.Addr]bool
	proxyHosts  map[string]bool
	namePending map[string]bool
	nameSem     chan struct{}
	// nameGen counts clearNames calls, so resolutions started before one are discarded.
	nameGen uint64
}

func newNameCache() nameCache {
	return nameCache{
		queryHost:   systemQueryHost,
		queryAddr:   systemQueryAddr,
		names:       make(map[string]nameEntry),
		byAddr:      make(map[netip.Addr][]string),
		ptr:         make(map[netip.Addr]ptrEntry),
		ptrPending:  make(map[netip.Addr]bool),
		namePending: make(map[string]bool),
		nameSem:     make(chan struct{}, nameWorkers),
	}
}

type nameEntry struct {
	addrs   []netip.Addr
	status  Status
	expires time.Time
}

// ValidHost reports whether host looks like a DNS name, so that it is worth resolving.
func ValidHost(host string) bool {
	host = strings.TrimSuffix(host, ".")
	if host == "" || len(host) > 253 {
		return false
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
				return false
			}
		}
	}
	return true
}

// normalizeHost is host as names are kept: in lower case, without a trailing dot.
func normalizeHost(host string) string {
	return strings.ToLower(strings.TrimSuffix(host, "."))
}

type ptrEntry struct {
	names   []string
	expires time.Time
}

// systemQueryHost resolves host with the system resolver.
func systemQueryHost(ctx context.Context, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

// systemQueryAddr looks addr up in reverse DNS with the system resolver.
func systemQueryAddr(ctx context.Context, addr netip.Addr) ([]string, error) {
	return net.DefaultResolver.LookupAddr(ctx, addr.String())
}

// SetProxyHosts replaces the proxy server names resolved while Settings.ResolveProxyHosts is on.
func (r *Resolver) SetProxyHosts(hosts []string) {
	set := make(map[string]bool, len(hosts))
	for _, host := range hosts {
		set[normalizeHost(host)] = true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.proxyHosts = set
}

// mayResolve reports whether host may be resolved now. Call with r.mu held.
func (r *Resolver) mayResolve(host string) bool {
	if r.readers == nil {
		return false
	}
	return r.settings.ResolveNames || r.settings.ResolveProxyHosts && r.proxyHosts[host]
}

// LookupHost returns the cached addresses of host, resolved on this machine.
// Without an answer it starts resolving in the background and returns
// StatusPending. It returns StatusDisabled while host may not be resolved: resolving names is
// off, and host is not a proxy server resolved by ResolveProxyHosts.
func (r *Resolver) LookupHost(host string) ([]netip.Addr, Status) {
	host = normalizeHost(host)
	r.mu.Lock()
	defer r.mu.Unlock()
	if !ValidHost(host) || !r.mayResolve(host) {
		return nil, StatusDisabled
	}
	if e, ok := r.names[host]; ok && r.now().Before(e.expires) {
		return e.addrs, e.status
	}
	if !r.namePending[host] {
		r.namePending[host] = true
		gen := r.nameGen
		r.goResolve(func() { r.resolveHost(gen, host) })
	}
	return nil, StatusPending
}

// ResolveHost resolves host on this machine now.
func (r *Resolver) ResolveHost(ctx context.Context, host string) ([]netip.Addr, error) {
	host = normalizeHost(host)
	r.mu.Lock()
	enabled := r.mayResolve(host)
	e, ok := r.names[host]
	r.mu.Unlock()
	if !enabled {
		return nil, ErrNamesDisabled
	}
	if ok && e.status == StatusFound && r.now().Before(e.expires) {
		return e.addrs, nil
	}
	ctx, cancel := context.WithTimeout(ctx, nameTimeout)
	defer cancel()
	return r.queryHost(ctx, host)
}

// goResolve runs resolve in the background, at most nameWorkers at a time.
func (r *Resolver) goResolve(resolve func()) {
	go func() {
		r.nameSem <- struct{}{}
		defer func() { <-r.nameSem }()
		resolve()
	}()
}

func (r *Resolver) resolveHost(gen uint64, host string) {
	ctx, cancel := context.WithTimeout(context.Background(), nameTimeout)
	addrs, err := r.queryHost(ctx, host)
	cancel()
	for i, addr := range addrs {
		addrs[i] = addr.Unmap()
	}
	if len(addrs) > maxResolved {
		addrs = addrs[:maxResolved]
	}
	status, ttl := StatusFound, nameTTL
	if err != nil || len(addrs) == 0 {
		addrs, status, ttl = nil, StatusFailed, nameFailedTTL
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if gen != r.nameGen {
		return
	}
	delete(r.namePending, host)
	now := r.now()
	if len(r.names) >= nameCacheSize {
		shrink(r.names, nameCacheSize, func(e nameEntry) bool { return !now.Before(e.expires) })
	}
	r.names[host] = nameEntry{addrs: addrs, status: status, expires: now.Add(ttl)}
	if len(r.byAddr) >= nameCacheSize {
		clear(r.byAddr)
	}
	for _, addr := range addrs {
		r.byAddr[addr] = addName(r.byAddr[addr], host)
	}
}

// addName appends name to names unless it is there, keeping at most maxNames, the latest last.
func addName(names []string, name string) []string {
	names = slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == name })
	names = append(names, name)
	if len(names) > maxNames {
		names = names[len(names)-maxNames:]
	}
	return names
}

// namable reports whether addr is worth naming: loopback, multicast and the like are not.
func namable(addr netip.Addr) bool {
	switch ScopeOf(addr) {
	case ScopePublic, ScopePrivate, ScopeShared:
		return true
	}
	return false
}

// LookupNames returns the domain names of addr: the names seen resolving to it on this machine,
// latest first, then its reverse DNS names. Without a reverse DNS answer it starts one in the
// background and returns StatusPending along with the names known so far. It returns
// StatusDisabled while resolving names is off, or for an address not worth naming.
func (r *Resolver) LookupNames(addr netip.Addr) ([]string, Status) {
	addr = addr.Unmap()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.readers == nil || !r.settings.ResolveNames || !namable(addr) {
		return nil, StatusDisabled
	}
	var names []string
	seen := r.byAddr[addr]
	for i := len(seen) - 1; i >= 0; i-- {
		names = append(names, seen[i])
	}
	if e, ok := r.ptr[addr]; ok && r.now().Before(e.expires) {
		for _, name := range e.names {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
		return names, StatusFound
	}
	if !r.ptrPending[addr] {
		r.ptrPending[addr] = true
		gen := r.nameGen
		r.goResolve(func() { r.resolveAddr(gen, addr) })
	}
	return names, StatusPending
}

func (r *Resolver) resolveAddr(gen uint64, addr netip.Addr) {
	ctx, cancel := context.WithTimeout(context.Background(), nameTimeout)
	found, err := r.queryAddr(ctx, addr)
	cancel()
	var names []string
	for _, name := range found {
		name = normalizeHost(name)
		if ValidHost(name) && !slices.Contains(names, name) && len(names) < maxNames {
			names = append(names, name)
		}
	}
	// No name is an answer too; a failure is asked again sooner.
	ttl := nameTTL
	if err != nil && len(names) == 0 {
		ttl = nameFailedTTL
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if gen != r.nameGen {
		return
	}
	delete(r.ptrPending, addr)
	now := r.now()
	if len(r.ptr) >= nameCacheSize {
		shrink(r.ptr, nameCacheSize, func(e ptrEntry) bool { return !now.Before(e.expires) })
	}
	r.ptr[addr] = ptrEntry{names: names, expires: now.Add(ttl)}
}

// clearNames forgets resolved names; resolutions in flight are discarded. Call with Resolver.mu held.
func (c *nameCache) clearNames() {
	c.nameGen++
	clear(c.names)
	clear(c.namePending)
	clear(c.byAddr)
	clear(c.ptr)
	clear(c.ptrPending)
}
