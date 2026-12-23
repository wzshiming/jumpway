package explain

import (
	"runtime"
	"time"

	boredconfig "github.com/wzshiming/bored/config"
	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/translate"
	"github.com/wzshiming/jumpway/settings/config"
	"github.com/wzshiming/jumpway/settings/plugin"
	"github.com/wzshiming/tproxy"
)

// Defaults reports what the absent fields of the global options stand for here, as the TUN and TPROXY entries apply them:
// their rules those of the mode of the transparent proxy and the plugins of the settings, see config.TUNDefaultRules.
func (e *Explainer) Defaults() api.Defaults {
	conf := e.conf()
	return defaults(runtime.GOOS, conf.Capture.Mode, conf.IP, conf.EnabledPlugins())
}

func defaults(goos, mode string, ip config.IP, plugins []plugin.Plugin) api.Defaults {
	name := translate.TUNName(goos)
	if goos == "darwin" {
		// macOS ignores the name and picks a utunN.
		name = ""
	}
	absent := boredconfig.Default()
	return api.Defaults{
		UDP: config.UDP{Idle: uint32(time.Duration(absent.UDP.Idle) / time.Second)},
		TUN: config.TUN{
			Name: name, Addresses: absent.TUN.Addresses, MTU: absent.TUN.MTU, Rules: config.TUNDefaultRules(mode, plugins), Stack: absent.TUN.Stack,
		},
		TPROXY: config.TPROXY{Backend: tproxy.DefaultBackend, Rules: config.TPROXYDefaultRules(mode, ip, plugins)},
		FakeIP: config.FakeIP{Ranges: absent.DNS.FakeIP.Ranges, Filter: absent.DNS.FakeIP.Filter},
	}
}
