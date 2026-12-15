package engine

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow/rule"
)

// selectCapture makes name the rule of the capture entry of mode, turning the other entry off, saves the selection in
// the config, and reloads; a selection the config refuses is not saved.
func (a *Engine) selectCapture(mode, label, name string) {
	a.proxyMu.Lock()
	if a.stopped {
		a.proxyMu.Unlock()
		return
	}
	// reload tells the observer, which may take proxyMu again.
	a.proxyMu.Unlock()
	log.Info(label, "rule", name)
	conf, err := a.store.Load()
	if err == nil {
		err = config.Validate(conf)
	}
	if err != nil {
		// Nothing is saved or applied, as a reload of this config would apply nothing.
		_ = a.failReload(err)
		return
	}
	capture := conf.Capture
	switch {
	case name != "":
		capture = config.Capture{Mode: mode, Rule: name}
	case capture.Mode == mode:
		capture = config.Capture{}
	}
	if capture != conf.Capture {
		if err := a.store.SaveCapture(capture); err != nil {
			_ = a.failReload(err)
			return
		}
	}
	// A selection made again is applied again, even one its rule once could not carry.
	a.mu.Lock()
	a.dropped = config.Capture{}
	a.mu.Unlock()
	_ = a.reload()
}

// syncCapture makes the capture of the config the selection of the TUN and the TPROXY entries, and returns them. A
// selection whose rule is not enabled or runs elsewhere selects neither; once it served its entry, it stays off until
// the config's capture changes or it is selected again.
func (a *Engine) syncCapture(capture config.Capture, rules []config.Rule) (tunRule, tproxyRule string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	previous := map[string]string{config.CaptureTUN: a.tunRule, config.CaptureTPROXY: a.tproxyRule}[capture.Mode]
	a.tunRule, a.tproxyRule = "", ""
	if capture != a.dropped {
		a.dropped = config.Capture{}
	}
	if capture.Mode == "" || capture == a.dropped {
		return "", ""
	}
	label := "TUN"
	if capture.Mode == config.CaptureTPROXY {
		label = "TPROXY"
	}
	if !slices.ContainsFunc(rules, func(rule config.Rule) bool {
		return rule.Name == capture.Rule && !rule.Disabled && newRuleState(rule).tunCapable()
	}) {
		if previous == capture.Rule {
			log.Info(label+" rule removed", "rule", capture.Rule)
			a.dropped = capture
		} else {
			log.Info(label+" rule cannot carry the entry", "rule", capture.Rule)
		}
		return "", ""
	}
	switch capture.Mode {
	case config.CaptureTUN:
		a.tunRule = capture.Rule
	case config.CaptureTPROXY:
		a.tproxyRule = capture.Rule
	}
	return a.tunRule, a.tproxyRule
}

// captureError is err of a capture, after the message that tells what happened and how it goes on: denied when the user
// declined the privileges before the capture came up, failed when it starts again by itself, see retriesCapture,
// unavailable otherwise.
func captureError(up bool, err, denied error, unavailable, deniedMessage, failed string) error {
	switch {
	case !up && errors.Is(err, denied):
		return fmt.Errorf("%s: %w", deniedMessage, err)
	case retriesCapture(err):
		return fmt.Errorf("%s: %w", failed, err)
	}
	return fmt.Errorf("%s: %w", unavailable, err)
}

// captureRules parses the validated rules of the TUN or the TPROXY entry, skipping any that does not parse, with the sets they
// name: those of sets, and the set no_proxy of the IPs and CIDRs of noProxy. Without any, a rule leaves no_proxy out, see withoutNoProxy.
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
	return rules, parsed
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
