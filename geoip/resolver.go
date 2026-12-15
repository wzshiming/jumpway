package geoip

import (
	"net/netip"
	"sync"
	"time"
)

// readers read one configuration's databases: the country one and the AS one.
type readers struct {
	country func(netip.Addr) (string, error)
	asn     func(netip.Addr) (uint32, string, error)
}

// Resolver looks addresses up and remembers the answers. It is disabled until
// Configure enables it.
type Resolver struct {
	now func() time.Time

	// mu guards the fields below and the state of the embedded caches.
	mu       sync.Mutex
	settings Settings
	readers  *readers
	db       DatabaseStatus
	ipCache
	nameCache
}

// NewResolver returns a disabled Resolver; Configure turns it on.
func NewResolver() *Resolver {
	return &Resolver{
		now:       time.Now,
		settings:  Settings{Disabled: true},
		db:        DatabaseStatus{State: StateDisabled},
		ipCache:   newIPCache(),
		nameCache: newNameCache(),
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

// Database returns the state of the databases in use.
func (r *Resolver) Database() DatabaseStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.db
}
