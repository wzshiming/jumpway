package engine

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
)

func (e *Engine) listenWebUI(address string) {
	e.mu.Lock()
	if e.webListener != nil && e.webListenAddress == address {
		e.mu.Unlock()
		return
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
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			previousServer.Shutdown(ctx)
			previousServer.Close()
		}()
	}
	listener, err := chain.Local.Listen(context.Background(), "tcp", address)
	if err != nil {
		e.mu.Lock()
		e.webErr = err
		e.webAttempt++
		attempt := e.webAttempt
		e.mu.Unlock()
		e.webFailed(address, err, attempt)
		return
	}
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
			e.webListener, e.webErr = nil, err
			e.webAttempt++
			attempt = e.webAttempt
		}
		e.mu.Unlock()
		if current {
			e.webFailed(address, err, attempt)
			e.updateStatus()
		}
	}()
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
