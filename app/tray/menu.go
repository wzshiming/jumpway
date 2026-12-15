package tray

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gogpu/systray"
	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/engine"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
)

// The menu reads, top to bottom:
//
//	JumpWay · 2/3 rules running      status, or the error of the last reload
//	Open Web UI · 127.0.0.1:1098     also what a left click on the icon does
//	─────
//	System Proxy · alpha          ▸  Off, then each local HTTP proxy
//	TUN · Off                     ▸  Off, then each rule on this machine
//	TPROXY · Off                  ▸  as TUN
//	─────
//	Rules                         ▸  a line per rule; clicking one copies its address
//	Copy Proxy Command            ▸  the export commands of the local HTTP proxies
//	─────
//	Settings                      ▸  config, logs, launch at startup and keep the administrator authorization
//	About
//	Quit
//
// Rebuild builds it again after a reload; Update only relabels and rechecks it.
type menuItems struct {
	header      *systray.MenuItem
	web         *systray.MenuItem
	proxy       *systray.MenuItem
	tunMenu     *systray.MenuItem
	tproxyMenu  *systray.MenuItem
	rules       map[string]*systray.MenuItem
	manual      *systray.MenuItem
	proxies     map[string]*systray.MenuItem
	tunOff      *systray.MenuItem
	tun         map[string]*systray.MenuItem
	tproxyOff   *systray.MenuItem
	tproxy      map[string]*systray.MenuItem
	exports     map[string]*systray.MenuItem
	noLocalRule *systray.MenuItem
}

// menuSnapshot is what the menu and the tooltip show of an engine snapshot.
type menuSnapshot struct {
	// header is the first line of the menu: the rules running, or the error of the last reload.
	header string
	// web labels the Web UI entry, webReady tells whether it can be opened.
	web      string
	webReady bool
	// proxy, tunLabel and tproxyLabel label the submenus of the three modes with their selection.
	proxy, tunLabel, tproxyLabel string
	tooltip                      string
	rules                        []ruleMenuEntry
	// selected, tun and tproxy name the rules the modes run from, empty when off or when the menu does not list it.
	selected, tun, tproxy string
	tunRules              []string
	items                 *menuItems
}

type ruleMenuEntry struct {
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

func menuModel(rules []engine.Rule) []ruleMenuEntry {
	entries := make([]ruleMenuEntry, 0, len(rules))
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
		entries = append(entries, ruleMenuEntry{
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

func (a *App) menuSnapshot() menuSnapshot {
	state := a.snapshot()
	a.mu.Lock()
	items := a.menuItems
	a.mu.Unlock()

	rules := menuModel(state.Rules)
	snapshot := menuSnapshot{rules: rules, items: items}
	running, locals := 0, 0
	for _, rule := range rules {
		if rule.running {
			running++
		}
		if rule.localProxy && rule.name == state.SystemProxyRule {
			snapshot.selected = rule.name
		}
	}
	for _, rule := range state.Rules {
		if rule.TUNCapable() {
			snapshot.tunRules = append(snapshot.tunRules, rule.Name)
		}
		if rule.LocalProxy() {
			locals++
		}
	}
	snapshot.tun = snapshot.listed(state.TUNRule)
	snapshot.tproxy = snapshot.listed(state.TPROXYRule)

	summary := i18n.NoRules()
	if len(rules) != 0 {
		summary = i18n.RulesRunning(running, len(rules))
	}
	snapshot.header = jumpway.AppName + sep + summary
	if state.LastErr != nil {
		snapshot.header = "⚠ " + truncate(state.LastErr.Error())
	}

	switch {
	case state.WebErr != nil:
		snapshot.web = i18n.WebUI() + sep + truncate(state.WebErr.Error())
	case state.WebAddress != "":
		snapshot.web = i18n.OpenWebUI() + sep + state.WebAddress
		snapshot.webReady = true
	default:
		snapshot.web = i18n.OpenWebUI()
	}

	snapshot.proxy = i18n.SystemProxy() + sep + orOff(snapshot.selected)
	snapshot.tunLabel = i18n.TUN() + sep + orOff(snapshot.tun)
	snapshot.tproxyLabel = i18n.TPROXY() + sep + orOff(snapshot.tproxy)

	lines := []string{jumpway.AppName + sep + summary}
	for _, err := range []error{state.LastErr, state.WebErr} {
		if err != nil {
			lines = append(lines, "⚠ "+truncate(err.Error()))
		}
	}
	if locals != 0 || snapshot.selected != "" {
		lines = append(lines, i18n.SystemProxy()+": "+orOff(snapshot.selected))
	}
	if tunSupported() {
		lines = append(lines, i18n.TUN()+": "+orOff(snapshot.tun))
	}
	if tproxySupported() {
		lines = append(lines, i18n.TPROXY()+": "+orOff(snapshot.tproxy))
	}
	snapshot.tooltip = strings.Join(lines, "\n")
	return snapshot
}

func (a *App) buildMenu() *systray.Menu {
	snapshot := a.menuSnapshot()
	menu := systray.NewMenu()
	items := &menuItems{
		rules:   make(map[string]*systray.MenuItem),
		proxies: make(map[string]*systray.MenuItem),
		tun:     make(map[string]*systray.MenuItem),
		tproxy:  make(map[string]*systray.MenuItem),
		exports: make(map[string]*systray.MenuItem),
	}

	items.header = menu.Add(snapshot.header, nil)
	items.header.SetDisabled(true)
	items.web = menu.Add(snapshot.web, a.openWebUI)
	items.web.SetDisabled(!snapshot.webReady)
	menu.AddSeparator()

	proxies := systray.NewMenu()
	items.manual = proxies.AddCheckbox(i18n.Off(), snapshot.selected == "", func() {
		a.engine.SelectSystemProxy("")
	})
	var locals []ruleMenuEntry
	for _, rule := range snapshot.rules {
		if !rule.localProxy {
			continue
		}
		locals = append(locals, rule)
		items.proxies[rule.name] = proxies.AddCheckbox(rule.label, snapshot.selected == rule.name, func() {
			a.engine.SelectSystemProxy(rule.name)
		})
	}
	if len(locals) == 0 {
		proxies.AddSeparator()
		items.noLocalRule = proxies.Add(i18n.NoLocalRule(), nil)
		items.noLocalRule.SetDisabled(true)
	}
	items.proxy = menu.AddSubmenu(snapshot.proxy, proxies)
	if tunSupported() {
		items.tunMenu, items.tunOff = addCaptureMenu(menu, snapshot.tunLabel, snapshot.tun, snapshot.tunRules, items.tun, a.engine.SelectTUN)
	}
	if tproxySupported() {
		items.tproxyMenu, items.tproxyOff = addCaptureMenu(menu, snapshot.tproxyLabel, snapshot.tproxy, snapshot.tunRules, items.tproxy, a.engine.SelectTPROXY)
	}
	menu.AddSeparator()

	rules := systray.NewMenu()
	for _, rule := range snapshot.rules {
		items.rules[rule.name] = rules.Add(rule.status, func() { a.do(func() { a.copyAddress(rule.name) }) })
	}
	if len(snapshot.rules) == 0 {
		rules.Add(i18n.NoRules(), nil).SetDisabled(true)
	}
	menu.AddSubmenu(i18n.Rules(), rules)

	exports := systray.NewMenu()
	switch len(locals) {
	case 0:
		exports.Add(i18n.NoLocalRule(), nil).SetDisabled(true)
	case 1:
		// The only local proxy needs no submenu of its own.
		a.addExportKinds(exports, locals[0].name)
	default:
		for _, rule := range locals {
			items.exports[rule.name] = a.addExportCommands(exports, rule)
		}
	}
	menu.AddSubmenu(i18n.CopyProxyCommand(), exports)
	menu.AddSeparator()

	settings := systray.NewMenu()
	a.itemEditConfig(settings)
	a.itemReloadConfig(settings)
	a.itemOpenConfigDir(settings)
	settings.AddSeparator()
	a.itemLog(settings)
	settings.AddSeparator()
	a.itemDaemon(settings)
	if tunSupported() || tproxySupported() {
		a.itemPrivileged(settings)
	}
	menu.AddSubmenu(i18n.Settings(), settings)
	a.itemAbout(menu)
	a.itemQuit(menu)

	a.mu.Lock()
	a.menuItems = items
	a.mu.Unlock()
	return menu
}

func (a *App) rebuildMenu() error {
	if a.tray == nil {
		return nil
	}
	a.mu.Lock()
	previous := a.menuItems
	a.mu.Unlock()
	menu := a.buildMenu()
	err := runOnMain(func() { a.tray.SetMenu(menu) })
	if err == nil {
		a.updateTooltip(a.menuSnapshot().tooltip)
		return nil
	}
	err = fmt.Errorf("rebuild tray menu: %w", err)
	log.Error(err, i18n.ReloadConfig())
	a.mu.Lock()
	// The installed menu stays; keep routing status updates to its items.
	a.menuItems = previous
	a.mu.Unlock()
	return err
}

func (a *App) updateStatus() {
	snapshot := a.menuSnapshot()
	a.updateTooltip(snapshot.tooltip)
	items := snapshot.items
	if items == nil {
		return
	}
	setLabel(items.header, snapshot.header)
	setLabel(items.web, snapshot.web)
	if items.web != nil {
		items.web.SetDisabled(!snapshot.webReady)
	}
	setLabel(items.proxy, snapshot.proxy)
	setLabel(items.tunMenu, snapshot.tunLabel)
	setLabel(items.tproxyMenu, snapshot.tproxyLabel)
	for _, rule := range snapshot.rules {
		setLabel(items.rules[rule.name], rule.status)
		if rule.localProxy {
			setLabel(items.proxies[rule.name], rule.label)
			setLabel(items.exports[rule.name], rule.label)
		}
	}
	checkCapture(items.manual, items.proxies, snapshot.selected)
	checkCapture(items.tunOff, items.tun, snapshot.tun)
	checkCapture(items.tproxyOff, items.tproxy, snapshot.tproxy)
}

// updateTooltip sets the tooltip of the tray icon when it changed.
func (a *App) updateTooltip(text string) {
	a.mu.Lock()
	changed := a.tooltip != text
	a.tooltip = text
	a.mu.Unlock()
	if !changed || a.tray == nil {
		return
	}
	err := runOnMain(func() { a.tray.SetTooltip(text) })
	if err != nil {
		log.Error(err, "Unable to set the tray tooltip")
	}
}

// tunSupported and tproxySupported report whether this platform offers the TUN and the TPROXY entries.
var (
	tunSupported    = engine.TUNSupported
	tproxySupported = engine.TPROXYSupported
)

// listed is name when it is a rule the capture entries offer, else empty.
func (s menuSnapshot) listed(name string) string {
	if slices.Contains(s.tunRules, name) {
		return name
	}
	return ""
}

// addCaptureMenu adds the submenu of a capture entry: Off, then one checkbox per rule into items, selected checked;
// it returns the entry and its Off item.
func addCaptureMenu(menu *systray.Menu, label, selected string, rules []string, items map[string]*systray.MenuItem, choose func(string)) (entry, off *systray.MenuItem) {
	sub := systray.NewMenu()
	off = sub.AddCheckbox(i18n.Off(), selected == "", func() { choose("") })
	if len(rules) != 0 {
		sub.AddSeparator()
	}
	for _, name := range rules {
		items[name] = sub.AddCheckbox(name, selected == name, func() { choose(name) })
	}
	return menu.AddSubmenu(label, sub), off
}

// checkCapture checks the item of the selected rule of an exclusive choice, Off when none.
func checkCapture(off *systray.MenuItem, items map[string]*systray.MenuItem, selected string) {
	for name, item := range items {
		item.SetChecked(selected == name)
	}
	if off != nil {
		off.SetChecked(selected == "")
	}
}

// setItemLabel relabels a menu item; tests watch it, as an item does not tell its label.
var setItemLabel = (*systray.MenuItem).SetLabel

func setLabel(item *systray.MenuItem, label string) {
	if item != nil {
		setItemLabel(item, label)
	}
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
