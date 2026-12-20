package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"time"

	"github.com/wzshiming/hostmatcher"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/plugin"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/permuteproxy"
)

// firstEventTimeout bounds how long reload waits for new rules to report their first listen result.
const firstEventTimeout = 2 * time.Second

// rulePolicy is the outbound policy of one rule in a reload: the no-proxy list, its matcher, the first-hop base dialer, the
// destinations a TUN captures, how direct UDP leaves while a capture runs, and whether the rule serves the TUN or the TPROXY entry.
type rulePolicy struct {
	noProxy []string
	matcher hostmatcher.Matcher
	base    permuteproxy.Network
	// routes, unless nil, returns the destinations the TUN captures as they are now.
	routes func() netset.Prefixes
	// captures are the entries of the transparent proxy the reload runs, tproxy before tun, and carries tells whether
	// the rule serves them.
	captures []captureEntry
	carries  bool
	// plan is what the capture the rule serves takes, see capturePlan, and captureDNS and dnsRule what it answers DNS
	// by: those of one of captures, see forEntry.
	plan capturePlan
	// packet, unless nil, opens direct UDP sockets in place of newDirectUDP(routes).
	packet netflow.PacketListener
	// udp is how the TUN or TPROXY entry carries the UDP it captures and, once its mode is set, every SOCKS5 listener its associations.
	udp config.UDP
	// captureDNS is the DNS the TUN or TPROXY entry answers the DNS queries it captures by, the one its dns names, and
	// dnsRule the rule that DNS names, if any, see config.Config.DNSRule.
	captureDNS config.DNSGroup
	dnsRule    *config.Rule
	// dnsGroups are the DNS groups by name, which resolve the domains of the rules that name them, see dnsGroupOf.
	dnsGroups map[string]dnsGroupWay
	// ip is the IP families the traffic the TUN or TPROXY entry captures uses.
	ip config.IP
	// tunnel, unless nil, reports the datagrams of VPN tunnels, which have the UDP sessions the TUN or TPROXY entry
	// captures leave out of the capture once they send one, as the enabled plugins tell them, see plugin.Plugin.Tunnel.
	tunnel func(b []byte, addr net.Addr) bool
	// plugins are the enabled plugins, whose rules and sets the capture takes before its own.
	plugins []plugin.Plugin
	// fakeRanges are the ranges of the fake addresses the TUN or TPROXY entry answers the A and AAAA queries with, none
	// when fake_ip is off, and fakeFilter the domains it answers with real ones, see config.FakeIP.
	fakeRanges []netip.Prefix
	fakeFilter []string
	// capture is what the transparent proxy captures with, tun, tproxy or both as tun+tproxy, whose base the dials
	// take, which escapes it; empty while it is off, and they dial from this machine as they are. The ways of the
	// downloads are built over that base too, see downloadKey.
	capture string
}

// forEntry is policy for the capture of entry: its plan and the DNS it answers by.
func (policy rulePolicy) forEntry(entry captureEntry) rulePolicy {
	policy.plan, policy.captureDNS, policy.dnsRule = entry.plan, entry.dns, entry.dnsRule
	return policy
}

// reload applies the stored config: it restarts the rules whose definition changed, leaves the
// others running, and reports the first listen error of every started rule. Only the actions
// worker calls it, so e.runtimes needs no lock.
func (e *Engine) reload() error {
	log.Info(i18n.ReloadConfig())
	// A service installed or removed since, as by `jumpway install`, shows from here on.
	e.readStartup()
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
	e.language = conf.Language
	e.mu.Unlock()
	// Before the observer rebuilds the tray, which then reads in the language.
	i18n.SetLanguage(conf.Language)

	e.listenWebUI(conf.WebUI.String())
	// Before the captures that start serve a query, and in place for those that keep running.
	e.setHosts(conf.DNS)
	noProxy := conf.NoProxy.GetList(e.store.Dir())
	plugins := conf.EnabledPlugins()
	fakeRanges := conf.FakeIP.FakeIPRanges()
	e.mu.Lock()
	e.noProxy = noProxy
	e.systemProxySettings = conf.SystemProxy
	e.plugins = plugins
	e.fakeRanges = fakeRanges
	e.tunHosts = config.TUNAddressHosts(conf.TUN.Addresses)
	e.captureMode = conf.Capture.Mode
	e.captureIP = conf.IP
	e.mu.Unlock()
	// A pool kept from a capture that stopped serves the next only while the fake ranges stay its own.
	e.dropIdleFakeIP(fakeRanges)
	policy := rulePolicy{noProxy: noProxy, matcher: hostmatcher.NewMatcher(noProxy), base: directBase, udp: conf.UDP, ip: conf.IP,
		tunnel: plugin.Tunnel(plugins), plugins: plugins,
		// The hosts of the hops are those this machine dials, and so resolves, itself.
		fakeRanges: fakeRanges, fakeFilter: conf.FakeIP.FakeIPFilter(noProxy, conf.ProxyHosts())}
	if pool := e.fakeIP.Load(); pool != nil {
		// The capture that keeps running answers by the filter of now; one that restarts takes it as it opens.
		pool.SetFilter(policy.fakeFilter)
	}
	policy.dnsGroups = dnsGroupWays(conf)
	routedRules := make(map[string]config.Rule, len(conf.Rules))
	for _, rule := range conf.Rules {
		routedRules[rule.Name] = rule
	}
	e.routedRules.Store(&routedRules)
	carrying := e.syncCapture(conf.Capture, conf.Rules)
	capture := e.capturePolicy(&policy, conf, carrying)
	e.probe.Store(&probeState{conf: conf, policy: policy})
	// Before the captures and the rules that start route a connection, and in place for those that keep running; once
	// the policy is known, its base that escapes the capture included, which the ways of the download rules of the
	// lists and the hosts files are built by, as those of the rules are: over the base of no capture, the first hop of
	// a download through a rule would go into the TUN.
	listsErr := e.configureLists(conf, policy)
	enabled, fingerprints := ruleInputs{
		rules:           conf.Rules,
		noProxy:         noProxy,
		udp:             conf.UDP,
		fakeIP:          conf.FakeIP,
		captures:        policy.captures,
		dnsGroups:       policy.dnsGroups,
		ip:              conf.IP,
		captureRule:     capture.rule,
		captureMode:     policy.capture,
		captureSettings: capture.settings(conf),
	}.enabled()
	for _, entry := range policy.captures {
		// The TPROXY capture first: it takes the routes of the TUN, new and old, before the TUN takes the new ones.
		e.updateCapture(fingerprints, capture.rule, entry.kind, entry.plan)
	}
	e.stopStaleRules(fingerprints)
	e.tunRoutes.store(capture.routes)
	tunRule := ""
	if conf.Capture.Uses(config.CaptureTUN) {
		tunRule = capture.rule
	}
	rules := e.syncRuleStates(enabled, tunRule, tunAddresses(conf.TUN))

	failures := e.startNewRules(enabled, rules, fingerprints, policy, capture.rule)
	if err := e.configureGeo(conf, policy); err != nil {
		failures = append(failures, err)
	}
	if listsErr != nil {
		failures = append(failures, listsErr)
	}
	err = e.collectReloadFailures(failures)
	e.updateStatus()
	return err
}

// loadValidConfig loads the stored config and validates it. The ways of its rules go through the URLs of the nodes
// they name, see config.Node: a rule that names a node whose URL changed restarts, as its own way changed.
func (e *Engine) loadValidConfig() (*config.Config, error) {
	conf, err := e.store.Load()
	if err == nil {
		err = config.Validate(conf)
	}
	if err != nil {
		return nil, err
	}
	conf.ResolveNodes()
	return conf, nil
}

// reloadCapture is the transparent proxy a reload selected: the rule serving it, the entries it runs and, for a TUN,
// the routes it captures.
type reloadCapture struct {
	rule    string
	entries []captureEntry
	routes  netset.Prefixes
}

// settings are the settings of the entries of c that they cannot change while they run, see captureSettings.
func (c reloadCapture) settings(conf *config.Config) string {
	var settings string
	for _, entry := range c.entries {
		settings += captureSettings(entry.kind.mode, conf)
	}
	return settings
}

// capturePolicy points policy at the entries of the transparent proxy that carrying carries, those its mode runs, if
// any, and returns them. Each takes its rules as they are written, or the defaults of the mode; while both run, the
// TPROXY capture keeps the sockets of JumpWay off the routes of the TUN as well, and the dials escape both, see
// splitBase.
func (e *Engine) capturePolicy(policy *rulePolicy, conf *config.Config, carrying string) reloadCapture {
	if carrying == "" {
		return reloadCapture{}
	}
	mode, shared := conf.Capture.Mode, conf.Capture.Shared()
	c := reloadCapture{rule: carrying}
	var tunEntry *captureEntry
	if conf.Capture.Uses(config.CaptureTUN) {
		plan := tunPlan(policy.noProxy, withCaptureSets(conf.TUN.WithDefaults(mode, policy.plugins), policy.fakeRanges, config.TUNAddressHosts(conf.TUN.Addresses)))
		c.routes = netset.PrefixesOf(plan.tun.Routes...)
		// Until the TUN holds the new routes, the bypass keeps both the old and the new ones out of it.
		e.tunRoutes.store(e.tunRoutes.load().Union(c.routes))
		policy.routes = e.tunRoutes.load
		tunEntry = &captureEntry{kind: tunKind, plan: plan}
	}
	if conf.Capture.Uses(config.CaptureTPROXY) {
		var tunRoutes []netip.Prefix
		if shared {
			tunRoutes = e.tunRoutes.load().Prefixes()
		}
		plan := tproxyPlan(policy.noProxy, withCaptureSets(conf.TPROXY.WithDefaults(mode, conf.IP, policy.plugins), policy.fakeRanges, config.TUNAddressHosts(conf.TUN.Addresses)), tunRoutes)
		c.entries = append(c.entries, captureEntry{kind: tproxyKind, plan: plan})
	}
	if tunEntry != nil {
		c.entries = append(c.entries, *tunEntry)
	}
	for i := range c.entries {
		entry := &c.entries[i]
		entry.dns = conf.CaptureDNS(entry.kind.mode)
		if rule, ok := conf.DNSRule(entry.kind.mode); ok {
			entry.dnsRule = &rule
		}
	}
	policy.captures = c.entries
	switch {
	case shared:
		policy.base, policy.packet = splitBase(&e.tproxyEscape, policy.routes)
		policy.capture = config.CaptureTUN + "+" + config.CaptureTPROXY
	case tunEntry != nil:
		policy.base = bypassBase(policy.routes)
		policy.capture = config.CaptureTUN
	default:
		policy.base, policy.packet = tproxyBase(&e.tproxyEscape)
		policy.capture = config.CaptureTPROXY
	}
	policy.base = fakeIPBase(policy.base, e.fakeIP.Load)
	// Until a capture runs, the rules answer the DNS by that of its first entry.
	*policy = policy.forEntry(c.entries[0])
	return c
}

// startNewRules starts every enabled rule that has no runtime yet, the one named carrying serving the transparent
// proxy, and returns the first listen errors they report within firstEventTimeout.
func (e *Engine) startNewRules(enabled []config.Rule, states []*Rule, fingerprints map[string]string, policy rulePolicy, carrying string) []error {
	timer := time.NewTimer(firstEventTimeout)
	defer timer.Stop()
	firsts := make([]<-chan error, len(enabled))
	for index, rule := range enabled {
		if _, ok := e.runtimes[rule.Name]; ok {
			continue
		}
		forRule := policy
		forRule.carries = rule.Name == carrying && len(policy.captures) != 0
		firsts[index] = e.startRule(rule, states[index], fingerprints[rule.Name], forRule)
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
	return err
}

// ruleInputs are the config settings a reload fingerprints its rules with, see enabled.
type ruleInputs struct {
	rules   []config.Rule
	noProxy []string
	udp     config.UDP
	// fakeIP is the fake IP of the TUN or TPROXY entry.
	fakeIP config.FakeIP
	// captures are the entries of the transparent proxy, with the DNS each answers by and the rule it names, if any.
	captures []captureEntry
	// dnsGroups are the DNS groups by name, see rulePolicy.
	dnsGroups map[string]dnsGroupWay
	ip        config.IP
	// captureRule, unless empty, is the rule serving the transparent proxy, which captures with captureMode, "tun",
	// "tproxy" or "tun+tproxy", and captureSettings the settings of those captures they cannot change while they run.
	captureRule     string
	captureMode     string
	captureSettings string
}

// enabled drops disabled rules and fingerprints the rest; proxy rules fold in the no-proxy list and the udp options
// (their SOCKS5 listeners follow them) so that changing either restarts them too, a rule that names a DNS group folds
// in the group, the forward of the rule it names, the no-proxy list and the udp options, which its queries go by, a
// rule whose routes hand connections to other rules their forwards and DNS groups, and
// with a TUN or TPROXY rule selected every rule also folds in the capture mode, and the selected rule a marker of its
// mode with the capture settings. What the capture changes in place, its routes and rules, see capturePlan, restarts
// no rule: the bypass of every rule follows the routes.
func (in ruleInputs) enabled() ([]config.Rule, map[string]string) {
	capture := in.captureRule != ""
	enabled := make([]config.Rule, 0, len(in.rules))
	fingerprints := make(map[string]string, len(in.rules))
	noProxyJSON, _ := json.Marshal(in.noProxy)
	udpJSON, _ := json.Marshal(in.udp)
	// The DNS queries go through the way of the rule the DNS each capture answers by names, which changes with it.
	// Each capture answers by its DNS alone, which it folds in but for the hosts, which change in the capture that
	// runs, see Engine.setHosts: the other DNS, and the default one unless it answers by it, are those of the rules.
	type entryDNS struct {
		Capture    config.DNSGroup
		DNSForward *config.Forward
	}
	dns := make([]entryDNS, 0, len(in.captures))
	for _, entry := range in.captures {
		var dnsForward *config.Forward
		if entry.dnsRule != nil {
			dnsForward = &entry.dnsRule.Forward
		}
		captureDNS := entry.dns
		// Which DNS is the default tells nothing more than which DNS the capture answers by.
		captureDNS.Hosts, captureDNS.HostsFiles, captureDNS.SystemHosts, captureDNS.Default = nil, nil, false, false
		dns = append(dns, entryDNS{captureDNS, dnsForward})
	}
	dnsJSON, _ := json.Marshal(struct {
		Captures []entryDNS
		FakeIP   config.FakeIP
		IP       config.IP
	}{dns, in.fakeIP, in.ip})
	for _, rule := range in.rules {
		if rule.Disabled {
			continue
		}
		enabled = append(enabled, rule)
		ruleJSON, _ := json.Marshal(rule)
		fingerprint := string(ruleJSON)
		// The rule carrying a capture is a proxy too: a port forward carries none.
		if rule.Forward.IsProxy() {
			fingerprint += string(noProxyJSON) + string(udpJSON)
		}
		if way, ok := in.dnsGroups[rule.Forward.DNS]; ok {
			fingerprint += dnsGroupFingerprint(way) + string(noProxyJSON) + string(udpJSON)
		}
		// The connections its routes hand to other rules go through their forward ways, and their DNS groups.
		for _, routed := range routedRules(in.rules, rule) {
			forwardJSON, _ := json.Marshal(routed.Forward)
			fingerprint += string(forwardJSON)
			if way, ok := in.dnsGroups[routed.Forward.DNS]; ok {
				fingerprint += dnsGroupFingerprint(way)
			}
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

// routedRules are the rules the routes of rule hand connections to, see config.Route.Rule, and those the routes of
// these hand them to, each once, in the order they come to.
func routedRules(rules []config.Rule, rule config.Rule) []config.Rule {
	var routed []config.Rule
	seen := map[string]bool{rule.Name: true}
	next := rule.Forward.RoutedRules()
	for len(next) != 0 {
		name := next[0]
		next = next[1:]
		if seen[name] {
			continue
		}
		seen[name] = true
		for _, candidate := range rules {
			if candidate.Name == name {
				routed = append(routed, candidate)
				next = append(next, candidate.Forward.RoutedRules()...)
				break
			}
		}
	}
	return routed
}

// stopStaleRules cancels every runtime whose rule vanished, changed or is not running, and waits for it to exit.
func (e *Engine) stopStaleRules(fingerprints map[string]string) {
	var stopped []*ruleRuntime
	for name, runtime := range e.runtimes {
		e.mu.Lock()
		running := runtime.state.Running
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
func (e *Engine) syncRuleStates(enabled []config.Rule, tunRule string, addresses []netip.Prefix) []*Rule {
	rules := make([]*Rule, 0, len(enabled))
	for _, rule := range enabled {
		if runtime, ok := e.runtimes[rule.Name]; ok {
			rules = append(rules, runtime.state)
			continue
		}
		rules = append(rules, newRule(rule))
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
