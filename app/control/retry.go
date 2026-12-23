package control

import (
	"slices"
	"time"

	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
)

// The web UI listens again by itself after it fails, with a delay that doubles from the first to the longest.
var (
	webRetryFirst = time.Second
	webRetryMax   = 30 * time.Second
)

// retryDelay is the delay after the attempt-th failure in a row, from first doubling to longest.
func retryDelay(attempt int, first, longest time.Duration) time.Duration {
	delay := first
	for i := 1; i < attempt && delay < longest; i++ {
		delay *= 2
	}
	return min(delay, longest)
}

// retryWebUI has the web UI listen on address again, on the actions worker, after the delay of its attempt-th failure
// in a row, unless by then it listens, another address replaced it, or the controller stopped.
func (c *Controller) retryWebUI(address string, attempt int) time.Duration {
	delay := retryDelay(attempt, webRetryFirst, webRetryMax)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.halted.Load() {
		return delay
	}
	if c.webRetry != nil {
		c.webRetry.Stop()
	}
	c.webRetry = time.AfterFunc(delay, func() {
		c.do(func() {
			c.mu.Lock()
			current := c.webListenAddress == address && c.webListener == nil
			c.mu.Unlock()
			if current && !c.halted.Load() {
				c.listenWebUI(address)
			}
		})
	})
	return delay
}

// logListenFailure logs the attempt-th failure in a row to listen on address, by whom keysAndValues name. Only the
// first failure of an outage alerts; retries stay in the log as warnings.
func logListenFailure(err error, address string, attempt int, backoff time.Duration, keysAndValues ...any) {
	if attempt <= 1 {
		log.Error(err, i18n.Listen(address), slices.Concat(keysAndValues, []any{"attempt", attempt, "backoff", backoff})...)
		return
	}
	log.Warn(i18n.Listen(address), slices.Concat([]any{"err", err}, keysAndValues, []any{"attempt", attempt, "backoff", backoff})...)
}
