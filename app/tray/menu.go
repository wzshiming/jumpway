package tray

import (
	"fmt"

	"github.com/gogpu/systray"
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
//	TUN · alpha (utun4)           ▸  Off, then each rule on this machine; the interface once it is up
//	TPROXY · Off                  ▸  as TUN, with the packet filter backend once it is up
//	✓ Kill Switch · Blocking         blocks the traffic of TUN or TPROXY while it is on but not up
//	─────
//	Rules                         ▸  a line per rule; clicking one copies its address
//	Copy Proxy Command            ▸  the export commands of the local HTTP proxies
//	─────
//	Settings                      ▸  config, logs, launch at startup and the language
//	About
//	Quit
//
// The web UI shows and changes the same: the modes, saved but for the system proxy, and the language, saved in the
// config, whose reload rebuilds the menu in it. Rebuild builds it again after a reload; Update only relabels and
// rechecks it.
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
	killSwitch  *systray.MenuItem
	exports     map[string]*systray.MenuItem
	noLocalRule *systray.MenuItem
	// languages are the choices of the Language submenu by code, "" for the system's.
	languages map[string]*systray.MenuItem
}

// newMenuItems returns the items of a menu yet to be built.
func newMenuItems() *menuItems {
	return &menuItems{
		rules:     make(map[string]*systray.MenuItem),
		proxies:   make(map[string]*systray.MenuItem),
		tun:       make(map[string]*systray.MenuItem),
		tproxy:    make(map[string]*systray.MenuItem),
		exports:   make(map[string]*systray.MenuItem),
		languages: make(map[string]*systray.MenuItem),
	}
}

// buildMenu builds the menu of the engine's state and routes status updates to its items.
func (a *App) buildMenu() *systray.Menu {
	v := a.view()
	locals := v.localProxies()
	menu := systray.NewMenu()
	items := newMenuItems()

	a.addHeader(menu, items, v)
	menu.AddSeparator()
	a.addSystemProxyMenu(menu, items, v, locals)
	a.addCaptureMenus(menu, items, v)
	menu.AddSeparator()
	a.addRulesMenu(menu, items, v)
	a.addExportMenu(menu, items, locals)
	menu.AddSeparator()
	a.addSettingsMenu(menu, items, v)
	a.itemAbout(menu)
	a.itemQuit(menu)

	a.mu.Lock()
	a.menuItems = items
	a.mu.Unlock()
	return menu
}

// addHeader adds the status line and the Web UI entry.
func (a *App) addHeader(menu *systray.Menu, items *menuItems, v menuView) {
	items.header = menu.Add(v.header, nil)
	items.header.SetDisabled(true)
	items.web = menu.Add(v.web, a.openWebUI)
	items.web.SetDisabled(!v.webReady)
}

// addSystemProxyMenu adds the System Proxy submenu: Off, then a checkbox per local proxy.
func (a *App) addSystemProxyMenu(menu *systray.Menu, items *menuItems, v menuView, locals []ruleEntry) {
	proxies := systray.NewMenu()
	items.manual = proxies.AddCheckbox(i18n.Off(), v.selected == "", func() {
		a.engine.SelectSystemProxy("")
	})
	for _, rule := range locals {
		items.proxies[rule.name] = proxies.AddCheckbox(rule.label, v.selected == rule.name, func() {
			a.engine.SelectSystemProxy(rule.name)
		})
	}
	if len(locals) == 0 {
		proxies.AddSeparator()
		items.noLocalRule = proxies.Add(i18n.NoLocalRule(), nil)
		items.noLocalRule.SetDisabled(true)
	}
	items.proxy = menu.AddSubmenu(v.proxy, proxies)
}

// addCaptureMenus adds the TUN and the TPROXY submenus this platform offers, and the kill switch where it blocks with
// the packet filter of TPROXY.
func (a *App) addCaptureMenus(menu *systray.Menu, items *menuItems, v menuView) {
	if tunSupported() {
		items.tunMenu, items.tunOff = addCaptureMenu(menu, v.tunLabel, v.tun, v.captureRules, items.tun, a.engine.SelectTUN)
	}
	if tproxySupported() {
		items.tproxyMenu, items.tproxyOff = addCaptureMenu(menu, v.tproxyLabel, v.tproxy, v.captureRules, items.tproxy, a.engine.SelectTPROXY)
		// Saved in the config, as the web UI does; the reload rebuilds the menu with it.
		items.killSwitch = menu.AddCheckbox(v.killSwitchLabel, v.killSwitch, func() { a.engine.SetKillSwitchAsync(!v.killSwitch) })
	}
}

// addRulesMenu adds the Rules submenu: a line per rule, which copies its address.
func (a *App) addRulesMenu(menu *systray.Menu, items *menuItems, v menuView) {
	rules := systray.NewMenu()
	for _, rule := range v.rules {
		items.rules[rule.name] = rules.Add(rule.status, func() { a.do(func() { a.copyAddress(rule.name) }) })
	}
	if len(v.rules) == 0 {
		rules.Add(i18n.NoRules(), nil).SetDisabled(true)
	}
	menu.AddSubmenu(i18n.Rules(), rules)
}

// addExportMenu adds the Copy Proxy Command submenu of the local proxies.
func (a *App) addExportMenu(menu *systray.Menu, items *menuItems, locals []ruleEntry) {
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
}

// addSettingsMenu adds the Settings submenu: the config, the log, launching at startup and the language.
func (a *App) addSettingsMenu(menu *systray.Menu, items *menuItems, v menuView) {
	settings := systray.NewMenu()
	a.itemEditConfig(settings)
	a.itemReloadConfig(settings)
	a.itemOpenConfigDir(settings)
	settings.AddSeparator()
	a.itemLog(settings)
	settings.AddSeparator()
	a.itemDaemon(settings)
	a.addLanguageMenu(settings, items, v)
	menu.AddSubmenu(i18n.Settings(), settings)
}

// addLanguageMenu adds the Language submenu: the system's, named with the language it is, then each language in its
// own name; the one the config sets is checked. Choosing one saves it in the config, as the web UI does.
func (a *App) addLanguageMenu(menu *systray.Menu, items *menuItems, v menuView) {
	languages := systray.NewMenu()
	system := i18n.FollowSystem() + " (" + i18n.LanguageName(i18n.SystemLanguage()) + ")"
	items.languages[""] = languages.AddCheckbox(system, v.language == "", func() { a.engine.SelectLanguageAsync("") })
	languages.AddSeparator()
	for _, code := range i18n.Languages {
		items.languages[code] = languages.AddCheckbox(i18n.LanguageName(code), v.language == code, func() {
			a.engine.SelectLanguageAsync(code)
		})
	}
	menu.AddSubmenu(i18n.Language(), languages)
}

// rebuildMenu installs a menu built anew. When the tray refuses it, the installed menu and its items stay.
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
		a.updateTooltip(a.view().tooltip)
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

// updateStatus relabels and rechecks the items of the installed menu, and updates the tooltip.
func (a *App) updateStatus() {
	v := a.view()
	a.updateTooltip(v.tooltip)
	items := v.items
	if items == nil {
		return
	}
	setLabel(items.header, v.header)
	setLabel(items.web, v.web)
	if items.web != nil {
		items.web.SetDisabled(!v.webReady)
	}
	setLabel(items.proxy, v.proxy)
	setLabel(items.tunMenu, v.tunLabel)
	setLabel(items.tproxyMenu, v.tproxyLabel)
	setLabel(items.killSwitch, v.killSwitchLabel)
	for _, rule := range v.rules {
		setLabel(items.rules[rule.name], rule.status)
		if rule.localProxy {
			setLabel(items.proxies[rule.name], rule.label)
			setLabel(items.exports[rule.name], rule.label)
		}
	}
	checkCapture(items.manual, items.proxies, v.selected)
	checkCapture(items.tunOff, items.tun, v.tun)
	checkCapture(items.tproxyOff, items.tproxy, v.tproxy)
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
