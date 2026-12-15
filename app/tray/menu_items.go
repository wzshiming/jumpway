package tray

import (
	"context"
	"sync"

	"github.com/gogpu/systray"
	"github.com/pkg/browser"
	"github.com/wzshiming/jumpway/daemon"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/privileged"
)

func (a *App) itemDaemon(menu *systray.Menu) {
	var item *systray.MenuItem
	item = menu.AddCheckbox(i18n.Daemon(), daemon.IsInstalled(), func() {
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
	menu.Add(i18n.ReloadConfig(), a.engine.ReloadAsync)
}

func (a *App) itemView(menu *systray.Menu) {
	menu.Add(i18n.WebUI(), func() {
		a.do(func() {
			err := browser.OpenURL(a.engine.WebURL())
			if err != nil {
				log.Error(err, i18n.WebUI())
			}
		})
	})
}

func (a *App) itemLog(menu *systray.Menu) {
	menu.Add(i18n.Log(), func() {
		a.do(func() {
			err := browser.OpenFile(a.logPath)
			if err != nil {
				log.Error(err, i18n.Log())
			}
		})
	})
}

func (a *App) itemAbout(menu *systray.Menu) {
	menu.Add(i18n.About(), func() {
		a.do(func() {
			err := browser.OpenURL("https://github.com/wzshiming/jumpway")
			if err != nil {
				log.Error(err, i18n.About())
			}
		})
	})
}

func (a *App) itemQuit(menu *systray.Menu) {
	menu.Add(i18n.Quit(), a.Quit)
}
