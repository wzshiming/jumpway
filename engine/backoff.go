package engine

import (
	"time"

	"github.com/wzshiming/jumpway/keepalive"
	"github.com/wzshiming/jumpway/log"
)

// StartAfterFailures starts the engine as Start does, at once unless the runs before failed in a row, as
// keepalive.Begin records in dir: then after the wait Begin returns, unless Stop comes first. keepalive.End records
// in dir that the run ended cleanly.
func (e *Engine) StartAfterFailures(dir string) {
	wait, err := keepalive.Begin(dir)
	if err != nil {
		log.Warn("Record the run, to back off after failures in a row", "err", err)
	}
	if wait <= 0 {
		e.Start()
		return
	}
	log.Warn("Wait before starting, after failures in a row", "wait", wait)
	e.proxyMu.Lock()
	defer e.proxyMu.Unlock()
	if e.stopped {
		return
	}
	e.delayedStart = time.AfterFunc(wait, func() {
		if !e.Stopped() {
			e.Start()
		}
	})
}
