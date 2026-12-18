package engine

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
)

// webShutdownTimeout is how long a replaced web UI server has to finish the requests in flight before it is closed.
const webShutdownTimeout = 5 * time.Second

// webUIState is the web UI listener's state, which the Engine embeds; guarded by Engine.mu.
type webUIState struct {
	// webListener is the web UI's listener while it listens, and webErr why it does not.
	webListener net.Listener
	webErr      error
	// webListenAddress is the configured address, and webAddress the bound one, or the configured one before it
	// binds, made dialable.
	webListenAddress string
	webAddress       string
	webServer        *http.Server
	// webFallback and webFallbackServer are the listener and server of the address before, kept while the web UI
	// cannot listen on the configured one: whoever moved it there reads why where they were, and can move it back.
	webFallback       net.Listener
	webFallbackServer *http.Server
	// webAttempt counts the failures in a row of the web UI, and webRetry is its next listen; see recover.go.
	webAttempt int
	webRetry   *time.Timer
}

// SetWebHandler makes the web UI listener serve h; call it before Start.
func (e *Engine) SetWebHandler(h http.Handler) { e.web = h }

// WebURL is the URL of the web UI: where it still serves while it cannot listen where it was moved to, since what
// listens there is another program.
func (e *Engine) WebURL() string { return e.webURL() }

func (e *Engine) webURL() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.webListener == nil && e.webFallback != nil {
		return "http://" + formatAddress(e.webFallback.Addr().String())
	}
	return "http://" + e.webAddress
}

// listenWebUI has the web UI listen on address and serve the handler, unless it already listens there, and has a
// failure to listen retried later. It listens on address before it closes the listener of another, which it keeps
// serving while address fails, unless that one holds the port. Call it on the actions worker.
func (e *Engine) listenWebUI(address string) {
	e.mu.Lock()
	if e.webListener != nil && e.webListenAddress == address {
		e.mu.Unlock()
		return
	}
	if e.webFallback != nil && e.webFallback.Addr().String() == address {
		// Moved back to where it still listens: it goes on there, and stops trying where it could not.
		e.webListener, e.webServer = e.webFallback, e.webFallbackServer
		e.webFallback, e.webFallbackServer = nil, nil
		e.webListenAddress, e.webAddress = address, formatAddress(address)
		e.webErr, e.webAttempt = nil, 0
		e.mu.Unlock()
		return
	}
	held := e.webListener
	if held == nil {
		held = e.webFallback
	}
	e.mu.Unlock()
	listener, err := chain.Local.Listen(context.Background(), "tcp", address)
	if err != nil && held != nil && samePort(held.Addr(), address) {
		// The listener of now holds the port, as when only the host changes: it goes first.
		e.retireWebUI()
		listener, err = chain.Local.Listen(context.Background(), "tcp", address)
	}
	if err != nil {
		e.mu.Lock()
		// The listener of now, if any, becomes the one to fall back to; it has none while one is kept already.
		if e.webListener != nil {
			e.webFallback, e.webFallbackServer = e.webListener, e.webServer
			e.webListener, e.webServer = nil, nil
		}
		e.webListenAddress, e.webAddress = address, formatAddress(address)
		attempt := e.countWebFailure(err)
		e.mu.Unlock()
		e.webFailed(address, err, attempt)
		return
	}
	e.serveWebUI(address, listener)
}

// samePort tells whether address, a host:port, has the port of the listener at bound; port 0 has none.
func samePort(bound net.Addr, address string) bool {
	tcp, ok := bound.(*net.TCPAddr)
	if !ok {
		return false
	}
	_, port, err := net.SplitHostPort(address)
	return err == nil && port != "0" && port == strconv.Itoa(tcp.Port)
}

// retireWebUI closes the listeners of the web UI, the one it listens with and the one it fell back to, and shuts their
// servers down, letting the requests in flight finish.
func (e *Engine) retireWebUI() {
	e.mu.Lock()
	listeners := []net.Listener{e.webListener, e.webFallback}
	servers := []*http.Server{e.webServer, e.webFallbackServer}
	e.webListener, e.webServer, e.webFallback, e.webFallbackServer = nil, nil, nil, nil
	e.mu.Unlock()
	for _, listener := range listeners {
		if listener != nil {
			listener.Close()
		}
	}
	for _, server := range servers {
		if server != nil {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), webShutdownTimeout)
				defer cancel()
				server.Shutdown(ctx)
				server.Close()
			}()
		}
	}
}

// serveWebUI serves the handler on listener, which listens on address, unless Stop came first. A server that fails
// while it is still the web UI's counts as a failure to listen, and is retried.
func (e *Engine) serveWebUI(address string, listener net.Listener) {
	server := &http.Server{Handler: e.web}
	e.retireWebUI()
	e.mu.Lock()
	if e.halted.Load() {
		// Stop came while this listened, as a retry may: it closed what it found, which was not this.
		e.mu.Unlock()
		listener.Close()
		return
	}
	e.webListener, e.webServer = listener, server
	e.webListenAddress = address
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
	logListenFailure(err, address, attempt, delay, "web_ui", true)
}
