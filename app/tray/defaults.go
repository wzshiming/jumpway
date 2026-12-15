package tray

import (
	"github.com/wzshiming/jumpway/app/web/services/configs"
	"github.com/wzshiming/jumpway/config"
)

// Defaults reports what the absent fields of the global options stand for here.
func (a *App) Defaults() configs.Defaults {
	return configs.Defaults{
		UDP: config.UDP{Idle: config.DefaultUDPIdle},
	}
}
