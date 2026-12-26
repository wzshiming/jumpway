package control

import (
	"fmt"
	"slices"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/appapi"
	"github.com/wzshiming/jumpway/i18n"
)

// startWorker starts the actions worker, once.
func (c *Controller) startWorker() {
	c.workerOnce.Do(func() {
		go func() {
			for fn := range c.actions {
				fn()
			}
		}()
	})
}

// Do runs fn on the actions worker, which serializes every change, without waiting for it.
func (c *Controller) Do(fn func()) { c.do(fn) }

// do queues fn for the actions worker without waiting, so callers, such as menu callbacks, neither block the UI
// thread nor overlap with each other. Actions run in the order do was called: two menu clicks in a row apply in
// the order they were made.
func (c *Controller) do(fn func()) {
	c.queueMu.Lock()
	defer c.queueMu.Unlock()
	c.queue = append(c.queue, fn)
	if !c.feeding {
		c.feeding = true
		go c.feed()
	}
}

// feed hands the queued actions to the worker, oldest first, and ends once the queue is empty.
func (c *Controller) feed() {
	for {
		c.queueMu.Lock()
		if len(c.queue) == 0 {
			c.feeding = false
			c.queueMu.Unlock()
			return
		}
		fn := c.queue[0]
		c.queue[0] = nil
		c.queue = c.queue[1:]
		c.queueMu.Unlock()
		c.actions <- fn
	}
}

// doSync queues fn for the actions worker, behind the actions queued before it, and waits; never call it from the
// worker itself.
func (c *Controller) doSync(fn func() error) error {
	result := make(chan error, 1)
	c.do(func() {
		result <- fn()
	})
	return <-result
}

// Reload applies the stored config on the actions worker and waits for it.
func (c *Controller) Reload() error {
	return c.doSync(c.reload)
}

// ReloadAsync applies the stored config on the actions worker without waiting.
func (c *Controller) ReloadAsync() {
	c.do(func() { _ = c.reload() })
}

// SelectSystemProxy points the system proxy at the named local HTTP proxy rule, or turns it off for an empty name, on the actions worker.
func (c *Controller) SelectSystemProxy(name string) {
	c.do(func() { c.selectSystemProxy(name) })
}

// SelectTransparentProxy makes the named rule carry the transparent proxy, with the share of the traffic of the
// config, or turns it off for an empty name, saving the selection in the config, on the actions worker.
func (c *Controller) SelectTransparentProxy(name string) {
	c.do(func() { _ = c.selectTransparentProxy(name) })
}

// SelectLanguageAsync is SelectLanguage without waiting, for the tray: a failure is recorded as a reload's.
func (c *Controller) SelectLanguageAsync(code string) {
	c.do(func() { _ = c.selectLanguage(code) })
}

// SetStartupAsync is SetStartup without waiting, for the tray: a failure is logged.
func (c *Controller) SetStartupAsync(enabled bool) {
	c.do(func() { _ = c.setStartup(enabled) })
}

// SelectMode makes the named rule the one the mode runs from, or turns the mode off for an empty name, on the actions
// worker, and waits; see appapi.Control. Unlike the tray, which offers no other, it refuses a rule the mode cannot run
// from, and the system proxy of a controller that leaves it alone.
func (c *Controller) SelectMode(mode, name string) error {
	modes := c.Status().Modes
	var selected api.Mode
	var apply func() error
	switch mode {
	case appapi.ModeSystemProxy:
		selected, apply = modes.SystemProxy, func() error { c.selectSystemProxy(name); return nil }
	case appapi.ModeTransparentProxy:
		selected, apply = modes.TransparentProxy, func() error { return c.selectTransparentProxy(name) }
	case appapi.ModeTUN:
		selected, apply = modes.TransparentProxy, func() error { return c.selectTUN(name) }
	case appapi.ModeTPROXY:
		selected, apply = modes.TransparentProxy, func() error { return c.selectTPROXY(name) }
	default:
		return fmt.Errorf("mode %q is unknown", mode)
	}
	if !selected.Supported {
		return fmt.Errorf("mode %q is not offered here", mode)
	}
	if name != "" && !slices.Contains(selected.Rules, name) {
		return fmt.Errorf("mode %q cannot run from rule %q", mode, name)
	}
	return c.doSync(apply)
}

// SelectLanguage makes the tray and the web UI show the language of code, or that of the system for an empty code,
// saving it in the config and reloading it, on the actions worker, and waits; see appapi.Control.
func (c *Controller) SelectLanguage(code string) error {
	if code != "" && !slices.Contains(i18n.Languages, code) {
		return fmt.Errorf("language %q is unknown", code)
	}
	return c.doSync(func() error { return c.selectLanguage(code) })
}

// SetStartup installs the OS service that launches JumpWay at startup, or removes it, on the actions worker, and
// waits; see appapi.Control. It refuses where JumpWay cannot launch at startup.
func (c *Controller) SetStartup(enabled bool) error {
	if !c.Snapshot().Startup.Supported {
		return errNoStartup
	}
	return c.doSync(func() error { return c.setStartup(enabled) })
}
