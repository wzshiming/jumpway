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
func (a *Engine) listenWebUI(address string) {
	if !a.replaceWebUI(address) {
		return
	}
	listener, err := chain.Local.Listen(context.Background(), "tcp", address)
	if err != nil {
		a.mu.Lock()
		attempt := a.countWebFailure(err)
		a.mu.Unlock()
		a.webFailed(address, err, attempt)
		return
	}
	a.serveWebUI(address, listener)
}

// replaceWebUI makes address the web UI's, closing the listener and shutting down the server of the one before. It
// returns false, changing nothing, when the web UI already listens on address.
func (a *Engine) replaceWebUI(address string) bool {
	a.mu.Lock()
	if a.webListener != nil && a.webListenAddress == address {
		a.mu.Unlock()
		return false
	}
	previousListener, previousServer := a.webListener, a.webServer
	a.webListener, a.webServer = nil, nil
	a.webListenAddress, a.webAddress = address, formatAddress(address)
	a.webErr = nil
	a.mu.Unlock()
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
func (a *Engine) serveWebUI(address string, listener net.Listener) {
	server := &http.Server{Handler: a.web}
	a.mu.Lock()
	if a.halted.Load() {
		// Stop came while this listened, as a retry may: it closed what it found, which was not this.
		a.mu.Unlock()
		listener.Close()
		return
	}
	a.webListener, a.webServer = listener, server
	a.webAddress, a.webErr = formatAddress(listener.Addr().String()), nil
	a.webAttempt = 0
	boundAddress := a.webAddress
	a.mu.Unlock()
	log.Info(i18n.Listen(boundAddress), "web_ui", true)
	go func() {
		err := server.Serve(listener)
		if err == nil || errors.Is(err, http.ErrServerClosed) {
			return
		}
		a.mu.Lock()
		current := a.webServer == server
		var attempt int
		if current {
			a.webListener = nil
			attempt = a.countWebFailure(err)
		}
		a.mu.Unlock()
		if current {
			a.webFailed(address, err, attempt)
			a.updateStatus()
		}
	}()
}

// countWebFailure records err as why the web UI does not listen and counts it, returning the failures in a row. Call
// it with mu held.
func (a *Engine) countWebFailure(err error) int {
	a.webErr = err
	a.webAttempt++
	return a.webAttempt
}

// webFailed logs the attempt-th failure in a row of the web UI on address, alerting at the first only, and has it
// listen again later.
func (a *Engine) webFailed(address string, err error, attempt int) {
	delay := a.retryWebUI(address, attempt)
	if attempt <= 1 {
		log.Error(err, i18n.Listen(address), "web_ui", true, "attempt", attempt, "backoff", delay)
	} else {
		log.Warn(i18n.Listen(address), "err", err, "web_ui", true, "attempt", attempt, "backoff", delay)
	}
}
