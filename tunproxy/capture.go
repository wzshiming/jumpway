package tunproxy

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/tun"
	"github.com/wzshiming/tun/bypass"
)

// Serve opens the device and serves Handler on it until ctx ends or the device fails.
// The Rules decide the flows as tun.Options.Rules says, but from the Capture handed to Started, whose Update changes them.
func Serve(ctx context.Context, opts Options) error {
	open := opts.Open
	if open == nil {
		open = tun.Open
	}
	dev, err := open(ctx, opts.Config)
	if err != nil {
		return err
	}
	c := &Capture{dev: dev, reconfigure: opts.Reconfigure}
	if err := c.setRules(opts.Rules, opts.Sets); err != nil {
		dev.Close()
		return err
	}
	direct := opts.Direct
	if direct == nil {
		// As tun.Serve does for the *Device of Open: package bypass, following its routes.
		direct = DirectHandler(bypass.NewDialer(dev.Routes), bypass.NewListenConfig(dev.Routes))
	}
	handler := &rule.Handler{Matcher: c.matcher.Load, Capture: Handler(opts), Pass: direct}
	if opts.Started != nil {
		opts.Started(c)
	}
	if opts.Up != nil {
		opts.Up(dev)
	}
	return tun.Serve(ctx, dev, handler, tun.Options{MTU: opts.Config.MTU, Stack: opts.Stack})
}

// Capture is the device Serve serves, whose routes and rules change while its flows go on, see Update.
type Capture struct {
	dev         *tun.Device
	reconfigure func(context.Context, *tun.Device, tun.Config) ([]string, error)
	// mu orders the calls of Update.
	mu sync.Mutex
	// matcher holds the rules the flows are decided by; nil serves every flow by the handler.
	matcher atomic.Pointer[rule.Matcher]
}

// Device is the device Serve opened.
func (c *Capture) Device() *tun.Device { return c.dev }

// Update reconfigures the device with cfg, whose name and platform settings have to be those it was opened with, see
// tun.Device.Reconfigure, and then decides the flows that come next by rules and sets; the flows already served go on.
// When it fails the rules stay those of before, while the device keeps what Reconfigure changed of it so far.
func (c *Capture) Update(ctx context.Context, cfg tun.Config, rules []rule.Rule, sets rule.Sets) (warnings []string, err error) {
	if len(rules) != 0 {
		if err := rule.Check(rules, sets); err != nil {
			return nil, fmt.Errorf("tun: %w", err)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	reconfigure := c.reconfigure
	if reconfigure == nil {
		reconfigure = func(ctx context.Context, dev *tun.Device, cfg tun.Config) ([]string, error) {
			return dev.Reconfigure(ctx, cfg)
		}
	}
	warnings, err = reconfigure(ctx, c.dev, cfg)
	if err != nil {
		return warnings, err
	}
	return warnings, c.setRules(rules, sets)
}

// setRules decides the flows by rules and sets, or hands every flow to the handler without rules, as tun.Serve does.
func (c *Capture) setRules(rules []rule.Rule, sets rule.Sets) error {
	if len(rules) == 0 {
		c.matcher.Store(nil)
		return nil
	}
	if err := rule.Check(rules, sets); err != nil {
		return fmt.Errorf("tun: %w", err)
	}
	c.matcher.Store(rule.NewMatcher(rules, sets))
	return nil
}
