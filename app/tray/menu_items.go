package tray

import (
	"context"
	"errors"
	"sync"

	"github.com/gogpu/systray"
	"github.com/pkg/browser"
	"github.com/wzshiming/jumpway/daemon"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/privileged"
)

// openURL and openFile open a page in the browser and a file or folder with its application.
var (
	openURL  = browser.OpenURL
	openFile = browser.OpenFile
)

// openWebUI opens the Web UI, from its menu entry and from a left click on the icon.
func (a *App) openWebUI() {
	a.do(func() {
		url := a.engine.WebURL()
		if url == "" {
			log.Error(errors.New("the Web UI is not listening"), i18n.WebUI())
			return
		}
		if err := openURL(url); err != nil {
			log.Error(err, i18n.WebUI())
		}
	})
}

// copyAddress copies the address of the named rule to the clipboard.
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

func (a *App) itemDaemon(menu *systray.Menu) {
	var item *systray.MenuItem
	item = menu.AddCheckbox(i18n.LaunchAtStartup(), daemon.IsInstalled(), func() {
		a.do(func() {
			if daemon.IsInstalled() {
				daemon.Remove()
			} else {
				daemon.Install()
			}
			item.SetChecked(daemon.IsInstalled())
		})
	})
}

// privilegedBusy is held while the privileged service is being installed or removed, which waits for the administrator
// prompt: a second click meanwhile does nothing.
var privilegedBusy sync.Mutex

// itemPrivileged toggles the privileged service, which keeps the administrator authorization of the TUN and TPROXY
// entries across restarts. It runs aside from the engine's actions, which the prompt would otherwise hold up.
func (a *App) itemPrivileged(menu *systray.Menu) {
	var item *systray.MenuItem
	item = menu.AddCheckbox(i18n.KeepAuthorization(), privileged.IsInstalled(), func() {
		if !privilegedBusy.TryLock() {
			return
		}
		go func() {
			defer privilegedBusy.Unlock()
			var err error
			if privileged.IsInstalled() {
				err = privileged.Remove(context.Background())
			} else {
				err = privileged.Install(context.Background())
			}
			if err != nil {
				log.Error(err, i18n.KeepAuthorization())
			}
			item.SetChecked(privileged.IsInstalled())
		}()
	})
}

func (a *App) itemEditConfig(menu *systray.Menu) {
	menu.Add(i18n.EditConfig(), func() {
		a.do(func() {
			err := a.store.Edit()
			if err != nil {
				log.Error(err, i18n.EditConfig())
			}
		})
	})
}

func (a *App) itemReloadConfig(menu *systray.Menu) {
	menu.Add(i18n.ReloadConfig(), func() { a.engine.ReloadAsync() })
}

func (a *App) itemOpenConfigDir(menu *systray.Menu) {
	menu.Add(i18n.OpenConfigFolder(), func() {
		a.do(func() {
			if err := openFile(a.store.Dir()); err != nil {
				log.Error(err, i18n.OpenConfigFolder())
			}
		})
	})
}

func (a *App) itemLog(menu *systray.Menu) {
	menu.Add(i18n.OpenLog(), func() {
		a.do(func() {
			if err := openFile(a.logPath); err != nil {
				log.Error(err, i18n.OpenLog())
			}
		})
	})
}

func (a *App) itemAbout(menu *systray.Menu) {
	menu.Add(i18n.About(), func() {
		a.do(func() {
			if err := openURL("https://github.com/wzshiming/jumpway"); err != nil {
				log.Error(err, i18n.About())
			}
		})
	})
}

func (a *App) itemQuit(menu *systray.Menu) {
	menu.Add(i18n.Quit(), func() { a.Quit() })
}
