// Package boot is the start-up and stop that the tray and the headless server share around a controller: the log file,
// the config, the web UI, the watchdog and the record of a clean exit.
package boot

import (
	"context"

	"github.com/wzshiming/jumpway/app/control"
	"github.com/wzshiming/jumpway/app/web"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/keepalive"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/watchdog"
)

// Start logs to a new file in logDir and keeps crash reports there, unless logDir is empty; creates the config of
// store unless it exists; gives c the web UI of store; and starts the watchdog of c. It returns the path of the log
// file, empty when logDir is, and, unless it fails, the function that stops the watchdog. A failure is logged.
func Start(store *settings.Store, c *control.Controller, logDir string) (logPath string, stopWatchdog context.CancelFunc, err error) {
	if logDir != "" {
		logPath, err = log.RedirectDir(logDir)
		if err != nil {
			log.Error(err, i18n.RedirectLog())
			return "", nil, err
		}
		log.KeepCrashes(logDir)
	}
	if err := c.Init(); err != nil {
		log.Error(err, i18n.InitConfig())
		return logPath, nil, err
	}
	c.SetWebHandler(web.NewRuntimeHandler(store, c, c.Prober(), c.Runtime().Traffic(), c))
	ctx, cancel := context.WithCancel(context.Background())
	go watchdog.Run(ctx, c.Probes()...)
	return logPath, cancel, nil
}

// End records in runDir that the run ended cleanly, so that the next start does not back off. A failure is logged.
func End(runDir string) {
	if err := keepalive.End(runDir); err != nil {
		log.Warn("Record the clean exit", "err", err)
	}
}
