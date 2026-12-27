package control

import (
	"errors"
	"fmt"

	"github.com/wzshiming/jumpway/app/supervisor"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/config"
)

// reload applies the stored settings: the language, the address of the web UI, what the runtime runs, and the system
// proxy. It reports what failed of each; settings that Check refuses change nothing, but the web UI is served all the same.
// Only the actions worker calls it.
func (c *Controller) reload() error {
	if c.halted.Load() {
		return nil
	}
	log.Info(i18n.ReloadConfig())
	// A service installed or removed since, as by `jumpway install`, shows from here on.
	c.readStartup()
	conf, err := c.loadValidSettings()
	if err != nil {
		c.mu.Lock()
		first := c.webListenAddress == ""
		c.mu.Unlock()
		if first {
			// The web UI tells why, and is where to repair them.
			c.listenWebUI(c.store.LoadApp().WebUI.String())
		}
		return c.failReload(err)
	}
	c.mu.Lock()
	c.lastErr = nil
	c.language = conf.Language
	c.systemProxySettings = conf.SystemProxy
	c.mu.Unlock()
	// Before the observer rebuilds the tray, which then reads in the language.
	i18n.SetLanguage(conf.Language)

	c.listenWebUI(conf.WebUI.String())
	err = c.collectReloadFailures(c.runtime.Apply(&conf.Config))
	c.updateStatus()
	return err
}

// Check implements appapi.Control.
func (c *Controller) Check(conf *settings.Settings) error {
	if err := settings.Validate(conf); err != nil {
		return err
	}
	return supervisor.Check(c.store.Dir(), &conf.Config)
}

// loadValidSettings loads the stored settings and checks them.
func (c *Controller) loadValidSettings() (*settings.Settings, error) {
	conf, err := c.store.Load()
	if err == nil {
		err = c.Check(conf)
	}
	if err != nil {
		return nil, err
	}
	return conf, nil
}

// collectReloadFailures joins applyErr, that of the runtime, with the web UI's listen error and the observer's rebuild
// error.
func (c *Controller) collectReloadFailures(applyErr error) error {
	c.mu.Lock()
	webErr := c.webErr
	c.mu.Unlock()
	if webErr != nil {
		webErr = fmt.Errorf("web_ui: %w", webErr)
	}
	return errors.Join(applyErr, webErr, c.refresh())
}

// failReload records a config error and tells the observer while the previous rules keep running.
func (c *Controller) failReload(err error) error {
	log.Error(err, i18n.ReloadConfig())
	c.mu.Lock()
	c.lastErr = err
	c.mu.Unlock()
	// Not the system proxy, whose rule a runtime that is not taken up yet may serve.
	if rebuildErr := c.rebuild(); rebuildErr != nil {
		err = errors.Join(err, rebuildErr)
	}
	c.updateStatus()
	return err
}

// refresh is rebuild after putting the system proxy back on the selected rule's address.
func (c *Controller) refresh() error {
	// With no observer it returns before restoring the system proxy: the headless service, which has none, relies on
	// this to leave the system proxy alone.
	if c.observer == nil {
		return nil
	}
	c.restoreSystemProxy()
	return c.rebuild()
}

// rebuild tells the observer of a reload; an error is recorded with the reload's.
func (c *Controller) rebuild() error {
	if c.observer == nil {
		return nil
	}
	err := c.observer.Rebuild()
	if err == nil {
		return nil
	}
	c.mu.Lock()
	c.lastErr = errors.Join(c.lastErr, err)
	c.mu.Unlock()
	return err
}

// updateStatus tells the observer the status changed.
func (c *Controller) updateStatus() {
	if c.observer != nil {
		c.observer.Update()
	}
}

// selectTUN has the named rule carry the transparent proxy with the preset tun, and selectTPROXY with the preset
// tproxy, or turns it off when name is empty, and restarts the rules it moves between.
func (c *Controller) selectTUN(name string) error { return c.selectCapture(config.CaptureTUN, name) }

func (c *Controller) selectTPROXY(name string) error {
	return c.selectCapture(config.CaptureTPROXY, name)
}

// selectTransparentProxy has the named rule carry the transparent proxy with the share of the config, or turns it off
// when name is empty, and restarts the rules it moves between.
func (c *Controller) selectTransparentProxy(name string) error { return c.selectCapture("", name) }

// selectCapture makes name the rule that carries the transparent proxy, with the preset mode unless it is empty, saves
// the selection in the config, and reloads; an empty name turns the transparent proxy off, keeping its share of the
// traffic, and a selection the config refuses is not saved. The error is the reload's, recorded as such.
func (c *Controller) selectCapture(mode, name string) error {
	if c.Stopped() {
		return nil
	}
	log.Info(i18n.TransparentProxy(), "rule", name, "mode", mode)
	conf, err := c.loadValidSettings()
	if err != nil {
		// Nothing is saved or applied, as a reload of this config would apply nothing.
		return c.failReload(err)
	}
	capture := conf.Capture
	capture.Rule = name
	if name != "" && mode != "" {
		capture.Mode = mode
	}
	if name == "" && capture.Mode == config.CaptureTUN {
		// The preset of the default: an empty section says as much.
		capture.Mode = ""
	}
	if capture != conf.Capture {
		conf.Capture = capture
		if err := c.Check(conf); err != nil {
			return c.failReload(err)
		}
		if err := c.store.SaveCapture(capture); err != nil {
			return c.failReload(err)
		}
	}
	return c.reload()
}
