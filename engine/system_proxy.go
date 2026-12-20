package engine

import (
	"slices"
	"sync"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/sysproxy"
)

// systemProxyWant is what the system proxy is to be: the address of a rule and the proxies of the system to set to
// it, with the hosts that bypass them; an empty Address turns it off.
type systemProxyWant struct {
	Address string
	// HTTP, HTTPS and SOCKS tell which proxies of the system are set to Address.
	HTTP, HTTPS, SOCKS bool
	// NoProxy, when not nil, are the hosts that bypass the system proxy; nil keeps those of the system.
	NoProxy []string
}

// equal tells whether w and other set the system proxy the same.
func (w systemProxyWant) equal(other systemProxyWant) bool {
	return w.Address == other.Address && w.HTTP == other.HTTP && w.HTTPS == other.HTTPS && w.SOCKS == other.SOCKS &&
		(w.NoProxy == nil) == (other.NoProxy == nil) && slices.Equal(w.NoProxy, other.NoProxy)
}

// systemProxyWantOf is how settings set the system proxy to rule, a local HTTP proxy at address; noProxy is the
// no_proxy list. An empty address turns it off.
func systemProxyWantOf(address string, rule Rule, settings config.SystemProxy, noProxy []string) systemProxyWant {
	if address == "" {
		return systemProxyWant{}
	}
	want := systemProxyWant{Address: address}
	for _, protocol := range settings.ProtocolsOrDefault() {
		switch protocol {
		case config.SystemProxyHTTP:
			want.HTTP = true
		case config.SystemProxyHTTPS:
			want.HTTPS = true
		case config.SystemProxySOCKS:
			want.SOCKS = rule.SOCKS
		}
	}
	if settings.Bypass {
		want.NoProxy = append([]string{}, noProxy...)
	}
	return want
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
var systemProxy systemProxyState

// systemProxyState sets the system proxy, keeping the settings the system had before, which it puts back when the
// system proxy is turned off.
type systemProxyState struct {
	mu sync.Mutex
	// saved are the settings of the system before the system proxy was turned on; nil while it is off, or when they
	// could not be read, and then set holds what was turned on.
	saved *sysproxy.Settings
	// set is what was turned on without saved settings, which turning off turns off one by one.
	set systemProxyWant
}

func (s *systemProxyState) apply(want systemProxyWant) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if want.Address == "" {
		s.off()
		return
	}
	if s.saved == nil && s.set.Address == "" {
		saved, err := sysproxy.Get()
		if err != nil {
			log.Error(err, "sysproxy.Get")
		} else {
			// A proxy already at the address is that of a run of JumpWay that did not turn it off, not the system's own.
			for _, proxy := range []*string{&saved.HTTP, &saved.HTTPS, &saved.SOCKS} {
				if *proxy == want.Address {
					*proxy = ""
				}
			}
			s.saved = &saved
		}
	}
	if s.saved == nil {
		s.onEach(want)
		return
	}
	settings := *s.saved
	if want.HTTP {
		settings.HTTP = want.Address
	}
	if want.HTTPS {
		settings.HTTPS = want.Address
	}
	if want.SOCKS {
		settings.SOCKS = want.Address
	}
	if want.NoProxy != nil {
		settings.NoProxy = want.NoProxy
	}
	if err := sysproxy.Set(settings); err != nil {
		log.Error(err, "sysproxy.Set")
	}
}

// off puts back the settings the system had, or turns off one by one what was turned on without them.
func (s *systemProxyState) off() {
	if s.saved != nil {
		if err := sysproxy.Set(*s.saved); err != nil {
			log.Error(err, "sysproxy.Set")
		}
		s.saved = nil
		return
	}
	set := s.set
	s.set = systemProxyWant{}
	for _, step := range []struct {
		on  bool
		off func() error
	}{
		{set.HTTPS || set.Address == "", sysproxy.OffHTTPS},
		{set.HTTP || set.Address == "", sysproxy.OffHTTP},
		{set.SOCKS, sysproxy.OffSOCKS},
		{set.NoProxy != nil, sysproxy.OffNoProxy},
	} {
		if !step.on {
			continue
		}
		if err := step.off(); err != nil {
			log.Error(err, "sysproxy.Off")
		}
	}
}

// onEach turns on one by one the proxies want sets, when the settings of the system could not be read, and
// turns off those of what was turned on before that want leaves out.
func (s *systemProxyState) onEach(want systemProxyWant) {
	previous := s.set
	s.set = want
	for _, step := range []struct {
		on, was bool
		set     func(string) error
		off     func() error
	}{
		{want.HTTPS, previous.HTTPS, sysproxy.OnHTTPS, sysproxy.OffHTTPS},
		{want.HTTP, previous.HTTP, sysproxy.OnHTTP, sysproxy.OffHTTP},
		{want.SOCKS, previous.SOCKS, sysproxy.OnSOCKS, sysproxy.OffSOCKS},
	} {
		var err error
		switch {
		case step.on:
			err = step.set(want.Address)
		case step.was:
			err = step.off()
		}
		if err != nil {
			log.Error(err, "sysproxy")
		}
	}
	var err error
	switch {
	case want.NoProxy != nil:
		err = sysproxy.OnNoProxy(want.NoProxy)
	case previous.NoProxy != nil:
		err = sysproxy.OffNoProxy()
	}
	if err != nil {
		log.Error(err, "sysproxy.NoProxy")
	}
}
