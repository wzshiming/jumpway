package tray

import (
	"errors"

	"github.com/atotto/clipboard"
	"github.com/gogpu/systray"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/settings"
)

var writeClipboard = clipboard.WriteAll

// addExportCommands adds a submenu of the export commands of a local proxy rule.
func (a *App) addExportCommands(menu *systray.Menu, rule ruleEntry) *systray.MenuItem {
	sub := systray.NewMenu()
	a.addExportKinds(sub, rule.name)
	return menu.AddSubmenu(rule.label, sub)
}

// addExportKinds adds an item per command of Copy Proxy Command for the named rule, each copying it to the clipboard;
// the config's system_proxy.copy_commands tells them.
func (a *App) addExportKinds(menu *systray.Menu, name string) {
	for _, command := range a.snapshot().SystemProxy.CopyCommandsOrDefault() {
		menu.Add(command.Name, func() { a.do(func() { a.exportCommand(command, name) }) })
	}
}

func (a *App) exportCommand(command settings.CopyCommand, name string) {
	snapshot := a.snapshot()
	address := snapshot.LocalProxyAddress(name)
	if address == "" {
		log.Error(errors.New(i18n.NoLocalRule()), i18n.CopyProxyCommand())
		return
	}
	err := writeClipboard(command.Expand(settings.CopyValues{
		Address: address, NoProxy: snapshot.NoProxy, PAC: snapshot.SystemProxy.PAC,
	}))
	if err != nil {
		log.Error(err, i18n.WriteClipboard())
	}
}
