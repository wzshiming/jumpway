package engine

import (
	"fmt"
	"slices"

	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/i18n"
)

// startWorker starts the actions worker, once.
func (e *Engine) startWorker() {
	e.workerOnce.Do(func() {
		go func() {
			for fn := range e.actions {
				fn()
			}
		}()
	})
}

// Do runs fn on the actions worker, which serializes every change, without waiting for it.
func (e *Engine) Do(fn func()) { e.do(fn) }

// do queues fn for the actions worker without waiting, so callers, such as menu callbacks, neither block the UI
// thread nor overlap with each other. Actions run in the order do was called: two menu clicks in a row apply in
// the order they were made.
func (e *Engine) do(fn func()) {
	e.queueMu.Lock()
	defer e.queueMu.Unlock()
	e.queue = append(e.queue, fn)
	if !e.feeding {
		e.feeding = true
		go e.feed()
	}
}

// feed hands the queued actions to the worker, oldest first, and ends once the queue is empty.
func (e *Engine) feed() {
	for {
		e.queueMu.Lock()
		if len(e.queue) == 0 {
			e.feeding = false
			e.queueMu.Unlock()
			return
		}
		fn := e.queue[0]
		e.queue[0] = nil
		e.queue = e.queue[1:]
		e.queueMu.Unlock()
		e.actions <- fn
	}
}

// doSync queues fn for the actions worker, behind the actions queued before it, and waits; never call it from the
// worker itself.
func (e *Engine) doSync(fn func() error) error {
	result := make(chan error, 1)
	e.do(func() {
		result <- fn()
	})
	return <-result
}

// Reload applies the stored config on the actions worker and waits for it.
func (e *Engine) Reload() error {
	return e.doSync(e.reload)
}

// ReloadAsync applies the stored config on the actions worker without waiting.
func (e *Engine) ReloadAsync() {
	e.do(func() { _ = e.reload() })
}

// SelectSystemProxy points the system proxy at the named local HTTP proxy rule, or turns it off for an empty name, on the actions worker.
func (e *Engine) SelectSystemProxy(name string) {
	e.do(func() { e.selectSystemProxy(name) })
}

// SelectTUN makes the named rule carry the TUN entry, or turns it off for an empty name, saving the selection in the config, on the actions worker.
func (e *Engine) SelectTUN(name string) {
	e.do(func() { _ = e.selectTUN(name) })
}

// SelectTPROXY makes the named rule carry the TPROXY entry, or turns it off for an empty name, saving the selection in the config, on the actions worker.
func (e *Engine) SelectTPROXY(name string) {
	e.do(func() { _ = e.selectTPROXY(name) })
}

// SelectLanguageAsync is SelectLanguage without waiting, for the tray: a failure is recorded as a reload's.
func (e *Engine) SelectLanguageAsync(code string) {
	e.do(func() { _ = e.selectLanguage(code) })
}

// SelectMode makes the named rule the one the mode runs from, or turns the mode off for an empty name, on the actions
// worker, and waits; see api.Runtime. Unlike the tray, which offers no other, it refuses a rule the mode cannot run
// from, and the system proxy of an engine that leaves it alone.
func (e *Engine) SelectMode(mode, name string) error {
	modes := e.Status().Modes
	var selected api.Mode
	var apply func() error
	switch mode {
	case api.ModeSystemProxy:
		selected, apply = modes.SystemProxy, func() error { e.selectSystemProxy(name); return nil }
	case api.ModeTUN:
		selected, apply = modes.TUN, func() error { return e.selectTUN(name) }
	case api.ModeTPROXY:
		selected, apply = modes.TPROXY, func() error { return e.selectTPROXY(name) }
	default:
		return fmt.Errorf("mode %q is unknown", mode)
	}
	if !selected.Supported {
		return fmt.Errorf("mode %q is not offered here", mode)
	}
	if name != "" && !slices.Contains(selected.Rules, name) {
		return fmt.Errorf("mode %q cannot run from rule %q", mode, name)
	}
	return e.doSync(apply)
}

// SetKillSwitchAsync is SetKillSwitch without waiting, for the tray: a failure is recorded as a reload's.
func (e *Engine) SetKillSwitchAsync(on bool) {
	e.do(func() { _ = e.setKillSwitch(on) })
}

// SetKillSwitch turns the kill switch on or off, saving it in the config and reloading it, on the actions worker, and
// waits; see api.Runtime. It refuses to turn it on where the packet filter it blocks with is not.
func (e *Engine) SetKillSwitch(on bool) error {
	if on && !tproxySupported {
		return fmt.Errorf("the kill switch is not offered here")
	}
	return e.doSync(func() error { return e.setKillSwitch(on) })
}

// SelectLanguage makes the tray and the web UI show the language of code, or that of the system for an empty code,
// saving it in the config and reloading it, on the actions worker, and waits; see api.Runtime.
func (e *Engine) SelectLanguage(code string) error {
	if code != "" && !slices.Contains(i18n.Languages, code) {
		return fmt.Errorf("language %q is unknown", code)
	}
	return e.doSync(func() error { return e.selectLanguage(code) })
}
