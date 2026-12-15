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
// worker calls it, so a.runtimes needs no lock.
func (a *Engine) reload() error {
	log.Info(i18n.ReloadConfig())
	conf, err := a.store.Load()
	if err == nil {
		err = config.Validate(conf)
	}
	if err != nil {
		return a.failReload(err)
	}
	a.mu.Lock()
	if a.root == nil {
		a.root, a.cancel = context.WithCancel(context.Background())
		a.runtimes = make(map[string]*ruleRuntime)
	}
	a.lastErr = nil
	a.mu.Unlock()

	a.listenWebUI(conf.WebUI.String())
	noProxy := conf.NoProxy.GetList(a.store.Dir())
	a.mu.Lock()
	a.noProxy = noProxy
	a.mu.Unlock()
	policy := exit{noProxy: noProxy, matcher: hostmatcher.NewMatcher(noProxy), base: directBase, udp: conf.UDP, dns: conf.DNS, ip: conf.IP}
	if rule, ok := conf.DNSRule(); ok {
		policy.dnsRule = &rule
	}
	tunRule, tproxyRule := a.syncCapture(conf.Capture, conf.Rules)
	captureRule, captureMode, label := "", "", ""
	var routes netset.Prefixes
	switch {
	case tunRule != "":
		policy.plan = tunPlan(noProxy, conf.TUN)
		routes = netset.PrefixesOf(policy.plan.tun.Routes...)
		// Until the TUN holds the new routes, the bypass keeps both the old and the new ones out of it.
		a.tunRoutes.store(a.tunRoutes.load().Union(routes))
		policy.routes = a.tunRoutes.load
		policy.base = bypassBase(policy.routes)
		captureRule, captureMode, label = tunRule, config.CaptureTUN, "TUN"
	case tproxyRule != "":
		policy.plan = tproxyPlan(noProxy, conf.TPROXY)
		policy.base, policy.packet = tproxyBase(&a.tproxyEscape)
		captureRule, captureMode, label = tproxyRule, config.CaptureTPROXY, "TPROXY"
	}
	enabled, fingerprints := enabledRules(conf.Rules, noProxy, conf.UDP, conf.DNS, conf.IP, captureRule, captureMode, captureSettings(captureMode, conf))
	if captureRule != "" {
		a.updateCapture(fingerprints, captureRule, label, policy.plan)
	}
	a.stopStaleRules(fingerprints)
	a.tunRoutes.store(routes)
	rules := a.syncRuleStates(enabled, tunRule, tunAddresses(conf.TUN))

	timer := time.NewTimer(firstEventTimeout)
	defer timer.Stop()
	firsts := make([]<-chan error, len(enabled))
	for index, rule := range enabled {
		if _, ok := a.runtimes[rule.Name]; ok {
			continue
		}
		rulePolicy := policy
		rulePolicy.tun = rule.Name == tunRule
		rulePolicy.tproxy = rule.Name == tproxyRule
		firsts[index] = a.startRule(rule, rules[index], fingerprints[rule.Name], rulePolicy)
	}
	failures := collectFirstErrors(enabled, firsts, timer.C)
	if err := a.configureGeo(conf, policy); err != nil {
		failures = append(failures, err)
	}

	a.mu.Lock()
	webErr := a.webErr
	a.mu.Unlock()
	if webErr != nil {
		failures = append(failures, fmt.Errorf("web_ui: %w", webErr))
	}
	if err := a.refresh(); err != nil {
		failures = append(failures, err)
	}
	a.updateStatus()
	return errors.Join(failures...)
}

// configError marks a reload that applied nothing because the stored config failed to load or validate.
type configError struct{ error }

func (e configError) Unwrap() error { return e.error }

// failReload records a config error and tells the observer while the previous rules keep running.
func (a *Engine) failReload(err error) error {
	log.Error(err, i18n.ReloadConfig())
	a.mu.Lock()
	a.lastErr = err
	a.mu.Unlock()
	if refreshErr := a.refresh(); refreshErr != nil {
		err = errors.Join(err, refreshErr)
	}
	a.updateStatus()
	return configError{err}
}

// enabledRules drops disabled rules and fingerprints the rest; proxy rules fold in the no-proxy
// list and the udp options (their SOCKS5 listeners follow them) so that changing either restarts them too, and with a TUN or TPROXY rule (captureRule, of
// captureMode "tun" or "tproxy") selected every rule also folds in the mode, and the selected rule a marker of its mode
// with the settings of the capture that it cannot change while it runs, captureSettings. What the capture changes in
// place, its routes and rules, see capturePlan, restarts no rule: the bypass of every rule follows the routes.
func enabledRules(rules []config.Rule, noProxy []string, udp config.UDP, dns config.DNS, ip config.IP, captureRule, captureMode, captureSettings string) ([]config.Rule, map[string]string) {
	capture := captureRule != ""
	enabled := make([]config.Rule, 0, len(rules))
	fingerprints := make(map[string]string, len(rules))
	noProxyJSON, _ := json.Marshal(noProxy)
	udpJSON, _ := json.Marshal(udp)
	// The DNS queries go through the way of the rule dns.rule names, which changes with it.
	var dnsForward *config.Forward
	for _, rule := range rules {
		if dns.Rule != "" && rule.Name == dns.Rule {
			dnsForward = &rule.Forward
		}
	}
	dnsJSON, _ := json.Marshal(struct {
		DNS        config.DNS
		DNSForward *config.Forward
		IP         config.IP
	}{dns, dnsForward, ip})
	for _, rule := range rules {
		if rule.Disabled {
			continue
		}
		enabled = append(enabled, rule)
		ruleJSON, _ := json.Marshal(rule)
		fingerprint := string(ruleJSON)
		if rule.Forward.IsProxy() {
			fingerprint += string(noProxyJSON)
		}
		if rule.Forward.IsProxy() || rule.Name == captureRule {
			fingerprint += string(udpJSON)
		}
		if capture {
			fingerprint += captureMode
		}
		if rule.Name == captureRule {
			// The rule carrying the capture opens it with its settings and serves its UDP and DNS queries, by the IP families.
			fingerprint += captureMode + captureSettings + string(dnsJSON)
		}
		fingerprints[rule.Name] = fingerprint
	}
	return enabled, fingerprints
}

// stopStaleRules cancels every runtime whose rule vanished, changed or is not running, and waits for it to exit.
func (a *Engine) stopStaleRules(fingerprints map[string]string) {
	var stopped []*ruleRuntime
	for name, runtime := range a.runtimes {
		a.mu.Lock()
		running := runtime.state.running
		a.mu.Unlock()
		if fingerprint, ok := fingerprints[name]; ok && fingerprint == runtime.fingerprint && running {
			continue
		}
		runtime.cancel()
		stopped = append(stopped, runtime)
		delete(a.runtimes, name)
	}
	for _, runtime := range stopped {
		<-runtime.done
	}
}

// syncRuleStates publishes the state of every enabled rule, reusing the state of runtimes that survived.
func (a *Engine) syncRuleStates(enabled []config.Rule, tunRule string, addresses []netip.Prefix) []*ruleState {
	rules := make([]*ruleState, 0, len(enabled))
	for _, rule := range enabled {
		if runtime, ok := a.runtimes[rule.Name]; ok {
			rules = append(rules, runtime.state)
			continue
		}
		rules = append(rules, newRuleState(rule))
	}
	a.metrics.Sync(enabled, tunRule, addresses)
	a.mu.Lock()
	a.rules = rules
	a.mu.Unlock()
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

// configureGeo points the resolver at the configured databases, cached under the config
// directory and downloaded through ip_location.download_rule. Unchanged settings keep the loaded
// databases; a changed download rule does not reload them either.
func (a *Engine) configureGeo(conf *config.Config, policy exit) error {
	a.geo.SetProxyHosts(conf.ProxyHosts())
	settings, err := conf.IPLocation.Settings(a.store.Dir())
	if err == nil {
		err = a.configureGeoDownload(conf, policy)
	}
	if err == nil {
		settings.Transport = a.geoDownload
		err = a.geo.Configure(settings)
	}
	if err != nil {
		return fmt.Errorf("ip_location: %w", err)
	}
	return nil
}
