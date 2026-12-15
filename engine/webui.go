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

func (a *Engine) listenWebUI(address string) {
	a.mu.Lock()
	if a.webListener != nil && a.webListenAddress == address {
		a.mu.Unlock()
		return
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
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			previousServer.Shutdown(ctx)
			previousServer.Close()
		}()
	}
	listener, err := chain.Local.Listen(context.Background(), "tcp", address)
	if err != nil {
		a.mu.Lock()
		a.webErr = err
		a.webAttempt++
		attempt := a.webAttempt
		a.mu.Unlock()
		a.webFailed(address, err, attempt)
		return
	}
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
			a.webListener, a.webErr = nil, err
			a.webAttempt++
			attempt = a.webAttempt
		}
		a.mu.Unlock()
		if current {
			a.webFailed(address, err, attempt)
			a.updateStatus()
		}
	}()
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
