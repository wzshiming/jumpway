package bored

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
)

// startFailed is the message bored.Start logs what failed to start with; no part of its API, so a test pins it.
const startFailed = "Apply the configuration"

// StartError keeps the error that the runtime logs while it starts, which bored.Start does not return: a proxy that
// cannot listen, for one, does not end the others.
type StartError struct {
	slog.Handler
	mu  sync.Mutex
	err error
}

// WithStartError returns the handler that passes on to h what the runtime logs.
func WithStartError(h slog.Handler) *StartError { return &StartError{Handler: h} }

// Handle implements slog.Handler.
func (h *StartError) Handle(ctx context.Context, r slog.Record) error {
	if r.Level == slog.LevelError && r.Message == startFailed {
		r.Attrs(func(a slog.Attr) bool {
			if a.Key != "err" {
				return true
			}
			err, ok := a.Value.Any().(error)
			if !ok {
				err = fmt.Errorf("%v", a.Value.Any())
			}
			h.mu.Lock()
			h.err = err
			h.mu.Unlock()
			return false
		})
	}
	return h.Handler.Handle(ctx, r)
}

// Err is the error logged, nil for none.
func (h *StartError) Err() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.err
}
