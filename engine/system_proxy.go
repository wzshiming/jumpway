package engine

import (
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/sysproxy"
)

// ruleAddress is the address of the named rule when it is a local HTTP proxy, else empty; only the tests call it.
func (e *Engine) ruleAddress(name string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return localProxyAddress(e.rules, name)
}

// localProxyAddress is the address of the named rule when it is a local HTTP proxy, else empty, as
// Snapshot.LocalProxyAddress tells it of the rules' views.
func localProxyAddress(rules []*ruleState, name string) string {
	for _, rule := range rules {
		if rule.name != name {
			continue
		}
		if view := rule.view(); view.LocalProxy() {
			return view.DisplayAddress()
		}
	}
	return ""
}

// syncSystemProxySelection works out the address the system proxy is to point at: that of the selected rule, or
// none. A selected rule that is gone or no longer a local HTTP proxy is dropped from the selection and returned as
// removed; changed tells that the address differs from the one the system proxy was last set to.
func (e *Engine) syncSystemProxySelection() (address string, changed bool, removed string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	address = localProxyAddress(e.rules, e.systemProxyRule)
	if e.systemProxyRule != "" && address == "" {
		removed = e.systemProxyRule
		e.systemProxyRule = ""
	}
	changed = address != e.systemProxyAddress || removed != ""
	e.systemProxyAddress = address
	return
}

// syncSystemProxy is syncSystemProxySelection, logging the selected rule it dropped.
func (e *Engine) syncSystemProxy() (address string, changed bool) {
	address, changed, removed := e.syncSystemProxySelection()
	if removed != "" {
		log.Info("System proxy rule removed", "rule", removed)
	}
	return address, changed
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
	address, _ := e.syncSystemProxy()
	setSystemProxy(address)
	// updateStatus may wait on the UI thread, which may itself be in Quit waiting for proxyMu.
	e.proxyMu.Unlock()
	log.Info(i18n.ProxyMode(), "rule", name, "address", address)
	e.updateStatus()
}

// restoreSystemProxy puts the system proxy back on the selected rule's address after a reload, when that address
// changed; a rule the reload removed turns it off.
func (e *Engine) restoreSystemProxy() {
	e.proxyMu.Lock()
	defer e.proxyMu.Unlock()
	if address, changed := e.syncSystemProxy(); changed {
		setSystemProxy(address)
	}
}

// setSystemProxy points the system's HTTP and HTTPS proxy at address, or turns them off for an empty one; the tests
// replace it.
var setSystemProxy = func(address string) {
	if address == "" {
		if err := sysproxy.OffHTTPS(); err != nil {
			log.Error(err, "sysproxy.OffHTTPS")
		}
		if err := sysproxy.OffHTTP(); err != nil {
			log.Error(err, "sysproxy.OffHTTP")
		}
		return
	}
	if err := sysproxy.OnHTTPS(address); err != nil {
		log.Error(err, "sysproxy.OnHTTPS")
	}
	if err := sysproxy.OnHTTP(address); err != nil {
		log.Error(err, "sysproxy.OnHTTP")
	}
}
