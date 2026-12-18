package engine

import (
	"runtime"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/tproxy"
)

// Defaults reports what the absent fields of the global options stand for here, as the TUN and TPROXY entries apply them.
func (e *Engine) Defaults() api.Defaults {
	return defaults(runtime.GOOS)
}

func defaults(goos string) api.Defaults {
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
		DNS: config.DNS{Idle: config.DefaultDNSIdle, FakeIP: config.FakeIP{Ranges: config.DefaultFakeIPRanges, Filter: config.DefaultFakeIPFilter}},
		TUN: config.TUN{
			Name: name, Addresses: addresses, MTU: uint32(device.MTU), Rules: config.DefaultTUNRules,
			Stack: string(tunStack(config.TUN{})),
		},
		TPROXY: config.TPROXY{Backend: tproxy.DefaultBackend, Rules: config.DefaultTPROXYRules},
	}
}
