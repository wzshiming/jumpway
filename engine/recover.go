package engine

import (
	"errors"
	"time"

	tproxyelevated "github.com/wzshiming/tproxy/elevated"
	tunelevated "github.com/wzshiming/tun/elevated"
)

// The parts of the engine that start again by themselves after they fail, with a delay that doubles from the first
// to the longest: the TUN or TPROXY capture, and the web UI. The rules listen again by themselves, see proxy.Serve.
var (
	captureRetryFirst = time.Second
	captureRetryMax   = time.Minute
	// captureStable is how long a capture runs for its failure to start the count of failures over.
	captureStable = time.Minute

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

// retriesCapture tells whether a capture that failed with err starts again by itself: not when the user declined the
// administrator privileges, which would only ask them again, nor where this system cannot capture.
func retriesCapture(err error) bool {
	return !errors.Is(err, tunelevated.ErrDenied) && !errors.Is(err, tproxyelevated.ErrDenied) &&
		!errors.Is(err, errors.ErrUnsupported)
}

// retryCaptureAfter counts the failure, with err after it ran for ran, of the capture of the rule name and, unless it
// does not retry, has a reload start the rule again after the delay of its attempt: a reload starts every rule that
// is not running, with the config of then. It returns the attempt, 0 when the capture does not retry, and the delay.
func (e *Engine) retryCaptureAfter(name string, err error, ran time.Duration) (int, time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.halted.Load() {
		return 0, 0
	}
	if e.captureFailures == nil {
		e.captureFailures = make(map[string]int)
	}
	if !retriesCapture(err) {
		delete(e.captureFailures, name)
		return 0, 0
	}
	if ran >= captureStable {
		e.captureFailures[name] = 0
	}
	e.captureFailures[name]++
	attempt := e.captureFailures[name]
	delay := retryDelay(attempt, captureRetryFirst, captureRetryMax)
	e.scheduleRetry(&e.captureRetry, delay, func() { _ = e.reload() })
	return attempt, delay
}

// retryWebUI has the web UI listen on address again after the delay of its attempt-th failure in a row, unless by
// then it listens, another address replaced it, or the engine stopped.
func (e *Engine) retryWebUI(address string, attempt int) time.Duration {
	delay := retryDelay(attempt, webRetryFirst, webRetryMax)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.halted.Load() {
		return delay
	}
	e.scheduleRetry(&e.webRetry, delay, func() {
		e.mu.Lock()
		current := e.webListenAddress == address && e.webListener == nil
		e.mu.Unlock()
		if current {
			e.listenWebUI(address)
		}
	})
	return delay
}

// scheduleRetry has fn run on the actions worker after delay, unless the engine stopped by then, in place of the
// retry *timer holds; it keeps the new one in *timer for stopRetries. Call it with mu held.
func (e *Engine) scheduleRetry(timer **time.Timer, delay time.Duration, fn func()) {
	if *timer != nil {
		(*timer).Stop()
	}
	*timer = time.AfterFunc(delay, func() {
		e.do(func() {
			if e.halted.Load() {
				return
			}
			fn()
		})
	})
}

// stopRetries stops the starts that are to come.
func (e *Engine) stopRetries() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, timer := range []*time.Timer{e.captureRetry, e.webRetry} {
		if timer != nil {
			timer.Stop()
		}
	}
}
