package tunproxy

import (
	"context"
	"fmt"
	"net/netip"
	"sync"
	"sync/atomic"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/addrport"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/tun"
)

// Serve opens the device and serves Handler on it until ctx ends or the device fails. The Rules decide the flows as
// tun.Options.Rules says, through tun.Options.Matcher, so that Update of the Capture handed to Started changes them.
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
	c.networks.Store(&opts.Config.Addresses)
	if err := c.setRules(opts.Rules, opts.Sets); err != nil {
		dev.Close()
		return err
	}
	if opts.Started != nil {
		opts.Started(c)
	}
	if opts.Up != nil {
		opts.Up(dev)
	}
	// tun.Serve decides each flow by the rules of the matcher at the time, which Update changes.
	direct := opts.Direct
	if direct != nil {
		direct = c.refuseOwnNetworks(direct)
	}
	return tun.Serve(ctx, dev, Handler(opts), tun.Options{MTU: opts.Config.MTU, Stack: opts.Stack, Matcher: c.matcher.Load, Direct: direct})
}

// Capture is the device Serve serves, whose routes and rules change while its flows go on, see Update.
type Capture struct {
	dev         *tun.Device
	reconfigure func(context.Context, *tun.Device, tun.Config) ([]string, error)
	// mu orders the calls of Update.
	mu sync.Mutex
	// matcher holds the rules the flows are decided by; nil serves every flow by the handler.
	matcher atomic.Pointer[rule.Matcher]
	// networks are the device's own addresses with their subnets, see refuseOwnNetworks.
	networks atomic.Pointer[[]netip.Prefix]
}

// refuseOwnNetworks is direct, but for the flows the rules let through to the subnets of the device itself, which it
// refuses: past the device there is nothing on them, so relaying such a flow out of the capture would only send it
// back into the device, as a new flow the rules let through again, without end. Windows sends its NetBIOS broadcasts to
// the subnet of every interface, the TUN's 198.18.0.3:137 included.
func (c *Capture) refuseOwnNetworks(direct netflow.Handler) netflow.Handler {
	return netflow.HandlerFunc(func(ctx context.Context, f netflow.Flow) {
		target := addrport.Unmap(f.Target()).Addr()
		if networks := c.networks.Load(); networks != nil {
			for _, network := range *networks {
				if network.Masked().Contains(target) {
					f.Reject()
					return
				}
			}
		}
		direct.ServeFlow(ctx, f)
	})
}

// Update reconfigures the device with cfg, whose name and platform settings have to be those it was opened with, see
// tun.Device.Reconfigure, and then decides the flows that come next by rules and sets; the flows already served go on.
// When it fails the rules stay those of before, while the device keeps what Reconfigure changed of it so far.
func (c *Capture) Update(ctx context.Context, cfg tun.Config, rules []rule.Rule, sets rule.Sets) (warnings []string, err error) {
	// Checked before the device changes, so that bad rules change nothing.
	if err := checkRules(rules, sets); err != nil {
		return nil, err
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
	c.networks.Store(&cfg.Addresses)
	c.storeRules(rules, sets)
	return warnings, nil
}

// setRules decides the flows by rules and sets, or hands every flow to the handler without rules, as tun.Serve does.
func (c *Capture) setRules(rules []rule.Rule, sets rule.Sets) error {
	if err := checkRules(rules, sets); err != nil {
		return err
	}
	c.storeRules(rules, sets)
	return nil
}

// checkRules reports why rules, unless empty, cannot be matched with sets.
func checkRules(rules []rule.Rule, sets rule.Sets) error {
	if len(rules) == 0 {
		return nil
	}
	if err := rule.Check(rules, sets); err != nil {
		return fmt.Errorf("tun: %w", err)
	}
	return nil
}

// storeRules decides the flows that come next by rules and sets, checked already, or by the handler alone without
// rules.
func (c *Capture) storeRules(rules []rule.Rule, sets rule.Sets) {
	if len(rules) == 0 {
		c.matcher.Store(nil)
		return
	}
	c.matcher.Store(rule.NewMatcher(rules, sets))
}
