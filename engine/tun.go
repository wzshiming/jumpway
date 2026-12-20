package engine

import (
	"cmp"
	"context"
	"net/netip"
	"runtime"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/permuteproxy"
	"github.com/wzshiming/tun"
	"github.com/wzshiming/tun/bypass"
)

// newBypassDialer dials outside the TUN whose routes routes returns as they are at each dial.
var newBypassDialer = func(routes func() netset.Prefixes) bridge.Dialer {
	return bypass.NewDialer(routes)
}

var serveTUNDevice = tunproxy.Serve

// tunName names the TUN interface: jumpway0 and up on Linux, the JumpWay adapter on Windows; macOS picks a utunN.
func tunName() string {
	if runtime.GOOS == "windows" {
		return "JumpWay"
	}
	return "jumpway"
}

// tunSupported reports whether this platform can open a TUN; elevated.Open returns ErrUnsupported elsewhere.
var tunSupported = runtime.GOOS == "darwin" || runtime.GOOS == "linux" || runtime.GOOS == "windows"

// bypassBase is the first-hop base while a TUN captures the routes routes returns: its dials and packet sockets escape the TUN.
func bypassBase(routes func() netset.Prefixes) permuteproxy.Network {
	if !tunSupported {
		return directBase
	}
	return localBase{Network: localNetwork, dialer: newBypassDialer(routes), packet: newDirectUDP(routes)}
}

// selectTUN has the named rule carry the transparent proxy with the preset tun, or turns it off when name is empty,
// and restarts the rules it moves between.
func (e *Engine) selectTUN(name string) error { return e.selectCapture(config.CaptureTUN, name) }

// selectTransparentProxy has the named rule carry the transparent proxy with the share of the config, or turns it off
// when name is empty, and restarts the rules it moves between.
func (e *Engine) selectTransparentProxy(name string) error { return e.selectCapture("", name) }

// serveTUN opens a TUN for the rule with open and serves it until ctx ends; the error explains an earlier stop.
// Once it is up, live has it take the routes and rules of a reload in place.
func (e *Engine) serveTUN(ctx context.Context, open func(context.Context, tun.Config) (*tun.Device, error), rule config.Rule, state *Rule, dialer bridge.Dialer, listen netflow.PacketListener, policy rulePolicy, live *liveCapture) error {
	run := captureRun{rule: rule, state: state, dialer: dialer, listen: listen, policy: policy, live: live}
	return e.serveCapture(ctx, tunKind, run, policy.base, func(opts tunproxy.Options, hooks captureHooks) error {
		plan := policy.plan
		opts.Config = plan.tun
		opts.Stack = plan.stack
		opts.Rules, opts.Sets = plan.rules, plan.sets
		opts.Direct = tunproxy.DirectHandler(policy.base, policy.base)
		opts.Open = open
		opts.Reconfigure = e.reconfigureTUN
		opts.Started = func(c *tunproxy.Capture) {
			hooks.started(func(ctx context.Context, plan capturePlan) error {
				warnings, err := c.Update(ctx, plan.tun, plan.rules, plan.sets)
				for _, warning := range warnings {
					log.Warn(warning, "rule", rule.Name)
				}
				return err
			})
		}
		opts.Up = func(dev *tun.Device) {
			for _, warning := range dev.Warnings {
				log.Warn(warning, "rule", rule.Name)
			}
			hooks.up(dev.Interface)
		}
		return serveTUNDevice(ctx, opts)
	})
}

// tunConfig is the device settings describe, each unset field tun's default but the name and the MTU, JumpWay's own, and the routes
// those of the rules of tunRules, see tun.RuleRoutes: the destinations a rule may capture or reject, less those a rule
// before it lets through whatever the traffic to them is, of the families of the addresses, but the blocks no route reaches.
func tunConfig(noProxy []string, settings config.TUN) tun.Config {
	cfg := tun.DefaultConfig()
	cfg.Name = cmp.Or(settings.Name, tunName())
	if addresses := networks(settings.Addresses, netip.ParsePrefix); len(addresses) != 0 {
		cfg.Addresses = addresses
	}
	cfg.MTU = int(cmp.Or(settings.MTU, config.DefaultTUNMTU))
	rules, sets := tunRules(noProxy, settings)
	cfg.Routes = tun.RuleRoutes(cfg.Addresses, rules, sets).Prefixes()
	cfg.Linux.StrictRoutes = settings.StrictRoutes
	return cfg
}

// tunStack is the stack settings choose, config.DefaultTUNStack when they choose none.
func tunStack(settings config.TUN) tun.Stack {
	return tun.Stack(cmp.Or(settings.Stack, config.DefaultTUNStack))
}

// tunRules are the rules the TUN decides its flows by, the settings' or JumpWay's default rules, and the sets they name,
// the set no_proxy that of the IPs and CIDRs of noProxy, see captureRules. The settings are those config.TUN.WithPlugins
// makes, for the rules of the enabled plugins to apply.
func tunRules(noProxy []string, settings config.TUN) ([]rule.Rule, rule.Sets) {
	return captureRules(noProxy, orDefault(settings.Rules, config.DefaultTUNRules), settings.Sets)
}

// tunAddresses are the addresses of the TUN that settings describe, with their subnets.
func tunAddresses(settings config.TUN) []netip.Prefix {
	return tunConfig(nil, settings).Addresses
}

// TUNSupported reports whether this platform can open the TUN of the TUN entry.
func TUNSupported() bool { return tunSupported }
