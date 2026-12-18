package engine

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/rule"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
	tunelevated "github.com/wzshiming/tun/elevated"
)

// captureKind is what tells the TUN and the TPROXY entries apart in the code they share.
type captureKind struct {
	// mode is the entry's config.Capture mode.
	mode string
	// name is the entry's name in the log.
	name string
	// label is the entry's name in the UI. It and the messages are funcs, as the i18n text is read at call time.
	label func() string
	// denied is the error of a capture whose privileges the user declined.
	denied error
	// unavailable, deniedMessage and failed tell what became of a capture that stopped, see captureError.
	unavailable, deniedMessage, failed func() string
	// selected is the Engine field that holds the rule the entry runs from.
	selected func(*Engine) *string
	// setState records on state what the capture runs on, the TUN's interface or the TPROXY backend; "" once it stopped.
	setState func(state *Rule, on string)
	// rules are the rules and sets plan has the capture decide its flows by.
	rules func(plan capturePlan) ([]rule.Rule, rule.Sets)
}

var tunKind = captureKind{
	mode:          config.CaptureTUN,
	name:          "TUN",
	label:         i18n.TUN,
	denied:        tunelevated.ErrDenied,
	unavailable:   i18n.TUNUnavailable,
	deniedMessage: i18n.TUNDenied,
	failed:        i18n.TUNFailed,
	selected:      func(e *Engine) *string { return &e.tunRule },
	setState:      func(state *Rule, on string) { state.Tun = on },
	rules:         func(plan capturePlan) ([]rule.Rule, rule.Sets) { return plan.rules, plan.sets },
}

var tproxyKind = captureKind{
	mode:          config.CaptureTPROXY,
	name:          "TPROXY",
	label:         i18n.TPROXY,
	denied:        tproxyelevated.ErrDenied,
	unavailable:   i18n.TPROXYUnavailable,
	deniedMessage: i18n.TPROXYDenied,
	failed:        i18n.TPROXYFailed,
	selected:      func(e *Engine) *string { return &e.tproxyRule },
	setState:      func(state *Rule, on string) { state.TProxy = on },
	rules:         func(plan capturePlan) ([]rule.Rule, rule.Sets) { return plan.tproxy.Rules, plan.tproxy.Sets },
}

// captureKindOf is the kind of the capture mode; ok is false for none.
func captureKindOf(mode string) (_ captureKind, ok bool) {
	switch mode {
	case config.CaptureTUN:
		return tunKind, true
	case config.CaptureTPROXY:
		return tproxyKind, true
	}
	return captureKind{}, false
}

// selectCapture makes name the rule of the capture entry of kind, turning the other entry off, saves the selection in
// the config, and reloads; a selection the config refuses is not saved. The error is the reload's, recorded as such.
func (e *Engine) selectCapture(kind captureKind, name string) error {
	if e.Stopped() {
		return nil
	}
	log.Info(kind.label(), "rule", name)
	conf, err := e.loadValidConfig()
	if err != nil {
		// Nothing is saved or applied, as a reload of this config would apply nothing.
		return e.failReload(err)
	}
	capture := conf.Capture
	switch {
	case name != "":
		capture = config.Capture{Mode: kind.mode, Rule: name}
	case capture.Mode == kind.mode:
		capture = config.Capture{}
	}
	if capture != conf.Capture {
		if err := e.store.SaveCapture(capture); err != nil {
			return e.failReload(err)
		}
	}
	// A selection made again is applied again, even one its rule once could not carry.
	e.mu.Lock()
	e.dropped = config.Capture{}
	e.mu.Unlock()
	return e.reload()
}

// syncCapture makes the capture of the config the selection of the TUN and the TPROXY entries, and returns them. A
// selection whose rule is not enabled or runs elsewhere selects neither; once it served its entry, it stays off until
// the config's capture changes or it is selected again.
func (e *Engine) syncCapture(capture config.Capture, rules []config.Rule) (tunRule, tproxyRule string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	kind, ok := captureKindOf(capture.Mode)
	previous := ""
	if ok {
		previous = *kind.selected(e)
	}
	e.tunRule, e.tproxyRule = "", ""
	if capture != e.dropped {
		e.dropped = config.Capture{}
	}
	// !ok is no mode: Validate refuses any other.
	if !ok || capture == e.dropped {
		return "", ""
	}
	if !slices.ContainsFunc(rules, func(rule config.Rule) bool {
		return rule.Name == capture.Rule && !rule.Disabled && newRule(rule).TUNCapable()
	}) {
		if previous == capture.Rule {
			log.Info(kind.name+" rule removed", "rule", capture.Rule)
			e.dropped = capture
		} else {
			log.Info(kind.name+" rule cannot carry the entry", "rule", capture.Rule)
		}
		return "", ""
	}
	*kind.selected(e) = capture.Rule
	return e.tunRule, e.tproxyRule
}

// captureRun is what startRule serves a capture entry of its rule with.
type captureRun struct {
	rule  config.Rule
	state *Rule
	// dialer and listen carry the captured TCP and UDP flows through the rule.
	dialer bridge.Dialer
	listen netflow.PacketListener
	policy rulePolicy
	// live has the capture take the plans of the reloads to come.
	live *liveCapture
}

// captureHooks are what a capture calls back as it comes up.
type captureHooks struct {
	// started has the capture take the plans of the reloads to come with update, until it stops.
	started func(update func(context.Context, capturePlan) error)
	// up records what the capture runs on, the TUN's interface or the TPROXY backend.
	up func(on string)
}

// serveCapture serves the capture entry of kind for run with serve, which runs it on the flow options until ctx ends,
// calling hooks as it comes up. The DNS servers the rules of the plan let through are queried from this machine with
// directDialer, which also relays the flows to fake addresses the rules let through. The error explains an earlier
// stop, see captureError.
func (e *Engine) serveCapture(ctx context.Context, kind captureKind, run captureRun, directDialer netflow.Dialer, serve func(tunproxy.Options, captureHooks) error) error {
	up := false
	direct := newLiveDNSDirect(kind.rules(run.policy.plan))
	rules, sets := kind.rules(run.policy.plan)
	fake, err := e.openFakeIP(run.policy, rules, sets)
	if err != nil {
		return captureError(kind, false, err)
	}
	defer e.closeFakeIP(fake)
	opts, err := e.flowOptions(ctx, run.rule, run.dialer, run.listen, run.policy, direct.match, directDialer)
	if err != nil {
		return captureError(kind, false, err)
	}
	opts.FakeIP = fake.options(directDialer, run.policy.directUDP())
	err = serve(opts, captureHooks{
		started: func(update func(context.Context, capturePlan) error) {
			run.live.up(func(ctx context.Context, plan capturePlan) error {
				if err := update(ctx, plan); err != nil {
					return err
				}
				direct.set(kind.rules(plan))
				fake.set(kind.rules(plan))
				log.Info(kind.name+" updated", "rule", run.rule.Name)
				return nil
			})
		},
		up: func(on string) {
			up = true
			e.mu.Lock()
			kind.setState(run.state, on)
			e.mu.Unlock()
			e.updateStatus()
		},
	})
	run.live.down()
	if up {
		e.mu.Lock()
		kind.setState(run.state, "")
		e.mu.Unlock()
	}
	return captureError(kind, up, err)
}

// captureError is err of a capture of kind, after the message that tells what happened and how it goes on: denied
// when the user declined the privileges before the capture came up, failed when it starts again by itself, see
// retriesCapture, unavailable otherwise.
func captureError(kind captureKind, up bool, err error) error {
	switch {
	case !up && errors.Is(err, kind.denied):
		return fmt.Errorf("%s: %w", kind.deniedMessage(), err)
	case retriesCapture(err):
		return fmt.Errorf("%s: %w", kind.failed(), err)
	}
	return fmt.Errorf("%s: %w", kind.unavailable(), err)
}

// captureRules parses the validated rules of the TUN or the TPROXY entry, skipping any that does not parse, with the sets they
// name: those of sets, and the set no_proxy of the IPs and CIDRs of noProxy. Without any, a rule leaves no_proxy out, see withoutNoProxy.
// A rule that one before it leaves unreached, such as a rule of the entry's own after that of a plugin deciding the same
// traffic, is left out as well, see config.Reachable.
func captureRules(noProxy, texts []string, sets map[string][]string) ([]rule.Rule, rule.Sets) {
	var parsed rule.Sets
	set := func(name string, prefixes []netip.Prefix) {
		if parsed == nil {
			parsed = rule.Sets{}
		}
		parsed[name] = prefixes
	}
	for name, list := range sets {
		set(name, networks(list, config.ParseNetwork))
	}
	noProxySet := tunproxy.BypassPrefixes(noProxy)
	if len(noProxySet) != 0 {
		set(config.NoProxySet, noProxySet)
	}
	var rules []rule.Rule
	for _, text := range texts {
		r, err := rule.Parse(text)
		if err != nil {
			continue
		}
		if len(noProxySet) == 0 {
			var ok bool
			if r, ok = withoutNoProxy(r); !ok {
				continue
			}
		}
		rules = append(rules, r)
	}
	return config.Reachable(rules, parsed), parsed
}

// withoutNoProxy returns rule without the set no_proxy among its destinations and its sources, for want of no_proxy
// networks; ok is false when the rule named no other destination, or no other source, which it would then match all.
func withoutNoProxy(r rule.Rule) (_ rule.Rule, ok bool) {
	isNoProxy := func(name string) bool { return name == config.NoProxySet }
	if slices.Contains(r.Sets, config.NoProxySet) {
		r.Sets = slices.DeleteFunc(slices.Clone(r.Sets), isNoProxy)
		if len(r.Sets) == 0 {
			if len(r.Destinations) == 0 && len(r.Domains) == 0 && !r.Local {
				return r, false
			}
			r.Sets = nil
		}
	}
	if slices.Contains(r.SourceSets, config.NoProxySet) {
		r.SourceSets = slices.DeleteFunc(slices.Clone(r.SourceSets), isNoProxy)
		if len(r.SourceSets) == 0 {
			if len(r.Sources) == 0 {
				return r, false
			}
			r.SourceSets = nil
		}
	}
	return r, true
}

// orDefault is list, or defaults when list is empty.
func orDefault(list, defaults []string) []string {
	if len(list) == 0 {
		return defaults
	}
	return list
}

// networks parses each entry of a validated list, skipping any that does not parse.
func networks(list []string, parse func(string) (netip.Prefix, error)) []netip.Prefix {
	var prefixes []netip.Prefix
	for _, entry := range list {
		if prefix, err := parse(entry); err == nil {
			prefixes = append(prefixes, prefix)
		}
	}
	return prefixes
}
