package geoip

import (
	"errors"
	"maps"
	"net/netip"
	"time"
)

const (
	// cacheSize bounds the answers kept in memory.
	cacheSize = 8192
	// foundTTL is how long an answer is reused; the databases change at most daily.
	foundTTL = time.Hour
	// failedTTL is how long a failed lookup is reported before it is tried again.
	failedTTL = time.Minute
	// queueSize bounds the addresses waiting for the background worker; more are dropped and asked for again later.
	queueSize = 1024
)

// ipCache holds the answers for addresses and the queue of the background worker that finds them.
type ipCache struct {
	cache   map[netip.Addr]entry
	pending map[netip.Addr]bool
	queue   chan netip.Addr
	started bool
}

func newIPCache() ipCache {
	return ipCache{
		cache:   make(map[netip.Addr]entry),
		pending: make(map[netip.Addr]bool),
		queue:   make(chan netip.Addr, queueSize),
	}
}

type entry struct {
	info    Info
	status  Status
	expires time.Time
}

// Lookup returns the cached answer for addr. Without one it queues the
// address for the background worker and returns StatusPending.
func (r *Resolver) Lookup(addr netip.Addr) (Info, Status) {
	addr = addr.Unmap()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.readers == nil {
		return Info{}, StatusDisabled
	}
	if !Public(addr) {
		return Info{}, StatusLocal
	}
	now := r.now()
	if e, ok := r.cache[addr]; ok && now.Before(e.expires) {
		return e.info, e.status
	}
	if !r.pending[addr] {
		select {
		case r.queue <- addr:
			r.pending[addr] = true
		default:
		}
	}
	if !r.started {
		r.started = true
		go r.work()
	}
	return Info{}, StatusPending
}

func (r *Resolver) work() {
	for addr := range r.queue {
		r.mu.Lock()
		l := r.readers
		queued := r.pending[addr]
		r.mu.Unlock()
		if l != nil && queued {
			r.resolve(l, addr)
		}
	}
}

// resolve reads both databases of l and caches the answer, unless l has been replaced meanwhile.
// When only one database can be read, the answer holds what the other one knows, and it is
// asked again sooner.
func (r *Resolver) resolve(l *readers, addr netip.Addr) (Info, error) {
	r.mu.Lock()
	if r.readers == l && r.db.State != StateReady {
		r.db = DatabaseStatus{State: StateLoading}
	}
	r.mu.Unlock()

	var info Info
	country, cerr := l.country(addr)
	info.Country = country
	asn, org, aerr := l.asn(addr)
	info.ASN, info.Org = asn, org
	err := errors.Join(cerr, aerr)

	status, ttl := StatusFound, foundTTL
	switch {
	case cerr != nil && aerr != nil:
		status, ttl = StatusFailed, failedTTL
	case err != nil:
		ttl = failedTTL
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.readers != l {
		return info, err
	}
	if err != nil {
		r.db = DatabaseStatus{State: StateFailed, Error: err.Error()}
	} else {
		r.db = DatabaseStatus{State: StateReady}
	}
	delete(r.pending, addr)
	if len(r.cache) >= cacheSize {
		r.evict()
	}
	r.cache[addr] = entry{info: info, status: status, expires: r.now().Add(ttl)}
	return info, err
}

// evict drops expired answers, or an arbitrary quarter of them when none has expired.
// Unlike shrink alone, it drops every expired answer before any live one.
func (r *Resolver) evict() {
	now := r.now()
	maps.DeleteFunc(r.cache, func(_ netip.Addr, e entry) bool { return !now.Before(e.expires) })
	shrink(r.cache, cacheSize, func(entry) bool { return false })
}

// shrink makes room in m, a cache of at most size entries: in one pass it drops the entries
// expired reports, and arbitrary others while m holds at least three quarters of size.
func shrink[K comparable, V any](m map[K]V, size int, expired func(V) bool) {
	for key, value := range m {
		if expired(value) || len(m) >= size*3/4 {
			delete(m, key)
		}
	}
}
