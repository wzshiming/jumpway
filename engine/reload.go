package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/wzshiming/hostmatcher"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/permuteproxy"
)

// firstEventTimeout bounds how long reload waits for new rules to report their first listen result.
const firstEventTimeout = 2 * time.Second

// exit is the outbound policy of one rule in a reload: the no-proxy list, its matcher, the first-hop base dialer, the
// destinations a TUN captures, how direct UDP leaves while a capture runs, and whether the rule serves the TUN or the TPROXY entry.
type exit struct {
	noProxy []string
	matcher hostmatcher.Matcher
	base    permuteproxy.Network
	// routes, unless nil, returns the destinations the TUN captures as they are now.
	routes func() netset.Prefixes
	// plan is what the capture the rule serves takes, see capturePlan.
	plan capturePlan
	// packet, unless nil, opens direct UDP sockets in place of newDirectUDP(routes).
	packet netflow.PacketListener
	// udp is how the TUN or TPROXY entry carries the UDP it captures and, once its mode is set, every SOCKS5 listener its associations.
	udp config.UDP
	// dns is how the TUN or TPROXY entry serves the DNS queries it captures, and dnsRule the rule dns.rule names, if any.
	dns     config.DNS
	dnsRule *config.Rule
	// ip is the IP families the traffic the TUN or TPROXY entry captures uses.
	ip     config.IP
	tun    bool
	tproxy bool
}

// reload applies the stored config: it restarts the rules whose definition changed, leaves the
// others running, and reports the first listen error of every started rule. Only the actions
// worker calls it, so e.runtimes needs no lock.
func (e *Engine) reload() error {
	log.Info(i18n.ReloadConfig())
	conf, err := e.loadValidConfig()
	if err != nil {
		return e.failReload(err)
	}
	e.mu.Lock()
	if e.root == nil {
		e.root, e.cancel = context.WithCancel(context.Background())
		e.runtimes = make(map[string]*ruleRuntime)
	}
	e.lastErr = nil
	e.mu.Unlock()

	e.listenWebUI(conf.WebUI.String())
	noProxy := conf.NoProxy.GetList(e.store.Dir())
	e.mu.Lock()
	e.noProxy = noProxy
	e.mu.Unlock()
	policy := exit{noProxy: noProxy, matcher: hostmatcher.NewMatcher(noProxy), base: directBase, udp: conf.UDP, dns: conf.DNS, ip: conf.IP}
	if rule, ok := conf.DNSRule(); ok {
		policy.dnsRule = &rule
	}
	tunRule, tproxyRule := e.syncCapture(conf.Capture, conf.Rules)
	capture := e.capturePolicy(&policy, conf, tunRule, tproxyRule)
	enabled, fingerprints := ruleInputs{
		rules:           conf.Rules,
		noProxy:         noProxy,
		udp:             conf.UDP,
		dns:             conf.DNS,
		ip:              conf.IP,
		captureRule:     capture.rule,
		captureMode:     capture.mode,
		captureSettings: captureSettings(capture.mode, conf),
	}.enabled()
	if capture.rule != "" {
		e.updateCapture(fingerprints, capture.rule, capture.label, policy.plan)
	}
	e.stopStaleRules(fingerprints)
	e.tunRoutes.store(capture.routes)
	rules := e.syncRuleStates(enabled, tunRule, tunAddresses(conf.TUN))

	failures := e.startNewRules(enabled, rules, fingerprints, policy, tunRule, tproxyRule)
	if err := e.configureGeo(conf, policy); err != nil {
		failures = append(failures, err)
	}
	err = e.collectReloadFailures(failures)
	e.updateStatus()
	return err
}

// loadValidConfig loads the stored config and validates it.
func (e *Engine) loadValidConfig() (*config.Config, error) {
	conf, err := e.store.Load()
	if err == nil {
		err = config.Validate(conf)
	}
	if err != nil {
		return nil, err
	}
	return conf, nil
}

// reloadCapture is the capture a reload selected: the rule serving it, its mode and log label, and, for a TUN, the
// routes it captures.
type reloadCapture struct {
	rule, mode, label string
	routes            netset.Prefixes
}

// capturePolicy points policy at the TUN or TPROXY entry that tunRule or tproxyRule selected, if any, and returns it.
func (e *Engine) capturePolicy(policy *exit, conf *config.Config, tunRule, tproxyRule string) reloadCapture {
	switch {
	case tunRule != "":
		policy.plan = tunPlan(policy.noProxy, conf.TUN)
		routes := netset.PrefixesOf(policy.plan.tun.Routes...)
		// Until the TUN holds the new routes, the bypass keeps both the old and the new ones out of it.
		e.tunRoutes.store(e.tunRoutes.load().Union(routes))
		policy.routes = e.tunRoutes.load
		policy.base = bypassBase(policy.routes)
		return reloadCapture{rule: tunRule, mode: config.CaptureTUN, label: "TUN", routes: routes}
	case tproxyRule != "":
		policy.plan = tproxyPlan(policy.noProxy, conf.TPROXY)
		policy.base, policy.packet = tproxyBase(&e.tproxyEscape)
		return reloadCapture{rule: tproxyRule, mode: config.CaptureTPROXY, label: "TPROXY"}
	}
	return reloadCapture{}
}

// startNewRules starts every enabled rule that has no runtime yet, the one named tunRule or tproxyRule serving its
// capture, and returns the first listen errors they report within firstEventTimeout.
func (e *Engine) startNewRules(enabled []config.Rule, states []*ruleState, fingerprints map[string]string, policy exit, tunRule, tproxyRule string) []error {
	timer := time.NewTimer(firstEventTimeout)
	defer timer.Stop()
	firsts := make([]<-chan error, len(enabled))
	for index, rule := range enabled {
		if _, ok := e.runtimes[rule.Name]; ok {
			continue
		}
		rulePolicy := policy
		rulePolicy.tun = rule.Name == tunRule
		rulePolicy.tproxy = rule.Name == tproxyRule
		firsts[index] = e.startRule(rule, states[index], fingerprints[rule.Name], rulePolicy)
	}
	return collectFirstErrors(enabled, firsts, timer.C)
}

// collectReloadFailures joins failures with the web UI's listen error and the observer's rebuild error.
func (e *Engine) collectReloadFailures(failures []error) error {
	e.mu.Lock()
	webErr := e.webErr
	e.mu.Unlock()
	if webErr != nil {
		failures = append(failures, fmt.Errorf("web_ui: %w", webErr))
	}
	if err := e.refresh(); err != nil {
		failures = append(failures, err)
	}
	return errors.Join(failures...)
}

// configError marks a reload that applied nothing because the stored config failed to load or validate.
type configError struct{ error }

func (c configError) Unwrap() error { return c.error }

// failReload records a config error and tells the observer while the previous rules keep running.
func (e *Engine) failReload(err error) error {
	log.Error(err, i18n.ReloadConfig())
	e.mu.Lock()
	e.lastErr = err
	e.mu.Unlock()
	if refreshErr := e.refresh(); refreshErr != nil {
		err = errors.Join(err, refreshErr)
	}
	e.updateStatus()
	return configError{err}
}

// ruleInputs are the config settings a reload fingerprints its rules with, see enabled.
type ruleInputs struct {
	rules   []config.Rule
	noProxy []string
	udp     config.UDP
	dns     config.DNS
	ip      config.IP
	// captureRule, unless empty, is the rule serving the TUN or TPROXY entry, of captureMode "tun" or "tproxy", and
	// captureSettings the settings of that capture it cannot change while it runs.
	captureRule     string
	captureMode     string
	captureSettings string
}

// enabledRules is ruleInputs.enabled with the inputs as separate arguments, kept for the tests that call it.
func enabledRules(rules []config.Rule, noProxy []string, udp config.UDP, dns config.DNS, ip config.IP, captureRule, captureMode, captureSettings string) ([]config.Rule, map[string]string) {
	return ruleInputs{
		rules:           rules,
		noProxy:         noProxy,
		udp:             udp,
		dns:             dns,
		ip:              ip,
		captureRule:     captureRule,
		captureMode:     captureMode,
		captureSettings: captureSettings,
	}.enabled()
}

// enabled drops disabled rules and fingerprints the rest; proxy rules fold in the no-proxy list and the udp options
// (their SOCKS5 listeners follow them) so that changing either restarts them too, and with a TUN or TPROXY rule
// selected every rule also folds in the capture mode, and the selected rule a marker of its mode with the capture
// settings. What the capture changes in place, its routes and rules, see capturePlan, restarts no rule: the bypass of
// every rule follows the routes.
func (in ruleInputs) enabled() ([]config.Rule, map[string]string) {
	capture := in.captureRule != ""
	enabled := make([]config.Rule, 0, len(in.rules))
	fingerprints := make(map[string]string, len(in.rules))
	noProxyJSON, _ := json.Marshal(in.noProxy)
	udpJSON, _ := json.Marshal(in.udp)
	// The DNS queries go through the way of the rule dns.rule names, which changes with it.
	var dnsForward *config.Forward
	for _, rule := range in.rules {
		if in.dns.Rule != "" && rule.Name == in.dns.Rule {
			dnsForward = &rule.Forward
		}
	}
	dnsJSON, _ := json.Marshal(struct {
		DNS        config.DNS
		DNSForward *config.Forward
		IP         config.IP
	}{in.dns, dnsForward, in.ip})
	for _, rule := range in.rules {
		if rule.Disabled {
			continue
		}
		enabled = append(enabled, rule)
		ruleJSON, _ := json.Marshal(rule)
		fingerprint := string(ruleJSON)
		if rule.Forward.IsProxy() {
			fingerprint += string(noProxyJSON)
		}
		if rule.Forward.IsProxy() || rule.Name == in.captureRule {
			fingerprint += string(udpJSON)
		}
		if capture {
			fingerprint += in.captureMode
		}
		if rule.Name == in.captureRule {
			// The rule carrying the capture opens it with its settings and serves its UDP and DNS queries, by the IP families.
			fingerprint += in.captureMode + in.captureSettings + string(dnsJSON)
		}
		fingerprints[rule.Name] = fingerprint
	}
	return enabled, fingerprints
}

// stopStaleRules cancels every runtime whose rule vanished, changed or is not running, and waits for it to exit.
func (e *Engine) stopStaleRules(fingerprints map[string]string) {
	var stopped []*ruleRuntime
	for name, runtime := range e.runtimes {
		e.mu.Lock()
		running := runtime.state.running
		e.mu.Unlock()
		if fingerprint, ok := fingerprints[name]; ok && fingerprint == runtime.fingerprint && running {
			continue
		}
		runtime.cancel()
		stopped = append(stopped, runtime)
		delete(e.runtimes, name)
	}
	for _, runtime := range stopped {
		<-runtime.done
	}
}

// syncRuleStates publishes the state of every enabled rule, reusing the state of runtimes that survived.
func (e *Engine) syncRuleStates(enabled []config.Rule, tunRule string, addresses []netip.Prefix) []*ruleState {
	rules := make([]*ruleState, 0, len(enabled))
	for _, rule := range enabled {
		if runtime, ok := e.runtimes[rule.Name]; ok {
			rules = append(rules, runtime.state)
			continue
		}
		rules = append(rules, newRuleState(rule))
	}
	e.metrics.Sync(enabled, tunRule, addresses)
	e.mu.Lock()
	e.rules = rules
	e.mu.Unlock()
	return rules
}

// collectFirstErrors waits for each started rule's first listen result until deadline fires,
// after which only results already delivered are taken.
func collectFirstErrors(enabled []config.Rule, firsts []<-chan error, deadline <-chan time.Time) []error {
	var failures []error
	timedOut := false
	for index, first := range firsts {
		if first == nil {
			continue
		}
		var firstErr error
		if !timedOut {
			select {
			case firstErr = <-first:
			case <-deadline:
				timedOut = true
			}
		}
		if timedOut {
			select {
			case firstErr = <-first:
			default:
			}
		}
		if firstErr != nil {
			failures = append(failures, fmt.Errorf("rule %q: %w", enabled[index].Name, firstErr))
		}
	}
	return failures
}
