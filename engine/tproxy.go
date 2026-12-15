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
func (a *Engine) selectTPROXY(name string) {
	a.selectCapture(config.CaptureTPROXY, i18n.TPROXY(), name)
}

// serveTPROXY runs the packet filter capture for the rule with run, which prompts for administrator privileges, and serves it until ctx ends; the error explains an earlier stop.
// Once it is up, live has it take the rules and sets of a reload in place.
func (a *Engine) serveTPROXY(ctx context.Context, run func(context.Context, []string, io.Writer, tproxyelevated.RunFunc) error, rule config.Rule, state *ruleState, dialer bridge.Dialer, listen netflow.PacketListener, policy exit, live *liveCapture) error {
	up := false
	cfg := policy.plan.tproxy
	direct := newLiveDNSDirect(cfg.Rules, cfg.Sets)
	flows, err := a.flowOptions(ctx, rule, dialer, listen, policy, direct.match, &a.tproxyEscape)
	if err != nil {
		return captureError(false, err, tproxyelevated.ErrDenied, i18n.TPROXYUnavailable(), i18n.TPROXYDenied(), i18n.TPROXYFailed())
	}
	c, err := startTPROXYCapture(ctx, tunproxy.TProxyOptions{
		Config: cfg,
		Run:    run,
		Escape: &a.tproxyEscape,
		Up: func(backend string) {
			up = true
			a.mu.Lock()
			state.tproxy = backend
			a.mu.Unlock()
			a.updateStatus()
		},
		Log:   func(line string) { log.Info(i18n.TPROXY(), "rule", rule.Name, "log", line) },
		Flows: flows,
	})
	if err == nil {
		live.up(func(ctx context.Context, plan capturePlan) error {
			// The helper keeps the rules of before when it fails.
			if err := c.Update(ctx, plan.tproxy); err != nil {
				return err
			}
			direct.set(plan.tproxy.Rules, plan.tproxy.Sets)
			log.Info("TPROXY updated", "rule", rule.Name)
			return nil
		})
		err = c.Wait()
		live.down()
	}
	if up {
		a.mu.Lock()
		state.tproxy = ""
		a.mu.Unlock()
	}
	return captureError(up, err, tproxyelevated.ErrDenied, i18n.TPROXYUnavailable(), i18n.TPROXYDenied(), i18n.TPROXYFailed())
}

// TPROXYSupported reports whether this platform has a packet filter backend for the TPROXY entry.
func TPROXYSupported() bool { return tproxySupported }
