package engine

import (
	"context"
	"encoding/json"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/tproxy"
	"github.com/wzshiming/tun"
)

// captureUpdateTimeout bounds how long a reload waits for a running capture to take its new routes and rules.
const captureUpdateTimeout = 30 * time.Second

// capturePlan is what a reload has the TUN or the TPROXY capture take that the capture changes while it runs: the
// routes and the rules of the TUN, by tun.Device.Reconfigure, or the rules and the sets of the TPROXY capture, by
// Capture.Update. Its key tells two plans apart. The rest of the settings, the TUN's name, addresses, MTU, strict
// routes and stack and the TPROXY backend, are in the fingerprint of the rule carrying the capture, which a change restarts.
type capturePlan struct {
	key string
	// tun, stack, rules and sets are those of the TUN; the stack takes effect when the TUN opens.
	tun   tun.Config
	stack tun.Stack
	rules []rule.Rule
	sets  rule.Sets
	// tproxy is the TPROXY capture.
	tproxy tproxy.Config
}

// tunPlan is the plan of a TUN of settings with the no_proxy list noProxy.
func tunPlan(noProxy []string, settings config.TUN) capturePlan {
	rules, sets := tunRules(noProxy, settings)
	return capturePlan{
		key: planKey(noProxy, orDefault(settings.Rules, config.DefaultTUNRules), settings.Sets),
		tun: tunConfig(noProxy, settings), stack: tunStack(settings), rules: rules, sets: sets,
	}
}

// tproxyPlan is the plan of a TPROXY capture of settings with the no_proxy list noProxy.
func tproxyPlan(noProxy []string, settings config.TPROXY) capturePlan {
	return capturePlan{
		key:    planKey(noProxy, orDefault(settings.Rules, config.DefaultTPROXYRules), settings.Sets),
		tproxy: tproxyConfig(noProxy, settings),
	}
}

// planKey is what the rules of a capture are made of: their texts, the sets they name and the networks of no_proxy.
func planKey(noProxy, rules []string, sets map[string][]string) string {
	key, _ := json.Marshal(struct {
		Rules   []string
		Sets    map[string][]string
		NoProxy []netip.Prefix
	}{rules, sets, tunproxy.BypassPrefixes(noProxy)})
	return string(key)
}

// captureSettings are the settings of the capture of mode that it cannot change while it runs: a change restarts it.
func captureSettings(mode string, conf *config.Config) string {
	var settings any
	switch mode {
	case config.CaptureTUN:
		settings = struct {
			Name         string
			Addresses    []string
			MTU          uint32
			StrictRoutes bool
			Stack        tun.Stack
		}{conf.TUN.Name, conf.TUN.Addresses, conf.TUN.MTU, conf.TUN.StrictRoutes, tunStack(conf.TUN)}
	case config.CaptureTPROXY:
		settings = struct{ Backend string }{conf.TPROXY.Backend}
	default:
		return ""
	}
	text, _ := json.Marshal(settings)
	return string(text)
}

// liveCapture is the capture a rule runtime serves, as far as a reload changes it in place.
type liveCapture struct {
	mu sync.Mutex
	// key is that of the plan the capture holds.
	key string
	// update, once the capture is up, has it take a plan.
	update func(context.Context, capturePlan) error
}

func newLiveCapture(plan capturePlan) *liveCapture { return &liveCapture{key: plan.key} }

// up has update take the plans of the reloads to come, until down.
func (c *liveCapture) up(update func(context.Context, capturePlan) error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.update = update
}

// down tells that the capture stopped.
func (c *liveCapture) down() { c.up(nil) }

// apply has the capture take plan, unless it holds it already. ok is false when the capture cannot take it: it is not
// up, or its update failed with err, after which the capture holds what it held before, or for a TUN part of plan.
func (c *liveCapture) apply(ctx context.Context, plan capturePlan) (ok bool, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.key == plan.key {
		return true, nil
	}
	if c.update == nil {
		return false, nil
	}
	if err := c.update(ctx, plan); err != nil {
		return false, err
	}
	c.key = plan.key
	return true, nil
}

// updateCapture has the running capture of captureRule take plan in place when its rule keeps running, its
// fingerprint unchanged. When it cannot, the rule is marked to restart, which opens the capture again with plan as a
// change of its settings did before: a failed update thus leaves the capture as a reload applying its config would.
func (e *Engine) updateCapture(fingerprints map[string]string, captureRule, label string, plan capturePlan) {
	runtime, ok := e.runtimes[captureRule]
	if !ok || runtime.capture == nil || fingerprints[captureRule] != runtime.fingerprint {
		return
	}
	e.mu.Lock()
	running := runtime.state.running
	e.mu.Unlock()
	if !running {
		return
	}
	ctx, cancel := context.WithTimeout(e.root, captureUpdateTimeout)
	defer cancel()
	applied, err := runtime.capture.apply(ctx, plan)
	switch {
	case applied:
		return
	case err != nil:
		log.Warn(label+" update failed, reopening", "rule", captureRule, "err", err)
	default:
		log.Info(label+" not up yet, reopening", "rule", captureRule)
	}
	// A fingerprint no rule has: stopStaleRules restarts the rule.
	runtime.fingerprint = ""
}

// liveRoutes are the destinations the TUN captures, which the bypass dialers and packet listeners of every rule keep
// out of it, following the TUN as a reload changes its routes in place.
type liveRoutes struct {
	routes atomic.Pointer[netset.Prefixes]
}

// load returns the routes, none before the first store.
func (r *liveRoutes) load() netset.Prefixes {
	if routes := r.routes.Load(); routes != nil {
		return *routes
	}
	return netset.Prefixes{}
}

func (r *liveRoutes) store(routes netset.Prefixes) { r.routes.Store(&routes) }

// liveDNSDirect tells the DNS servers queried from this machine by the rules of a capture, see dnsDirect, following
// the rules as an update changes them.
type liveDNSDirect struct {
	direct atomic.Pointer[func(netip.AddrPort) bool]
}

func newLiveDNSDirect(rules []rule.Rule, sets rule.Sets) *liveDNSDirect {
	d := &liveDNSDirect{}
	d.set(rules, sets)
	return d
}

func (d *liveDNSDirect) set(rules []rule.Rule, sets rule.Sets) {
	direct := dnsDirect(rules, sets)
	d.direct.Store(&direct)
}

func (d *liveDNSDirect) match(server netip.AddrPort) bool { return (*d.direct.Load())(server) }
