package engine

import (
	"context"
	"io"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/permuteproxy"
	"github.com/wzshiming/tproxy"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
)

var startTPROXYCapture = tunproxy.StartTProxy

// tproxySupported reports whether this platform has a packet filter backend for the TPROXY entry.
var tproxySupported = tunSupported

// tproxyBase is the first-hop base while a TPROXY capture runs, and the listen config of direct UDP: their sockets go through escape, out of the redirection.
func tproxyBase(escape *tproxyelevated.Escape) (permuteproxy.Network, netflow.PacketListener) {
	return localBase{Network: localNetwork, dialer: escape, packet: escape}, escape
}

// tproxyConfig captures through the settings' backend what the settings' rules, or JumpWay's default rules, capture;
// the set no_proxy holds the IPs and CIDRs of noProxy. Without any, a rule leaves no_proxy out, see withoutNoProxy.
func tproxyConfig(noProxy []string, settings config.TPROXY) tproxy.Config {
	rules, sets := captureRules(noProxy, orDefault(settings.Rules, config.DefaultTPROXYRules), settings.Sets)
	return tproxy.Config{Backend: settings.Backend, Rules: rules, Sets: sets}
}

// selectTPROXY serves the TPROXY entry from the named rule, or from none when name is empty, turning the TUN entry off, and restarts the rules it moves between.
func (e *Engine) selectTPROXY(name string) error { return e.selectCapture(tproxyKind, name) }

// serveTPROXY runs the packet filter capture for the rule with run, which prompts for administrator privileges, and serves it until ctx ends; the error explains an earlier stop.
// Once it is up, live has it take the rules and sets of a reload in place.
func (e *Engine) serveTPROXY(ctx context.Context, run func(context.Context, []string, io.Writer, tproxyelevated.RunFunc) error, rule config.Rule, state *Rule, dialer bridge.Dialer, listen netflow.PacketListener, policy rulePolicy, live *liveCapture) error {
	capture := captureRun{rule: rule, state: state, dialer: dialer, listen: listen, policy: policy, live: live}
	return e.serveCapture(ctx, tproxyKind, capture, &e.tproxyEscape, func(flows tunproxy.Options, hooks captureHooks) error {
		// The capture is that of the block of the kill switch, its rules changed in place, or one of its own; it
		// becomes the block again once the entry stops, while the kill switch is on.
		kill := e.killSwitch()
		h, err := kill.lend(ctx, policy.plan.tproxy, run, &lessee{
			flows:   flows,
			handler: tunproxy.Handler(flows),
			log:     func(line string) { log.Info(i18n.TPROXY(), "rule", rule.Name, "log", line) },
		})
		if err != nil {
			return err
		}
		defer kill.giveBack(h)
		hooks.up(h.capture.Backend)
		// The helper keeps the rules of before when an update fails.
		hooks.started(func(ctx context.Context, plan capturePlan) error { return h.capture.Update(ctx, plan.tproxy) })
		return h.wait(ctx)
	})
}

// TPROXYSupported reports whether this platform has a packet filter backend for the TPROXY entry.
func TPROXYSupported() bool { return tproxySupported }
