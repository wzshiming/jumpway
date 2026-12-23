package control

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/wzshiming/jumpway/watchdog"
)

// Probes are the checks of the controller that package watchdog runs: of the actions worker, which every change, reload
// and menu action goes through, and of the web UI, whose status request takes the locks of the controller and of the runtime.
func (c *Controller) Probes() []watchdog.Probe {
	return []watchdog.Probe{
		{Name: "actions worker", Check: c.pingWorker},
		{Name: "web UI", Check: c.probeWebUI},
	}
}

// pingWorker has the actions worker run nothing, and waits for it to.
func (c *Controller) pingWorker(ctx context.Context) error {
	ran := make(chan struct{})
	select {
	case c.actions <- func() { close(ran) }:
	case <-ctx.Done():
		return errors.New("the actions worker takes no action")
	}
	select {
	case <-ran:
		return nil
	case <-ctx.Done():
		return errors.New("the actions worker has not run an action")
	}
}

// probeClient asks the web UI directly, without a proxy of the environment.
var probeClient = &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}

// probeWebUI asks the web UI for its status while it listens; any response tells that it answers.
func (c *Controller) probeWebUI(ctx context.Context) error {
	c.mu.Lock()
	address, listening := c.webAddress, c.webListener != nil && c.webErr == nil
	c.mu.Unlock()
	if !listening {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+"/apis/configs/status", nil)
	if err != nil {
		return err
	}
	resp, err := probeClient.Do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.Body.Close()
}
