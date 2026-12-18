package tray

import (
	"slices"
	"strings"

	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/engine"
	"github.com/wzshiming/jumpway/i18n"
)

// menuView is what the menu and the tooltip show of an engine snapshot.
type menuView struct {
	// header is the first line of the menu: the rules running, or the error of the last reload.
	header string
	// web labels the Web UI entry, webReady tells whether it can be opened.
	web      string
	webReady bool
	// proxy, tunLabel and tproxyLabel label the submenus of the three modes with their selection.
	proxy, tunLabel, tproxyLabel string
	tooltip                      string
	rules                        []ruleEntry
	// selected, tun and tproxy name the rules the modes run from, empty when off or when the menu does not list it.
	selected, tun, tproxy string
	// tunOn and tproxyOn are what the TUN and the TPROXY entries run on once they are up: the TUN's interface and the
	// packet filter backend.
	tunOn, tproxyOn string
	// language is the language the config sets, empty when the tray follows the system's.
	language string
	// killSwitch tells that the config turns the kill switch on, which killSwitchLabel labels with what it does.
	killSwitch      bool
	killSwitchLabel string
	// captureRules are the rules the TUN and the TPROXY entries offer.
	captureRules []string
	items        *menuItems
}

// ruleEntry is how the menu shows a rule.
type ruleEntry struct {
	name       string
	address    string
	label      string
	status     string
	running    bool
	localProxy bool
}

// maxLabel is how many characters of an error a menu label shows; the log has the rest.
const maxLabel = 64

const (
	glyphRunning  = "●" // ●
	glyphRetrying = "◐" // ◐
	glyphStopped  = "○" // ○
	sep           = " · "
)

// ruleEntries returns the menu entries of rules, in their order.
func ruleEntries(rules []engine.Rule) []ruleEntry {
	entries := make([]ruleEntry, 0, len(rules))
	for _, rule := range rules {
		address := rule.DisplayAddress()
		glyph, state := glyphStopped, i18n.Stopped()
		if rule.Running {
			glyph, state = glyphRunning, i18n.Running()
		} else if rule.Attempt > 0 {
			glyph, state = glyphRetrying, i18n.Retrying(rule.Attempt)
		}
		status := glyph + " " + rule.Name + sep + address
		if rule.Target != "" {
			status += " → " + rule.Target
		}
		status += sep + state
		if rule.Remote {
			status += sep + i18n.Remote()
		}
		entries = append(entries, ruleEntry{
			name:       rule.Name,
			address:    address,
			label:      rule.Name + " (" + address + ")",
			status:     status,
			running:    rule.Running,
			localProxy: rule.LocalProxy(),
		})
	}
	return entries
}

// view returns what the menu shows of the engine's state, with the items the menu has now.
func (a *App) view() menuView {
	state := a.snapshot()
	a.mu.Lock()
	items := a.menuItems
	a.mu.Unlock()

	v := menuView{rules: ruleEntries(state.Rules), items: items}
	for _, rule := range v.rules {
		if rule.localProxy && rule.name == state.SystemProxyRule {
			v.selected = rule.name
		}
	}
	for _, rule := range state.Rules {
		if rule.TUNCapable() {
			v.captureRules = append(v.captureRules, rule.Name)
		}
	}
	v.tun = v.listed(state.TUNRule)
	v.tproxy = v.listed(state.TPROXYRule)
	if rule, ok := state.Rule(v.tun); ok {
		v.tunOn = rule.Tun
	}
	if rule, ok := state.Rule(v.tproxy); ok {
		v.tproxyOn = rule.TProxy
	}
	v.language = state.Language

	summary := summaryLine(v.rules)
	v.header = headerLine(summary, state.LastErr)
	v.web, v.webReady = webLabel(state)
	v.proxy = i18n.SystemProxy() + sep + orOff(v.selected)
	v.tunLabel = i18n.TUN() + sep + captureLabel(v.tun, v.tunOn)
	v.tproxyLabel = i18n.TPROXY() + sep + captureLabel(v.tproxy, v.tproxyOn)
	v.killSwitch, v.killSwitchLabel = state.KillSwitch, killSwitchLabel(state)
	v.tooltip = strings.Join(v.tooltipLines(summary, state), "\n")
	return v
}

// summaryLine names the app and tells how many of the rules run.
func summaryLine(rules []ruleEntry) string {
	if len(rules) == 0 {
		return jumpway.AppName + sep + i18n.NoRules()
	}
	running := 0
	for _, rule := range rules {
		if rule.running {
			running++
		}
	}
	return jumpway.AppName + sep + i18n.RulesRunning(running, len(rules))
}

// headerLine is the first line of the menu: summary, or the error of the last reload when there is one.
func headerLine(summary string, lastErr error) string {
	if lastErr != nil {
		return warning(lastErr)
	}
	return summary
}

// webLabel labels the Web UI entry, and tells whether the Web UI listens, so that the entry can open it.
func webLabel(state engine.Snapshot) (label string, ready bool) {
	switch {
	case state.WebErr != nil:
		return i18n.WebUI() + sep + truncate(state.WebErr.Error()), false
	case state.WebAddress != "":
		return i18n.OpenWebUI() + sep + state.WebAddress, true
	default:
		return i18n.OpenWebUI(), false
	}
}

// tooltipLines are the lines of the tooltip: summary, the errors, then the modes this platform offers. The system
// proxy shows only when a rule can serve it.
func (v menuView) tooltipLines(summary string, state engine.Snapshot) []string {
	lines := []string{summary}
	for _, err := range []error{state.LastErr, state.WebErr} {
		if err != nil {
			lines = append(lines, warning(err))
		}
	}
	if v.hasLocalProxy() {
		lines = append(lines, i18n.SystemProxy()+": "+orOff(v.selected))
	}
	if tunSupported() {
		lines = append(lines, i18n.TUN()+": "+captureLabel(v.tun, v.tunOn))
	}
	if tproxySupported() {
		lines = append(lines, i18n.TPROXY()+": "+captureLabel(v.tproxy, v.tproxyOn))
	}
	if v.killSwitch && (state.KillSwitchBlocking || state.KillSwitchErr != nil) {
		lines = append(lines, v.killSwitchLabel)
	}
	return lines
}

// killSwitchLabel labels the kill switch: with Blocking while it blocks, and with why it does not while it would.
func killSwitchLabel(state engine.Snapshot) string {
	switch {
	case !state.KillSwitch:
		return i18n.KillSwitch()
	case state.KillSwitchBlocking:
		return i18n.KillSwitch() + sep + i18n.Blocking()
	case state.KillSwitchErr != nil:
		return i18n.KillSwitch() + sep + warning(state.KillSwitchErr)
	}
	return i18n.KillSwitch()
}

// localProxies are the rules the system proxy and the export commands can use.
func (v menuView) localProxies() []ruleEntry {
	var locals []ruleEntry
	for _, rule := range v.rules {
		if rule.localProxy {
			locals = append(locals, rule)
		}
	}
	return locals
}

// hasLocalProxy tells whether a rule can serve the system proxy.
func (v menuView) hasLocalProxy() bool {
	return slices.ContainsFunc(v.rules, func(rule ruleEntry) bool { return rule.localProxy })
}

// listed is name when it is a rule the capture entries offer, else empty.
func (v menuView) listed(name string) string {
	if slices.Contains(v.captureRules, name) {
		return name
	}
	return ""
}

// captureLabel tells the rule a capture entry runs from, with what it runs on once it is up, the TUN's interface or
// the packet filter backend, as the web UI shows them; Off when it runs from none.
func captureLabel(name, on string) string {
	switch {
	case name == "":
		return i18n.Off()
	case on == "":
		return name
	}
	return name + " (" + on + ")"
}

// warning is the one-line label of an error.
func warning(err error) string {
	return "⚠ " + truncate(err.Error())
}

// orOff is name, or Off when it is empty.
func orOff(name string) string {
	if name == "" {
		return i18n.Off()
	}
	return name
}

// truncate shortens text to one line of at most maxLabel characters.
func truncate(text string) string {
	if line, _, found := strings.Cut(text, "\n"); found {
		text = line + "…"
	}
	runes := []rune(text)
	if len(runes) <= maxLabel {
		return text
	}
	return string(runes[:maxLabel-1]) + "…"
}
