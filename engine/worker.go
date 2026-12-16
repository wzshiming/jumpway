package engine

// startWorker starts the actions worker, once.
func (e *Engine) startWorker() {
	e.workerOnce.Do(func() {
		go func() {
			for fn := range e.actions {
				fn()
			}
		}()
	})
}

// Do runs fn on the actions worker, which serializes every change, without waiting for it.
func (e *Engine) Do(fn func()) { e.do(fn) }

// do queues fn for the actions worker without waiting, so callers, such as menu callbacks, neither block the UI
// thread nor overlap with each other. Actions run in the order do was called: two menu clicks in a row apply in
// the order they were made.
func (e *Engine) do(fn func()) {
	e.queueMu.Lock()
	defer e.queueMu.Unlock()
	e.queue = append(e.queue, fn)
	if !e.feeding {
		e.feeding = true
		go e.feed()
	}
}

// feed hands the queued actions to the worker, oldest first, and ends once the queue is empty.
func (e *Engine) feed() {
	for {
		e.queueMu.Lock()
		if len(e.queue) == 0 {
			e.feeding = false
			e.queueMu.Unlock()
			return
		}
		fn := e.queue[0]
		e.queue[0] = nil
		e.queue = e.queue[1:]
		e.queueMu.Unlock()
		e.actions <- fn
	}
}

// doSync queues fn for the actions worker, behind the actions queued before it, and waits; never call it from the
// worker itself.
func (e *Engine) doSync(fn func() error) error {
	result := make(chan error, 1)
	e.do(func() {
		result <- fn()
	})
	return <-result
}

// Reload applies the stored config on the actions worker and waits for it.
func (e *Engine) Reload() error {
	return e.doSync(e.reload)
}

// ReloadAsync applies the stored config on the actions worker without waiting.
func (e *Engine) ReloadAsync() {
	e.do(func() { _ = e.reload() })
}

// SelectSystemProxy points the system proxy at the named local HTTP proxy rule, or turns it off for an empty name, on the actions worker.
func (e *Engine) SelectSystemProxy(name string) {
	e.do(func() { e.selectSystemProxy(name) })
}

// SelectTUN makes the named rule carry the TUN entry, or turns it off for an empty name, saving the selection in the config, on the actions worker.
func (e *Engine) SelectTUN(name string) {
	e.do(func() { e.selectTUN(name) })
}

// SelectTPROXY makes the named rule carry the TPROXY entry, or turns it off for an empty name, saving the selection in the config, on the actions worker.
func (e *Engine) SelectTPROXY(name string) {
	e.do(func() { e.selectTPROXY(name) })
}
