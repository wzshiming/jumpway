package engine

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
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
}

// rules are the rules and sets of plan of the entry of kind: what the DNS servers asked from this machine and the flows
// to the fake addresses are decided by.
func (kind captureKind) rules(plan capturePlan) ([]rule.Rule, rule.Sets) {
	if kind.mode == config.CaptureTPROXY {
		return plan.tproxy.Rules, plan.tproxy.Sets
	}
	return plan.rules, plan.sets
}

// captureEntry is an entry of the transparent proxy a reload runs, and what its rule serves it with.
type captureEntry struct {
	kind captureKind
	plan capturePlan
	// dns is the DNS the entry answers the DNS queries it captures by, the one its dns names, and dnsRule the rule that
	// DNS names, if any, see config.Config.DNSRule.
	dns     config.DNSGroup
	dnsRule *config.Rule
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
}

// captureKindOf is the kind of the capture entry, tun or tproxy; ok is false for none.
func captureKindOf(mode string) (_ captureKind, ok bool) {
	switch mode {
	case config.CaptureTUN:
		return tunKind, true
	case config.CaptureTPROXY:
		return tproxyKind, true
	}
	return captureKind{}, false
}

// selectCapture makes name the rule that carries the transparent proxy, with the preset mode unless it is empty, saves
// the selection in the config, and reloads; an empty name turns the transparent proxy off, keeping its share of the
// traffic, and a selection the config refuses is not saved. The error is the reload's, recorded as such.
func (e *Engine) selectCapture(mode, name string) error {
	if e.Stopped() {
		return nil
	}
	log.Info(i18n.TransparentProxy(), "rule", name, "mode", mode)
	conf, err := e.loadValidConfig()
	if err != nil {
		// Nothing is saved or applied, as a reload of this config would apply nothing.
		return e.failReload(err)
	}
	capture := conf.Capture
	capture.Rule = name
	if name != "" && mode != "" {
		capture.Mode = mode
	}
	if name == "" && capture.Mode == config.CaptureTUN {
		// The preset of the default: an empty section says as much.
		capture.Mode = ""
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

// syncCapture makes the capture of the config the selection of the TUN and the TPROXY entries, those its mode runs, and
// returns the rule that carries them. A selection whose rule is not
// enabled or runs elsewhere selects neither; once it served the transparent proxy, it stays off until the config's
// capture changes or it is selected again.
func (e *Engine) syncCapture(capture config.Capture, rules []config.Rule) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	previous := cmp.Or(e.tunRule, e.tproxyRule)
	e.tunRule, e.tproxyRule = "", ""
	if capture != e.dropped {
		e.dropped = config.Capture{}
	}
	if capture.Rule == "" || capture == e.dropped {
		return ""
	}
	if !slices.ContainsFunc(rules, func(rule config.Rule) bool {
		return rule.Name == capture.Rule && !rule.Disabled && newRule(rule).TUNCapable()
	}) {
		if previous == capture.Rule {
			log.Info("Transparent proxy rule removed", "rule", capture.Rule)
			e.dropped = capture
		} else {
			log.Info("Transparent proxy rule cannot carry it", "rule", capture.Rule)
		}
		return ""
	}
	if capture.Uses(config.CaptureTUN) {
		e.tunRule = capture.Rule
	}
	if capture.Uses(config.CaptureTPROXY) {
		e.tproxyRule = capture.Rule
	}
	return capture.Rule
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
	fake, err := e.openFakeIP(kind, run.policy, rules, sets)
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
				err := update(ctx, plan)
				// A failed update may have applied a part of plan.
				e.captureEpoch.Next()
				if err != nil {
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
			e.captureEpoch.Next()
			e.mu.Lock()
			kind.setState(run.state, on)
			e.mu.Unlock()
			e.updateStatus()
		},
	})
	run.live.down()
	if up {
		e.captureEpoch.Next()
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
// name: those of sets, and the set no_proxy of the IPs and CIDRs of noProxy. Without any, a rule leaves no_proxy out, see withoutSet; fake_ip as well.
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
			if r, ok = withoutSet(r, config.NoProxySet); !ok {
				continue
			}
		}
		if len(parsed[config.FakeIPSet]) == 0 {
			var ok bool
			if r, ok = withoutSet(r, config.FakeIPSet); !ok {
				continue
			}
		}
		rules = append(rules, r)
	}
	// The TUN's addresses are there for the rules that name them alone.
	if !slices.ContainsFunc(rules, func(r rule.Rule) bool {
		return slices.Contains(r.Sets, config.TUNAddressesSet) || slices.Contains(r.SourceSets, config.TUNAddressesSet)
	}) {
		delete(parsed, config.TUNAddressesSet)
		if len(parsed) == 0 {
			parsed = nil
		}
	}
	return config.Reachable(rules, parsed), parsed
}

// withoutSet returns rule without the set name among its destinations and its sources, for want of its networks, as
// of no_proxy or fake_ip; ok is false when the rule named no other destination, or no other source, which it would
// then match all.
func withoutSet(r rule.Rule, name string) (_ rule.Rule, ok bool) {
	isNoProxy := func(set string) bool { return set == name }
	if slices.Contains(r.Sets, name) {
		r.Sets = slices.DeleteFunc(slices.Clone(r.Sets), isNoProxy)
		if len(r.Sets) == 0 {
			if len(r.Destinations) == 0 && len(r.Domains) == 0 && !r.Local {
				return r, false
			}
			r.Sets = nil
		}
	}
	if slices.Contains(r.SourceSets, name) {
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

// withCaptureSets returns settings, of the TUN or the TPROXY entry, with the sets the rules name that the engine fills:
// fake_ip holding ranges, those of the fake addresses, none while fake IP is off; and tun_addresses holding tunHosts,
// the TUN's own addresses, see config.TUNAddressesSet; and public_ipv4 and public_ipv6, see config.PublicSets.
func withCaptureSets[S interface {
	config.TUN | config.TPROXY
}](settings S, ranges, tunHosts []netip.Prefix) S {
	var rules []string
	set := func(sets map[string][]string) map[string][]string {
		sets = maps.Clone(sets)
		if sets == nil {
			sets = map[string][]string{}
		}
		put := func(name string, prefixes []netip.Prefix) {
			if len(prefixes) == 0 {
				delete(sets, name)
				return
			}
			texts := make([]string, 0, len(prefixes))
			for _, p := range prefixes {
				texts = append(texts, p.String())
			}
			sets[name] = texts
		}
		put(config.FakeIPSet, ranges)
		put(config.TUNAddressesSet, tunHosts)
		// The public sets only for rules that name them, as the defaults that reject a disabled family do.
		for name, prefixes := range config.PublicSets() {
			if ruleNamesSet(rules, name) {
				put(name, prefixes)
			}
		}
		return sets
	}
	switch s := any(&settings).(type) {
	case *config.TUN:
		rules = s.Rules
		s.Sets = set(s.Sets)
	case *config.TPROXY:
		rules = s.Rules
		s.Sets = set(s.Sets)
	}
	return settings
}

// ruleNamesSet reports whether one of rules names the set name, as @name.
func ruleNamesSet(rules []string, name string) bool {
	return slices.ContainsFunc(rules, func(text string) bool {
		r, err := rule.Parse(text)
		return err == nil && (slices.Contains(r.Sets, name) || slices.Contains(r.SourceSets, name))
	})
}
