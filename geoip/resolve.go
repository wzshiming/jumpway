package geoip

import (
	"context"
	"errors"
	"net/netip"
)

// The lookups below block until they have the answer. Nothing calls them yet:
// they are the API for geographic routing.

var (
	// ErrLocal is returned by Resolve for an address that is not public.
	ErrLocal = errors.New("geoip: address is not public")
	// ErrDisabled is returned by Resolve while IP location is turned off.
	ErrDisabled = errors.New("geoip: IP location is disabled")
	// ErrNamesDisabled is returned by ResolveHost while resolving names is turned off.
	ErrNamesDisabled = errors.New("geoip: resolving host names is disabled")
)

// Resolve looks addr up now, waiting for the databases to download on first use.
func (r *Resolver) Resolve(ctx context.Context, addr netip.Addr) (Info, error) {
	addr = addr.Unmap()
	r.mu.Lock()
	l := r.readers
	e, ok := r.cache[addr]
	r.mu.Unlock()
	if l == nil {
		return Info{}, ErrDisabled
	}
	if !Public(addr) {
		return Info{}, ErrLocal
	}
	if ok && e.status == StatusFound && r.now().Before(e.expires) {
		return e.info, nil
	}
	type result struct {
		info Info
		err  error
	}
	done := make(chan result, 1)
	go func() {
		info, err := r.resolve(l, addr)
		done <- result{info, err}
	}()
	select {
	case <-ctx.Done():
		return Info{}, ctx.Err()
	case res := <-done:
		return res.info, res.err
	}
}

// Country returns the ISO 3166-1 alpha-2 code of addr, empty when unknown.
func (r *Resolver) Country(ctx context.Context, addr netip.Addr) (string, error) {
	info, err := r.Resolve(ctx, addr)
	return info.Country, err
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
