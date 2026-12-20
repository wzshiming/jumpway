package engine

import (
	"errors"
	"slices"
	"sync"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/sysproxy"
)

// systemProxyWant is what the system proxy is to be: the address of a rule and the settings of the system set while
// it points there; an empty Address turns it off.
type systemProxyWant struct {
	Address string
	// HTTP, HTTPS, SOCKS and FTP tell which proxies of the system are set to Address.
	HTTP, HTTPS, SOCKS, FTP bool
	// NoProxy, when not nil, are the hosts that bypass the system proxy; nil keeps those of the system.
	NoProxy []string
	// PAC is the URL of the proxy auto-config file set, empty to keep the system's.
	PAC string
	// AutoDetect turns the automatic detection of the proxy on; false keeps the system's.
	AutoDetect bool
	// Exclusive turns off the settings of the system that the fields above keep.
	Exclusive bool
}

// equal tells whether w and other set the system proxy the same.
func (w systemProxyWant) equal(other systemProxyWant) bool {
	return w.Address == other.Address && w.HTTP == other.HTTP && w.HTTPS == other.HTTPS && w.SOCKS == other.SOCKS &&
		w.FTP == other.FTP && w.PAC == other.PAC && w.AutoDetect == other.AutoDetect && w.Exclusive == other.Exclusive &&
		(w.NoProxy == nil) == (other.NoProxy == nil) && slices.Equal(w.NoProxy, other.NoProxy)
}

// systemProxyWantOf is how settings set the system proxy to rule, a local HTTP proxy at address; noProxy is the
// no_proxy list. An empty address turns it off.
func systemProxyWantOf(address string, rule Rule, settings config.SystemProxy, noProxy []string) systemProxyWant {
	if address == "" {
		return systemProxyWant{}
	}
	want := systemProxyWant{
		Address:    address,
		PAC:        settings.ExpandPAC(address),
		AutoDetect: settings.AutoDetect,
		Exclusive:  settings.Exclusive,
	}
	for _, protocol := range settings.ProtocolsOrDefault() {
		switch protocol {
		case config.SystemProxyHTTP:
			want.HTTP = true
		case config.SystemProxyHTTPS:
			want.HTTPS = true
		case config.SystemProxySOCKS:
			want.SOCKS = rule.SOCKS
		case config.SystemProxyFTP:
			want.FTP = true
		}
	}
	if settings.Bypass {
		want.NoProxy = append([]string{}, noProxy...)
	}
	return want
}

// settings are the proxy settings of the system want makes of saved, those the system had.
func (w systemProxyWant) settings(saved sysproxy.Settings) sysproxy.Settings {
	settings := saved
	if w.Exclusive {
		settings = sysproxy.Settings{}
	}
	for _, proxy := range []struct {
		on    bool
		field *string
	}{{w.HTTP, &settings.HTTP}, {w.HTTPS, &settings.HTTPS}, {w.SOCKS, &settings.SOCKS}, {w.FTP, &settings.FTP}} {
		if proxy.on {
			*proxy.field = w.Address
		}
	}
	if w.NoProxy != nil {
		settings.NoProxy = w.NoProxy
	}
	if w.PAC != "" {
		settings.PAC = w.PAC
	}
	if w.AutoDetect {
		settings.AutoDetect = true
	}
	return settings
}

// syncSystemProxySelection works out what the system proxy is to be: set to the selected rule, or off. A selected
// rule that is gone or no longer a local HTTP proxy is dropped from the selection and returned as removed; changed
// tells that it differs from what the system proxy was last set to.
func (e *Engine) syncSystemProxySelection() (want systemProxyWant, changed bool, removed string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	snapshot := e.snapshot()
	address := snapshot.LocalProxyAddress(e.systemProxyRule)
	if e.systemProxyRule != "" && address == "" {
		removed = e.systemProxyRule
		e.systemProxyRule = ""
	}
	rule, _ := snapshot.Rule(e.systemProxyRule)
	want = systemProxyWantOf(address, rule, e.systemProxySettings, e.noProxy)
	changed = !want.equal(e.systemProxyApplied) || removed != ""
	e.systemProxyApplied = want
	return
}

// syncSystemProxy is syncSystemProxySelection, logging the selected rule it dropped.
func (e *Engine) syncSystemProxy() (want systemProxyWant, changed bool) {
	want, changed, removed := e.syncSystemProxySelection()
	if removed != "" {
		log.Info("System proxy rule removed", "rule", removed)
	}
	return want, changed
}

// selectSystemProxy points the system proxy at the named rule, or turns it off for an empty name, and tells the
// observer; it does nothing once Stop ran. Call it on the actions worker.
func (e *Engine) selectSystemProxy(name string) {
	e.proxyMu.Lock()
	if e.stopped {
		e.proxyMu.Unlock()
		return
	}
	e.mu.Lock()
	e.systemProxyRule = name
	e.mu.Unlock()
	want, _ := e.syncSystemProxy()
	setSystemProxy(want)
	// updateStatus may wait on the UI thread, which may itself be in Quit waiting for proxyMu.
	e.proxyMu.Unlock()
	log.Info(i18n.ProxyMode(), "rule", name, "address", want.Address)
	e.updateStatus()
}

// restoreSystemProxy sets the system proxy again after a reload, when what it is to be changed: the address of the
// selected rule, or the system_proxy settings; a rule the reload removed turns it off.
func (e *Engine) restoreSystemProxy() {
	e.proxyMu.Lock()
	defer e.proxyMu.Unlock()
	if want, changed := e.syncSystemProxy(); changed {
		setSystemProxy(want)
	}
}

// setSystemProxy sets the system proxy as want tells, or turns it off for an empty address; the tests replace it.
var setSystemProxy = func(want systemProxyWant) { systemProxy.apply(want) }

// systemProxy is the proxy settings of this system, which setSystemProxy changes.
var systemProxy = systemProxyState{system: sysproxySystem{}}

// proxySystem reads and writes the proxy settings of the system, as package sysproxy does; the tests replace it.
type proxySystem interface {
	Get() (sysproxy.Settings, error)
	Set(sysproxy.Settings) error
	// Each turns on, or off when off is true, the settings of s one by one, the proxies, the bypass list, the PAC
	// and the automatic detection that s has, for a system whose settings could not be read.
	Each(s sysproxy.Settings, off bool) error
}

// systemProxyState sets the system proxy, keeping the settings the system had before, which it puts back when the
// system proxy is turned off.
type systemProxyState struct {
	mu     sync.Mutex
	system proxySystem
	// saved are the settings of the system before the system proxy was turned on; nil while it is off, or when they
	// could not be read, and then set holds what was turned on.
	saved *sysproxy.Settings
	// set is what was turned on one by one without saved settings, which turning off turns off one by one.
	set *sysproxy.Settings
}

func (s *systemProxyState) apply(want systemProxyWant) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if want.Address == "" {
		s.off()
		return
	}
	if s.saved == nil && s.set == nil {
		saved, err := s.system.Get()
		if err != nil {
			log.Error(err, "sysproxy.Get")
		} else {
			// A proxy already at the address is that of a run of JumpWay that did not turn it off, not the system's own.
			for _, proxy := range []*string{&saved.HTTP, &saved.HTTPS, &saved.SOCKS, &saved.FTP} {
				if *proxy == want.Address {
					*proxy = ""
				}
			}
			s.saved = &saved
		}
	}
	if s.saved != nil {
		if err := s.system.Set(want.settings(*s.saved)); err != nil {
			log.Error(err, "sysproxy.Set")
		}
		return
	}
	// Without the settings of the system, only what want sets is turned on, and what it no longer sets off.
	next := want.settings(sysproxy.Settings{})
	if s.set != nil {
		if err := s.system.Each(unset(*s.set, next), true); err != nil {
			log.Error(err, "sysproxy")
		}
	}
	s.set = &next
	if err := s.system.Each(next, false); err != nil {
		log.Error(err, "sysproxy")
	}
}

// off puts back the settings the system had, or turns off one by one what was turned on without them; with neither,
// as when JumpWay turned the system proxy on in an earlier run, it turns off the HTTP and HTTPS proxies.
func (s *systemProxyState) off() {
	var err error
	switch {
	case s.saved != nil:
		err = s.system.Set(*s.saved)
	case s.set != nil:
		err = s.system.Each(*s.set, true)
	default:
		err = s.system.Each(sysproxy.Settings{HTTP: "on", HTTPS: "on"}, true)
	}
	if err != nil {
		log.Error(err, "sysproxy")
	}
	s.saved, s.set = nil, nil
}

// unset are the settings of previous that next does not have.
func unset(previous, next sysproxy.Settings) sysproxy.Settings {
	var out sysproxy.Settings
	for _, field := range []struct{ previous, next, out *string }{
		{&previous.HTTP, &next.HTTP, &out.HTTP}, {&previous.HTTPS, &next.HTTPS, &out.HTTPS},
		{&previous.SOCKS, &next.SOCKS, &out.SOCKS}, {&previous.FTP, &next.FTP, &out.FTP}, {&previous.PAC, &next.PAC, &out.PAC},
	} {
		if *field.previous != "" && *field.next == "" {
			*field.out = *field.previous
		}
	}
	if previous.NoProxy != nil && next.NoProxy == nil {
		out.NoProxy = previous.NoProxy
	}
	out.AutoDetect = previous.AutoDetect && !next.AutoDetect
	return out
}

// sysproxySystem is the proxySystem of package sysproxy.
type sysproxySystem struct{}

func (sysproxySystem) Get() (sysproxy.Settings, error) { return sysproxy.Get() }

func (sysproxySystem) Set(s sysproxy.Settings) error { return sysproxy.Set(s) }

func (sysproxySystem) Each(s sysproxy.Settings, off bool) error {
	var errs []error
	step := func(set bool, on func() error, offFn func() error) {
		if !set {
			return
		}
		fn := on
		if off {
			fn = offFn
		}
		if err := fn(); err != nil {
			errs = append(errs, err)
		}
	}
	address := func(on func(string) error, value string) func() error { return func() error { return on(value) } }
	// In the order of sysproxy.Set: on Linux, which has one of them in effect, the proxies win over the PAC, which
	// wins over the automatic detection.
	step(s.AutoDetect, sysproxy.OnAutoDetect, sysproxy.OffAutoDetect)
	step(s.PAC != "", address(sysproxy.OnPAC, s.PAC), sysproxy.OffPAC)
	step(s.HTTPS != "", address(sysproxy.OnHTTPS, s.HTTPS), sysproxy.OffHTTPS)
	step(s.HTTP != "", address(sysproxy.OnHTTP, s.HTTP), sysproxy.OffHTTP)
	step(s.SOCKS != "", address(sysproxy.OnSOCKS, s.SOCKS), sysproxy.OffSOCKS)
	step(s.FTP != "", address(sysproxy.OnFTP, s.FTP), sysproxy.OffFTP)
	step(s.NoProxy != nil, func() error { return sysproxy.OnNoProxy(s.NoProxy) }, sysproxy.OffNoProxy)
	return errors.Join(errs...)
}
