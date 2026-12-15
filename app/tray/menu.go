package tray

import (
	"fmt"
	"slices"

	"github.com/gogpu/systray"
	"github.com/wzshiming/jumpway/engine"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
)

type menuItems struct {
	web         *systray.MenuItem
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

type menuSnapshot struct {
	web      string
	rules    []ruleMenuEntry
	selected string
	tun      string
	tproxy   string
	tunRules []string
	items    *menuItems
}

type ruleMenuEntry struct {
	name       string
	address    string
	label      string
	status     string
	localProxy bool
}

func menuModel(rules []engine.Rule) []ruleMenuEntry {
	entries := make([]ruleMenuEntry, 0, len(rules))
	for _, rule := range rules {
		address := rule.DisplayAddress()
		state := i18n.Stopped()
		if rule.Running {
			state = i18n.Running()
		} else if rule.Attempt > 0 {
			state = i18n.Retrying(rule.Attempt)
		}
		status := rule.Name + " \u00b7 " + address
		if rule.Target != "" {
			status += " \u2192 " + rule.Target
		}
		status += " \u00b7 " + state
		if rule.Remote {
			status += " \u00b7 " + i18n.Remote()
		}
		entries = append(entries, ruleMenuEntry{
			name:       rule.Name,
			address:    address,
			label:      rule.Name + " (" + address + ")",
			status:     status,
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
	address := state.WebAddress
	if state.LastErr != nil {
		address = state.LastErr.Error()
	} else if state.WebErr != nil {
		address = state.WebErr.Error()
	}
	mode := i18n.ManualProxy()
	if state.SystemProxyRule != "" {
		mode = i18n.SystemProxy()
	}
	var tunRules []string
	for _, rule := range state.Rules {
		if rule.TUNCapable() {
			tunRules = append(tunRules, rule.Name)
		}
	}
	return menuSnapshot{
		web:      i18n.WebUI() + " \u00b7 " + address + " \u00b7 " + mode,
		rules:    menuModel(state.Rules),
		selected: state.SystemProxyRule,
		tun:      state.TUNRule,
		tproxy:   state.TPROXYRule,
		tunRules: tunRules,
		items:    items,
	}
}

func (a *App) buildMenu() *systray.Menu {
	snapshot := a.menuSnapshot()
	menu := systray.NewMenu()
	items := &menuItems{
		web:     menu.Add(snapshot.web, nil),
		rules:   make(map[string]*systray.MenuItem),
		proxies: make(map[string]*systray.MenuItem),
		tun:     make(map[string]*systray.MenuItem),
		tproxy:  make(map[string]*systray.MenuItem),
		exports: make(map[string]*systray.MenuItem),
	}
	items.web.SetDisabled(true)
	selected := ""
	for _, rule := range snapshot.rules {
		item := menu.Add(rule.status, nil)
		item.SetDisabled(true)
		items.rules[rule.name] = item
		if rule.localProxy && rule.name == snapshot.selected {
			selected = rule.name
		}
	}
	menu.AddSeparator()
	a.itemDaemon(menu)
	if tunSupported() || tproxySupported() {
		a.itemPrivileged(menu)
	}
	menu.AddSeparator()

	proxies, exports := systray.NewMenu(), systray.NewMenu()
	items.manual = proxies.AddCheckbox(i18n.ManualProxy(), selected == "", func() {
		a.engine.SelectSystemProxy("")
	})
	for _, rule := range snapshot.rules {
		if !rule.localProxy {
			continue
		}
		items.proxies[rule.name] = proxies.AddCheckbox(rule.label, selected == rule.name, func() {
			a.engine.SelectSystemProxy(rule.name)
		})
		items.exports[rule.name] = a.addExportCommands(exports, rule)
	}
	if len(items.exports) == 0 {
		items.noLocalRule = exports.Add(i18n.NoLocalRule(), nil)
		items.noLocalRule.SetDisabled(true)
	}
	menu.AddSubmenu(i18n.SystemProxy(), proxies)

	if tunSupported() {
		items.tunOff = addCaptureMenu(menu, i18n.TUN(), snapshot.listed(snapshot.tun), snapshot.tunRules, items.tun, a.engine.SelectTUN)
	}
	if tproxySupported() {
		items.tproxyOff = addCaptureMenu(menu, i18n.TPROXY(), snapshot.listed(snapshot.tproxy), snapshot.tunRules, items.tproxy, a.engine.SelectTPROXY)
	}
	menu.AddSubmenu(i18n.ExportCommand(), exports)
	menu.AddSeparator()

	configuration := systray.NewMenu()
	a.itemEditConfig(configuration)
	a.itemReloadConfig(configuration)
	a.itemView(configuration)
	menu.AddSubmenu(i18n.Config(), configuration)
	menu.AddSeparator()
	a.itemLog(menu)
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
	items := snapshot.items
	if items == nil {
		return
	}
	if items.web != nil {
		items.web.SetLabel(snapshot.web)
	}
	selected := ""
	for _, rule := range snapshot.rules {
		if item := items.rules[rule.name]; item != nil {
			item.SetLabel(rule.status)
		}
		if !rule.localProxy {
			continue
		}
		if item := items.proxies[rule.name]; item != nil {
			item.SetLabel(rule.label)
			if snapshot.selected == rule.name {
				selected = rule.name
			}
		}
		if item := items.exports[rule.name]; item != nil {
			item.SetLabel(rule.label)
		}
	}
	for name, item := range items.proxies {
		item.SetChecked(selected == name)
	}
	if items.manual != nil {
		items.manual.SetChecked(selected == "")
	}
	checkCapture(items.tunOff, items.tun, snapshot.listed(snapshot.tun))
	checkCapture(items.tproxyOff, items.tproxy, snapshot.listed(snapshot.tproxy))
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
// it returns the Off item.
func addCaptureMenu(menu *systray.Menu, label, selected string, rules []string, items map[string]*systray.MenuItem, choose func(string)) *systray.MenuItem {
	sub := systray.NewMenu()
	off := sub.AddCheckbox(i18n.TUNOff(), selected == "", func() { choose("") })
	for _, name := range rules {
		items[name] = sub.AddCheckbox(name, selected == name, func() { choose(name) })
	}
	menu.AddSubmenu(label, sub)
	return off
}

// checkCapture checks the item of the selected rule of a capture entry, Off when none.
func checkCapture(off *systray.MenuItem, items map[string]*systray.MenuItem, selected string) {
	for name, item := range items {
		item.SetChecked(selected == name)
	}
	if off != nil {
		off.SetChecked(selected == "")
	}
}
