package tray

import (
	"errors"

	"github.com/gogpu/systray"
	"github.com/pkg/browser"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
)

// aboutURL is the page the About entry opens.
const aboutURL = "https://github.com/wzshiming/jumpway"

// openURL and openFile open a page in the browser and a file or folder with its application.
var (
	openURL  = browser.OpenURL
	openFile = browser.OpenFile
)

// action runs fn on the actions worker, like do, and logs its error under label.
func (a *App) action(label string, fn func() error) {
	a.do(func() {
		if err := fn(); err != nil {
			log.Error(err, label)
		}
	})
}

// openWebUI opens the Web UI, from its menu entry and from a left click on the icon.
func (a *App) openWebUI() {
	a.action(i18n.WebUI(), func() error {
		url := a.control.WebURL()
		if url == "" {
			return errors.New("the Web UI is not listening")
		}
		return openURL(url)
	})
}

// copyAddress copies the address of the named rule to the clipboard. The Rules submenu lists every rule, so this
// does not use Snapshot.LocalProxyAddress, which knows only the local HTTP proxies.
func (a *App) copyAddress(name string) {
	for _, rule := range a.snapshot().Rules {
		if rule.Name != name {
			continue
		}
		if err := writeClipboard(rule.DisplayAddress()); err != nil {
			log.Error(err, i18n.WriteClipboard())
		}
		return
	}
}

// itemStartup adds the Launch at Startup checkbox, where JumpWay can launch at startup: it installs or removes the OS
// service, as the web UI does.
func (a *App) itemStartup(menu *systray.Menu, items *menuItems, v menuView) {
	if !v.startup.Supported {
		return
	}
	items.startup = menu.AddCheckbox(i18n.LaunchAtStartup(), v.startup.Enabled, func() {
		a.control.SetStartupAsync(!a.snapshot().Startup.Enabled)
	})
}

func (a *App) itemEditConfig(menu *systray.Menu) {
	menu.Add(i18n.EditConfig(), func() { a.action(i18n.EditConfig(), a.store.Edit) })
}

func (a *App) itemReloadConfig(menu *systray.Menu) {
	menu.Add(i18n.ReloadConfig(), func() { a.control.ReloadAsync() })
}

func (a *App) itemOpenConfigDir(menu *systray.Menu) {
	menu.Add(i18n.OpenConfigFolder(), func() {
		a.action(i18n.OpenConfigFolder(), func() error { return openFile(a.store.Dir()) })
	})
}

func (a *App) itemLog(menu *systray.Menu) {
	menu.Add(i18n.OpenLog(), func() {
		a.action(i18n.OpenLog(), func() error { return openFile(log.Path()) })
	})
}

func (a *App) itemAbout(menu *systray.Menu) {
	menu.Add(i18n.About(), func() {
		a.action(i18n.About(), func() error { return openURL(aboutURL) })
	})
}

func (a *App) itemQuit(menu *systray.Menu) {
	menu.Add(i18n.StopAndQuit(), a.StopAndQuit)
	menu.Add(i18n.Quit(), a.Quit)
}
