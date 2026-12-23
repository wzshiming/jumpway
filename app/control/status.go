package control

import (
	"runtime"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/appapi"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/settings"
)

// Snapshot is the state a user interface shows: that of the runtime and what is around it.
type Snapshot struct {
	api.Snapshot
	// WebAddress is the address the web UI listens on.
	WebAddress string
	// WebErr is why the web UI does not listen; LastErr why the last reload applied nothing.
	WebErr, LastErr error
	// SystemProxyRule names the rule the system proxy points at; empty in manual mode.
	SystemProxyRule string
	// SystemProxy are the system_proxy settings, by which Copy Proxy Command copies.
	SystemProxy settings.SystemProxy
	// Language is the language the config sets, see settings.App.Language; empty follows the system's.
	Language string
	// Startup tells whether JumpWay can launch at startup here, and whether it does, see Options.Startup.
	Startup appapi.Startup
}

// Snapshot is the state a user interface shows, copied.
func (c *Controller) Snapshot() Snapshot {
	snapshot, _ := c.snapshot()
	return snapshot
}

// snapshot is Snapshot, and whether the web UI has a listener.
func (c *Controller) snapshot() (_ Snapshot, listening bool) {
	running := c.runtime.Snapshot()
	c.mu.Lock()
	defer c.mu.Unlock()
	return Snapshot{
		Snapshot:   running,
		WebAddress: c.webAddress, WebErr: c.webErr, LastErr: c.lastErr,
		SystemProxyRule: c.systemProxyRule, SystemProxy: c.systemProxySettings,
		Language: c.language, Startup: c.startupState,
	}, c.webListener != nil
}

// Status is what the user interfaces show: the web UI listener, the language, the launch at startup, the proxy modes
// and every enabled rule.
func (c *Controller) Status() appapi.Status {
	snapshot, listening := c.snapshot()
	return snapshot.status(listening, !c.noSystemProxy)
}

// status is the appapi.Status of s, whose web UI has a listener when listening is true; systemProxy tells whether the
// controller sets the system proxy.
func (s Snapshot) status(listening, systemProxy bool) appapi.Status {
	running := s.Snapshot.Status()
	status := appapi.Status{
		Address:  s.WebAddress,
		Running:  listening && s.WebErr == nil,
		OS:       runtime.GOOS,
		Language: appapi.Language{Current: i18n.CurrentLanguage(), Setting: s.Language, System: i18n.SystemLanguage()},
		Startup:  s.Startup,
		Modes: appapi.Modes{
			SystemProxy:      api.Mode{Supported: systemProxy, Rule: s.SystemProxyRule, Rules: []string{}},
			TransparentProxy: running.TransparentProxy,
		},
		Rules: running.Rules,
	}
	if s.LastErr != nil {
		status.Error = s.LastErr.Error()
	} else if s.WebErr != nil {
		status.Error = s.WebErr.Error()
	}
	for _, rule := range s.Rules {
		if rule.LocalProxy() {
			status.Modes.SystemProxy.Rules = append(status.Modes.SystemProxy.Rules, rule.Name)
		}
	}
	return status
}
