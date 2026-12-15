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
func (a *Engine) Probes() []watchdog.Probe {
	return []watchdog.Probe{
		{Name: "actions worker", Check: a.pingWorker},
		{Name: "web UI", Check: a.probeWebUI},
	}
}

// pingWorker has the actions worker run nothing, and waits for it to.
func (a *Engine) pingWorker(ctx context.Context) error {
	ran := make(chan struct{})
	select {
	case a.actions <- func() { close(ran) }:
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
func (a *Engine) probeWebUI(ctx context.Context) error {
	a.mu.Lock()
	address, listening := a.webAddress, a.webListener != nil && a.webErr == nil
	a.mu.Unlock()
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
