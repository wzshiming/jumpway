// Package geoip tells where an IP address is: its country and the autonomous
// system announcing it. The databases come from github.com/wzshiming/iplocation;
// they are downloaded on first use into the configured cache directory and
// refreshed in the background.
//
// Lookup never blocks, so the web UI can annotate addresses while the databases
// download; Resolve blocks, for callers such as geographic routing that need the
// answer before they act.
package geoip

import (
	"context"
	"errors"
	"maps"
	"net/netip"
	"sync"
	"time"
)

// Info is what is known of a public address.
type Info struct {
	// Country is the ISO 3166-1 alpha-2 code, empty when unknown.
	Country string `json:"country,omitempty"`
	// ASN is the number of the autonomous system, 0 when unknown.
	ASN uint32 `json:"asn,omitempty"`
	// Org is the autonomous system's organization.
	Org string `json:"org,omitempty"`
}

// Status says whether Lookup has an answer.
type Status string

const (
	// StatusFound means Info holds the answer; its fields are empty when the
	// databases have no record of the address.
	StatusFound Status = "found"
	// StatusPending means the address is being looked up, and the databases may still be downloading.
	StatusPending Status = "pending"
	// StatusLocal means the address is not public; ScopeOf says what it is.
	StatusLocal Status = "local"
	// StatusFailed means the databases could not be loaded; the lookup is retried later.
	StatusFailed Status = "failed"
	// StatusDisabled means IP location is turned off.
	StatusDisabled Status = "disabled"
)

var (
	// ErrLocal is returned by Resolve for an address that is not public.
	ErrLocal = errors.New("geoip: address is not public")
	// ErrDisabled is returned by Resolve while IP location is turned off.
	ErrDisabled = errors.New("geoip: IP location is disabled")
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

// State is how far the databases of the configuration in use are.
type State string

const (
	// StateDisabled means IP location is turned off.
	StateDisabled State = "disabled"
	// StateIdle means no address has been looked up yet, so nothing is downloaded.
	StateIdle State = "idle"
	// StateLoading means the databases are being downloaded or read for the first time.
	StateLoading State = "loading"
	// StateReady means the last lookup read the databases.
	StateReady State = "ready"
	// StateFailed means the last lookup could not read a database; Error says why.
	StateFailed State = "failed"
)

// DatabaseStatus is the state of the databases in use.
type DatabaseStatus struct {
	State State `json:"state"`
	// Error is why the last lookup failed, for StateFailed.
	Error string `json:"error,omitempty"`
}

// readers read one configuration's databases: the country one and the AS one.
type readers struct {
	country func(netip.Addr) (string, error)
	asn     func(netip.Addr) (uint32, string, error)
}

// Resolver looks addresses up and remembers the answers. It is disabled until
// Configure enables it.
type Resolver struct {
	now       func() time.Time
	queryHost func(ctx context.Context, host string) ([]netip.Addr, error)

	mu       sync.Mutex
	settings Settings
	readers  *readers
	cache    map[netip.Addr]entry
	pending  map[netip.Addr]bool
	queue    chan netip.Addr
	started  bool
	db       DatabaseStatus

	names map[string]nameEntry
	// byAddr lists the names in names that resolved to each address.
	byAddr      map[netip.Addr][]string
	queryAddr   func(ctx context.Context, addr netip.Addr) ([]string, error)
	ptr         map[netip.Addr]ptrEntry
	ptrPending  map[netip.Addr]bool
	proxyHosts  map[string]bool
	namePending map[string]bool
	nameSem     chan struct{}
	// nameGen counts clearNames calls, so resolutions started before one are discarded.
	nameGen uint64
}

type entry struct {
	info    Info
	status  Status
	expires time.Time
}

// NewResolver returns a disabled Resolver; Configure turns it on.
func NewResolver() *Resolver {
	return &Resolver{
		now:         time.Now,
		queryHost:   systemQueryHost,
		names:       make(map[string]nameEntry),
		namePending: make(map[string]bool),
		nameSem:     make(chan struct{}, nameWorkers),
		settings:    Settings{Disabled: true},
		db:          DatabaseStatus{State: StateDisabled},
		queryAddr:   systemQueryAddr,
		byAddr:      make(map[netip.Addr][]string),
		ptr:         make(map[netip.Addr]ptrEntry),
		ptrPending:  make(map[netip.Addr]bool),
		cache:       make(map[netip.Addr]entry),
		pending:     make(map[netip.Addr]bool),
		queue:       make(chan netip.Addr, queueSize),
	}
}

// Configure switches to the databases s names. Unchanged databases keep
// their loaded data and answers; changed ones drop both. Turning name
// resolution on or off only forgets the resolved names.
func (r *Resolver) Configure(s Settings) error {
	r.mu.Lock()
	old := r.settings
	sameDBs := old.databases() == s.databases()
	if sameDBs {
		r.settings = s
		if old.ResolveNames != s.ResolveNames || old.ResolveProxyHosts != s.ResolveProxyHosts {
			r.clearNames()
		}
	}
	r.mu.Unlock()
	if sameDBs {
		return nil
	}
	var l *readers
	if !s.Disabled {
		var err error
		l, err = s.open()
		if err != nil {
			return err
		}
	}
	r.set(s, l)
	return nil
}

// Settings returns the settings in use.
func (r *Resolver) Settings() Settings {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.settings
}

func (r *Resolver) set(s Settings, l *readers) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.settings = s
	r.readers = l
	r.db = DatabaseStatus{State: StateIdle}
	if l == nil {
		r.db.State = StateDisabled
	}
	clear(r.cache)
	r.clearNames()
	// Queued addresses are no longer pending: the worker skips them, and Lookup may queue them again.
	clear(r.pending)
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

// Database returns the state of the databases in use.
func (r *Resolver) Database() DatabaseStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.db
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
