package engine

import (
	"errors"

	"github.com/wzshiming/jumpway/engine/api"
)

// Status is what the user interfaces show of the runtime: the web UI listener and every enabled rule.
func (e *Engine) Status() api.Status {
	e.mu.Lock()
	snapshot, listening := e.snapshot(), e.webListener != nil
	e.mu.Unlock()
	return snapshot.status(listening)
}

// Snapshot is the state a user interface shows, copied.
func (e *Engine) Snapshot() Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.snapshot()
}

// snapshot is Snapshot; call it with mu held.
func (e *Engine) snapshot() Snapshot {
	snapshot := Snapshot{
		WebAddress: e.webAddress, WebErr: e.webErr, LastErr: e.lastErr,
		SystemProxyRule: e.systemProxyRule, TUNRule: e.tunRule, TPROXYRule: e.tproxyRule,
		Rules: make([]Rule, 0, len(e.rules)),
	}
	for _, rule := range e.rules {
		snapshot.Rules = append(snapshot.Rules, *rule)
	}
	return snapshot
}

// status is the api.Status of s, whose web UI has a listener when listening is true.
func (s Snapshot) status(listening bool) api.Status {
	status := api.Status{
		Address: s.WebAddress,
		Running: listening && s.WebErr == nil,
		Rules:   make([]api.RuleStatus, 0, len(s.Rules)),
	}
	if s.LastErr != nil {
		status.Error = s.LastErr.Error()
	} else if s.WebErr != nil {
		status.Error = s.WebErr.Error()
	}
	for _, rule := range s.Rules {
		state := api.RuleStatus{
			Name:    rule.Name,
			Address: rule.Address,
			Tun:     rule.Tun,
			TProxy:  rule.TProxy,
			Target:  rule.Target,
			Remote:  rule.Remote,
			Running: rule.Running,
			Attempt: rule.Attempt,
		}
		if rule.Err != nil {
			state.Error = rule.Err.Error()
		}
		status.Rules = append(status.Rules, state)
	}
	return status
}

// refresh tells the observer of a reload, after putting the system proxy back on the selected rule's address; an error
// is recorded with the reload's.
func (e *Engine) refresh() error {
	// With no observer it returns before restoring the system proxy: the headless service, which has none, relies on
	// this to leave the system proxy alone.
	if e.observer == nil {
		return nil
	}
	e.restoreSystemProxy()
	err := e.observer.Rebuild()
	if err == nil {
		return nil
	}
	e.mu.Lock()
	e.lastErr = errors.Join(e.lastErr, err)
	e.mu.Unlock()
	return err
}

// updateStatus tells the observer the status changed.
func (e *Engine) updateStatus() {
	if e.observer != nil {
		e.observer.Update()
	}
}
