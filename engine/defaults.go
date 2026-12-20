package engine

import (
	"runtime"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/plugin"
	"github.com/wzshiming/tproxy"
)

// Defaults reports what the absent fields of the global options stand for here, as the TUN and TPROXY entries apply them:
// their rules those of the mode of the transparent proxy and the plugins of the last reload, see config.TUNDefaultRules.
func (e *Engine) Defaults() api.Defaults {
	_, plugins, _, _, mode, ip := e.lastCapture()
	return defaults(runtime.GOOS, mode, ip, plugins)
}

func defaults(goos, mode string, ip config.IP, plugins []plugin.Plugin) api.Defaults {
	device := tunConfig(nil, config.TUN{})
	addresses := make([]string, 0, len(device.Addresses))
	for _, address := range device.Addresses {
		addresses = append(addresses, address.String())
	}
	name := device.Name
	if goos == "darwin" {
		// macOS ignores the name and picks a utunN.
		name = ""
	}
	return api.Defaults{
		UDP: config.UDP{Idle: config.DefaultUDPIdle},
		TUN: config.TUN{
			Name: name, Addresses: addresses, MTU: uint32(device.MTU), Rules: config.TUNDefaultRules(mode, plugins),
			Stack: string(tunStack(config.TUN{})),
		},
		TPROXY: config.TPROXY{Backend: tproxy.DefaultBackend, Rules: config.TPROXYDefaultRules(mode, ip, plugins)},
		FakeIP: config.FakeIP{Ranges: config.DefaultFakeIPRanges, Filter: config.DefaultFakeIPFilter},
	}
}
