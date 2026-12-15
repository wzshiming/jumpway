package engine

import (
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/sysproxy"
)

func (e *Engine) ruleAddress(name string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return localProxyAddress(e.rules, name)
}

func localProxyAddress(rules []*ruleState, name string) string {
	for _, rule := range rules {
		if rule.name == name && rule.localProxy() {
			return rule.displayAddress()
		}
	}
	return ""
}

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

func (e *Engine) selectSystemProxy(name string) {
	e.proxyMu.Lock()
	if e.stopped {
		e.proxyMu.Unlock()
		return
	}
	e.mu.Lock()
	e.systemProxyRule = name
	e.mu.Unlock()
	address, _, removed := e.syncSystemProxySelection()
	if removed != "" {
		log.Info("System proxy rule removed", "rule", removed)
	}
	setSystemProxy(address)
	// updateStatus may wait on the UI thread, which may itself be in Quit waiting for proxyMu.
	e.proxyMu.Unlock()
	log.Info(i18n.ProxyMode(), "rule", name, "address", address)
	e.updateStatus()
}

func (e *Engine) restoreSystemProxy() {
	e.proxyMu.Lock()
	defer e.proxyMu.Unlock()
	address, changed, removed := e.syncSystemProxySelection()
	if removed != "" {
		log.Info("System proxy rule removed", "rule", removed)
	}
	if changed {
		setSystemProxy(address)
	}
}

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
