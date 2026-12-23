package control

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/wzshiming/sysproxy"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/settings"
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

// systemProxyWantOf is how conf sets the system proxy to rule, a local HTTP proxy at address; noProxy is the
// no_proxy list. An empty address turns it off.
func systemProxyWantOf(address string, rule api.Rule, conf settings.SystemProxy, noProxy []string) systemProxyWant {
	if address == "" {
		return systemProxyWant{}
	}
	want := systemProxyWant{
		Address:    address,
		PAC:        conf.ExpandPAC(address),
		AutoDetect: conf.AutoDetect,
		Exclusive:  conf.Exclusive,
	}
	for _, protocol := range conf.ProtocolsOrDefault() {
		switch protocol {
		case settings.SystemProxyHTTP:
			want.HTTP = true
		case settings.SystemProxyHTTPS:
			want.HTTPS = true
		case settings.SystemProxySOCKS:
			want.SOCKS = rule.SOCKS
		case settings.SystemProxyFTP:
			want.FTP = true
		}
	}
	if conf.Bypass {
		want.NoProxy = systemBypassOf(noProxy)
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
func (c *Controller) syncSystemProxySelection() (want systemProxyWant, changed bool, removed string) {
	running := c.runtime.Snapshot()
	c.mu.Lock()
	defer c.mu.Unlock()
	address := running.LocalProxyAddress(c.systemProxyRule)
	if c.systemProxyRule != "" && address == "" {
		removed = c.systemProxyRule
		c.systemProxyRule = ""
	}
	rule, _ := running.Rule(c.systemProxyRule)
	want = systemProxyWantOf(address, rule, c.systemProxySettings, running.NoProxy)
	changed = !want.equal(c.systemProxyApplied) || removed != ""
	c.systemProxyApplied = want
	return
}

// syncSystemProxy is syncSystemProxySelection, logging the selected rule it dropped.
func (c *Controller) syncSystemProxy() (want systemProxyWant, changed bool) {
	want, changed, removed := c.syncSystemProxySelection()
	if removed != "" {
		log.Info("System proxy rule removed", "rule", removed)
	}
	return want, changed
}

// selectSystemProxy points the system proxy at the named rule, or turns it off for an empty name, and tells the
// observer; it does nothing once Stop ran. Call it on the actions worker.
func (c *Controller) selectSystemProxy(name string) {
	c.proxyMu.Lock()
	if c.stopped {
		c.proxyMu.Unlock()
		return
	}
	c.mu.Lock()
	c.systemProxyRule = name
	c.mu.Unlock()
	want, _ := c.syncSystemProxy()
	c.putSystemProxy(want, name)
	// updateStatus may wait on the UI thread, which may itself be in Quit waiting for proxyMu.
	c.proxyMu.Unlock()
	log.Info(i18n.ProxyMode(), "rule", name, "address", want.Address)
	c.updateStatus()
}

// restoreSystemProxy sets the system proxy again after a reload, when what it is to be changed: the address of the
// selected rule, or the system_proxy settings; a rule the reload removed turns it off.
func (c *Controller) restoreSystemProxy() {
	c.proxyMu.Lock()
	defer c.proxyMu.Unlock()
	if c.stopped {
		return
	}
	if want, changed := c.syncSystemProxy(); changed {
		c.mu.Lock()
		rule := c.systemProxyRule
		c.mu.Unlock()
		c.putSystemProxy(want, rule)
	}
}

// processProxy is the proxy a program that follows the system proxy sends an HTTP request through, as JumpWay last set
// it: that of the scheme of the request, else the SOCKS one. A PAC file and the automatic detection are not followed.
// The hosts that bypass it are asked through it all the same, as the rule sends them out directly itself.
func (c *Controller) processProxy(request *http.Request) (*url.URL, error) {
	c.mu.Lock()
	want := c.systemProxyApplied
	c.mu.Unlock()
	switch {
	case want.Address == "":
		return nil, nil
	case request.URL.Scheme == "http" && want.HTTP, request.URL.Scheme == "https" && want.HTTPS:
		return &url.URL{Scheme: "http", Host: want.Address}, nil
	case want.SOCKS:
		return &url.URL{Scheme: "socks5h", Host: want.Address}, nil
	}
	return nil, nil
}

// startSystemProxy turns the system proxy off, or, when resumed, has the reload to come point it at the rule an earlier
// run did. Either way what the system had before that run is put back once it is off.
func (c *Controller) startSystemProxy(resumed bool) {
	left := c.readSystemProxy()
	systemProxy.take(left.Saved, left.Set)
	if !resumed || left.Rule == "" {
		c.selectSystemProxy("")
		return
	}
	c.proxyMu.Lock()
	defer c.proxyMu.Unlock()
	if c.stopped {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.systemProxyRule, c.systemProxySettings = left.Rule, left.Settings
	// Not what it is set to, but on: a reload that finds the rule gone turns it off.
	c.systemProxyApplied = systemProxyWant{Address: left.Address}
}

// systemProxyFile is the file of the config directory that holds a systemProxyLeft while the system proxy is on.
const systemProxyFile = "system-proxy.json"

// systemProxyLeft is what the next run has to know of the system proxy this one leaves on: the rule it points at, and
// what to put back, see systemProxyState.
type systemProxyLeft struct {
	Rule    string `json:"rule"`
	Address string `json:"address"`
	// Settings are those it was set by, which count until the next run loads its own.
	Settings settings.SystemProxy `json:"settings"`
	Saved    *sysproxy.Settings   `json:"saved,omitempty"`
	Set      *sysproxy.Settings   `json:"set,omitempty"`
}

// putSystemProxy is setSystemProxy for rule, and keeps for the next run what that has to know. Call it with proxyMu
// held.
func (c *Controller) putSystemProxy(want systemProxyWant, rule string) {
	setSystemProxy(want)
	if c.store == nil {
		return
	}
	path := filepath.Join(c.store.Dir(), systemProxyFile)
	if want.Address == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Warn("Forget the system proxy", "err", err)
		}
		return
	}
	c.mu.Lock()
	left := systemProxyLeft{Rule: rule, Address: want.Address, Settings: c.systemProxySettings}
	c.mu.Unlock()
	left.Saved, left.Set = systemProxy.kept()
	data, err := json.Marshal(left)
	if err == nil {
		err = os.WriteFile(path, data, 0o600)
	}
	if err != nil {
		log.Warn("Keep the system proxy for the next run", "err", err)
	}
}

// readSystemProxy is what the run before left, empty when it left the system proxy off.
func (c *Controller) readSystemProxy() (left systemProxyLeft) {
	data, err := os.ReadFile(filepath.Join(c.store.Dir(), systemProxyFile))
	if err == nil {
		err = json.Unmarshal(data, &left)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Warn("Read the system proxy of the run before", "err", err)
		return systemProxyLeft{}
	}
	return left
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

// kept is what off puts back, and take takes it from an earlier run.
func (s *systemProxyState) kept() (saved, set *sysproxy.Settings) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saved, s.set
}

func (s *systemProxyState) take(saved, set *sysproxy.Settings) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saved, s.set = saved, set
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
