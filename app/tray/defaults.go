package tray

import (
	"runtime"

	"github.com/wzshiming/jumpway/app/web/services/configs"
	"github.com/wzshiming/jumpway/config"
)

// Defaults reports what the absent fields of the global options stand for here, as the TUN entry applies them.
func (a *App) Defaults() configs.Defaults {
	return defaults(runtime.GOOS)
}

func defaults(goos string) configs.Defaults {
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
	return configs.Defaults{
		UDP: config.UDP{Idle: config.DefaultUDPIdle},
		DNS: config.DNS{Mode: config.DNSModeTCP, Idle: config.DefaultDNSIdle},
		TUN: config.TUN{
			Name: name, Addresses: addresses, MTU: uint32(device.MTU), Rules: config.DefaultTUNRules,
		},
	}
}
