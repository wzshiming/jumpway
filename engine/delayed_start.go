package engine

import (
	"time"

	"github.com/wzshiming/jumpway/keepalive"
	"github.com/wzshiming/jumpway/log"
)

// StartAfterFailures starts the engine as Start does, at once unless the runs before failed in a row, as
// keepalive.Begin records in dir: then after the wait Begin returns, unless Stop comes first. keepalive.End records
// in dir that the run ended cleanly.
func (a *Engine) StartAfterFailures(dir string) {
	wait, err := keepalive.Begin(dir)
	if err != nil {
		log.Warn("Record the run, to back off after failures in a row", "err", err)
	}
	if wait <= 0 {
		a.Start()
		return
	}
	log.Warn("Wait before starting, after failures in a row", "wait", wait)
	a.proxyMu.Lock()
	defer a.proxyMu.Unlock()
	if a.stopped {
		return
	}
	a.delayedStart = time.AfterFunc(wait, func() {
		if !a.Stopped() {
			a.Start()
		}
	})
}
