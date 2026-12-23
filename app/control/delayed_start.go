package control

import (
	"time"

	"github.com/wzshiming/jumpway/keepalive"
	"github.com/wzshiming/jumpway/log"
)

// StartAfterFailures starts the controller as Start does, at once unless the runs before failed in a row, as
// keepalive.Begin records in dir: then after the wait Begin returns, unless Stop comes first. keepalive.End records
// in dir that the run ended cleanly.
func (c *Controller) StartAfterFailures(dir string) {
	wait, err := keepalive.Begin(dir)
	if err != nil {
		log.Warn("Record the run, to back off after failures in a row", "err", err)
	}
	if wait <= 0 {
		c.Start()
		return
	}
	log.Warn("Wait before starting, after failures in a row", "wait", wait)
	c.proxyMu.Lock()
	defer c.proxyMu.Unlock()
	if c.stopped {
		return
	}
	c.delayedStart = time.AfterFunc(wait, func() {
		if !c.Stopped() {
			c.Start()
		}
	})
}
