package engine

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/wzshiming/jumpway/watchdog"
)

// Probes are the checks of the engine that package watchdog runs: of the actions worker, which every change, reload
// and menu action goes through, and of the web UI, whose status request takes the engine's lock.
func (e *Engine) Probes() []watchdog.Probe {
	return []watchdog.Probe{
		{Name: "actions worker", Check: e.pingWorker},
		{Name: "web UI", Check: e.probeWebUI},
	}
}

// pingWorker has the actions worker run nothing, and waits for it to.
func (e *Engine) pingWorker(ctx context.Context) error {
	ran := make(chan struct{})
	select {
	case e.actions <- func() { close(ran) }:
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
func (e *Engine) probeWebUI(ctx context.Context) error {
	e.mu.Lock()
	address, listening := e.webAddress, e.webListener != nil && e.webErr == nil
	e.mu.Unlock()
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
