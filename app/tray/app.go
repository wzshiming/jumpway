// Package tray is the system tray of JumpWay: its menu, notifications and clipboard drive the runtime of package engine.
package tray

import (
	"path/filepath"
	"sync"
	"syscall"

	"github.com/gogpu/systray"
	"github.com/wzshiming/elevate"
	"github.com/wzshiming/notify"
	"github.com/wzshiming/systheme"

	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/app/boot"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/daemon"
	"github.com/wzshiming/jumpway/engine"
	"github.com/wzshiming/jumpway/icon"
	"github.com/wzshiming/jumpway/log"
)

// App is the tray: its menu shows the engine's snapshot and drives the engine.
type App struct {
	engine *engine.Engine
	tray   *systray.SystemTray
	store  *config.Store
	// snapshot is the state the menu shows, the engine's.
	snapshot func() engine.Snapshot

	mu        sync.Mutex
	menuItems *menuItems
	// tooltip is the text the tray icon shows on hover.
	tooltip string
}

var _ engine.Observer = (*App)(nil)

// NewApp returns the tray of the config in store, which starts the TUN and TPROXY helpers with launcher, see
// engine.Options.
func NewApp(store *config.Store, launcher elevate.Launcher) *App {
	e := engine.New(store, engine.Options{Launcher: launcher, Startup: daemon.Startup{}})
	a := &App{engine: e, store: store, snapshot: e.Snapshot}
	e.SetObserver(a)
	notify.On(syscall.SIGINT, a.Quit)
	notify.On(syscall.SIGTERM, func() { a.do(a.Quit) })
	return a
}

// Run shows the tray until Quit. It returns an error when JumpWay could not run, so that it exits with a failure,
// which the OS service restarts it after, and not with the success of a Quit.
func (a *App) Run() error {
	_, stopWatchdog, err := boot.Start(a.store, a.engine, filepath.Join(a.store.Dir(), "logs"))
	if err != nil {
		return err
	}
	a.tray = systray.New()
	a.onReady()
	err = a.tray.Run()
	stopWatchdog()
	if err != nil {
		log.Error(err, "Unable to run systray")
	}
	a.engine.Stop()
	if err == nil {
		boot.End(a.store.Dir())
	}
	return err
}

// themeIcon is the tray icon for the system theme: black on a light one, white on a dark one, gray when unknown.
func themeIcon() []byte {
	switch theme, _ := systheme.GetTheme(); theme {
	case systheme.Dark:
		return icon.White
	case systheme.Unknown:
		return icon.Gray
	default:
		return icon.Black
	}
}

func (a *App) onReady() {
	ico := themeIcon()
	menu := a.buildMenu()
	tooltip := a.view().tooltip
	a.mu.Lock()
	a.tooltip = tooltip
	a.mu.Unlock()
	a.tray.
		SetAppName(jumpway.AppName).
		SetIcon(ico).
		SetTemplateIcon(ico).
		SetTooltip(tooltip).
		SetMenu(menu).
		OnClick(a.openWebUI).
		Show()
	a.engine.StartAfterFailures(a.store.Dir())
}

// do runs fn on the engine's actions worker so menu callbacks neither block the UI
// thread nor overlap with each other or with the engine's own changes.
func (a *App) do(fn func()) {
	a.engine.Do(fn)
}

// Rebuild rebuilds the menu after a reload.
func (a *App) Rebuild() error { return a.rebuildMenu() }

// Update relabels the menu after a status change.
func (a *App) Update() { a.updateStatus() }

// Quit stops the engine and removes the tray.
func (a *App) Quit() {
	a.engine.Stop()
	if a.tray != nil {
		a.tray.Remove()
	}
}
