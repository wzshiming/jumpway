package engine

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
)

// webShutdownTimeout is how long a replaced web UI server has to finish the requests in flight before it is closed.
const webShutdownTimeout = 5 * time.Second

// listenWebUI has the web UI listen on address and serve the handler, unless it already listens there: it first
// closes the listener of another address, and has a failure to listen retried later. Call it on the actions worker.
func (e *Engine) listenWebUI(address string) {
	if !e.replaceWebUI(address) {
		return
	}
	listener, err := chain.Local.Listen(context.Background(), "tcp", address)
	if err != nil {
		e.mu.Lock()
		attempt := e.countWebFailure(err)
		e.mu.Unlock()
		e.webFailed(address, err, attempt)
		return
	}
	e.serveWebUI(address, listener)
}

// replaceWebUI makes address the web UI's, closing the listener and shutting down the server of the one before. It
// returns false, changing nothing, when the web UI already listens on address.
func (e *Engine) replaceWebUI(address string) bool {
	e.mu.Lock()
	if e.webListener != nil && e.webListenAddress == address {
		e.mu.Unlock()
		return false
	}
	previousListener, previousServer := e.webListener, e.webServer
	e.webListener, e.webServer = nil, nil
	e.webListenAddress, e.webAddress = address, formatAddress(address)
	e.webErr = nil
	e.mu.Unlock()
	if previousListener != nil {
		previousListener.Close()
	}
	if previousServer != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), webShutdownTimeout)
			defer cancel()
			previousServer.Shutdown(ctx)
			previousServer.Close()
		}()
	}
	return true
}

// serveWebUI serves the handler on listener, which listens on address, unless Stop came first. A server that fails
// while it is still the web UI's counts as a failure to listen, and is retried.
func (e *Engine) serveWebUI(address string, listener net.Listener) {
	server := &http.Server{Handler: e.web}
	e.mu.Lock()
	if e.halted.Load() {
		// Stop came while this listened, as a retry may: it closed what it found, which was not this.
		e.mu.Unlock()
		listener.Close()
		return
	}
	e.webListener, e.webServer = listener, server
	e.webAddress, e.webErr = formatAddress(listener.Addr().String()), nil
	e.webAttempt = 0
	boundAddress := e.webAddress
	e.mu.Unlock()
	log.Info(i18n.Listen(boundAddress), "web_ui", true)
	go func() {
		err := server.Serve(listener)
		if err == nil || errors.Is(err, http.ErrServerClosed) {
			return
		}
		e.mu.Lock()
		current := e.webServer == server
		var attempt int
		if current {
			e.webListener = nil
			attempt = e.countWebFailure(err)
		}
		e.mu.Unlock()
		if current {
			e.webFailed(address, err, attempt)
			e.updateStatus()
		}
	}()
}

// countWebFailure records err as why the web UI does not listen and counts it, returning the failures in a row. Call
// it with mu held.
func (e *Engine) countWebFailure(err error) int {
	e.webErr = err
	e.webAttempt++
	return e.webAttempt
}

// webFailed logs the attempt-th failure in a row of the web UI on address, alerting at the first only, and has it
// listen again later.
func (e *Engine) webFailed(address string, err error, attempt int) {
	delay := e.retryWebUI(address, attempt)
	if attempt <= 1 {
		log.Error(err, i18n.Listen(address), "web_ui", true, "attempt", attempt, "backoff", delay)
	} else {
		log.Warn(i18n.Listen(address), "err", err, "web_ui", true, "attempt", attempt, "backoff", delay)
	}
}
