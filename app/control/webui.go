package control

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/wzshiming/bridge/chain"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
)

// webShutdownTimeout is how long a replaced web UI server has to finish the requests in flight before it is closed.
const webShutdownTimeout = 5 * time.Second

// webUIState is the web UI listener's state, which the Controller embeds; guarded by Controller.mu.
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
	// webAttempt counts the failures in a row of the web UI, and webRetry is its next listen; see retry.go.
	webAttempt int
	webRetry   *time.Timer
}

// SetWebHandler makes the web UI listener serve h; call it before Start.
func (c *Controller) SetWebHandler(h http.Handler) { c.web = h }

// WebURL is the URL of the web UI: where it still serves while it cannot listen where it was moved to, since what
// listens there is another program.
func (c *Controller) WebURL() string { return c.webURL() }

func (c *Controller) webURL() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.webListener == nil && c.webFallback != nil {
		return "http://" + api.DialableAddress(c.webFallback.Addr().String())
	}
	return "http://" + c.webAddress
}

// listenWebUI has the web UI listen on address and serve the handler, unless it already listens there, and has a
// failure to listen retried later. It listens on address before it closes the listener of another, which it keeps
// serving while address fails, unless that one holds the port. Call it on the actions worker.
func (c *Controller) listenWebUI(address string) {
	c.mu.Lock()
	if c.webListener != nil && c.webListenAddress == address {
		c.mu.Unlock()
		return
	}
	if c.webFallback != nil && c.webFallback.Addr().String() == address {
		// Moved back to where it still listens: it goes on there, and stops trying where it could not.
		c.webListener, c.webServer = c.webFallback, c.webFallbackServer
		c.webFallback, c.webFallbackServer = nil, nil
		c.webListenAddress, c.webAddress = address, api.DialableAddress(address)
		c.webErr, c.webAttempt = nil, 0
		c.mu.Unlock()
		return
	}
	held := c.webListener
	if held == nil {
		held = c.webFallback
	}
	c.mu.Unlock()
	listener, err := chain.Local.Listen(context.Background(), "tcp", address)
	if err != nil && held != nil && samePort(held.Addr(), address) {
		// The listener of now holds the port, as when only the host changes: it goes first.
		c.retireWebUI()
		listener, err = chain.Local.Listen(context.Background(), "tcp", address)
	}
	if err != nil {
		c.mu.Lock()
		// The listener of now, if any, becomes the one to fall back to; it has none while one is kept already.
		if c.webListener != nil {
			c.webFallback, c.webFallbackServer = c.webListener, c.webServer
			c.webListener, c.webServer = nil, nil
		}
		c.webListenAddress, c.webAddress = address, api.DialableAddress(address)
		attempt := c.countWebFailure(err)
		c.mu.Unlock()
		c.webFailed(address, err, attempt)
		return
	}
	c.serveWebUI(address, listener)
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
func (c *Controller) retireWebUI() {
	c.mu.Lock()
	listeners := []net.Listener{c.webListener, c.webFallback}
	servers := []*http.Server{c.webServer, c.webFallbackServer}
	c.webListener, c.webServer, c.webFallback, c.webFallbackServer = nil, nil, nil, nil
	c.mu.Unlock()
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
func (c *Controller) serveWebUI(address string, listener net.Listener) {
	server := &http.Server{Handler: c.web}
	c.retireWebUI()
	c.mu.Lock()
	if c.halted.Load() {
		// Stop came while this listened, as a retry may: it closed what it found, which was not this.
		c.mu.Unlock()
		listener.Close()
		return
	}
	c.webListener, c.webServer = listener, server
	c.webListenAddress = address
	c.webAddress, c.webErr = api.DialableAddress(listener.Addr().String()), nil
	c.webAttempt = 0
	boundAddress := c.webAddress
	c.mu.Unlock()
	log.Info(i18n.Listen(boundAddress), "web_ui", true)
	go func() {
		err := server.Serve(listener)
		if err == nil || errors.Is(err, http.ErrServerClosed) {
			return
		}
		c.mu.Lock()
		current := c.webServer == server
		var attempt int
		if current {
			c.webListener = nil
			attempt = c.countWebFailure(err)
		}
		c.mu.Unlock()
		if current {
			c.webFailed(address, err, attempt)
			c.updateStatus()
		}
	}()
}

// countWebFailure records err as why the web UI does not listen and counts it, returning the failures in a row. Call
// it with mu held.
func (c *Controller) countWebFailure(err error) int {
	c.webErr = err
	c.webAttempt++
	return c.webAttempt
}

// webFailed logs the attempt-th failure in a row of the web UI on address, alerting at the first only, and has it
// listen again later.
func (c *Controller) webFailed(address string, err error, attempt int) {
	delay := c.retryWebUI(address, attempt)
	logListenFailure(err, address, attempt, delay, "web_ui", true)
}
