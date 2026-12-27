// Package tray is the system tray of JumpWay: its menu, notifications and clipboard drive the controller of package control.
package tray

import (
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/gogpu/systray"
	"github.com/wzshiming/notify"
	"github.com/wzshiming/systheme"

	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/app/boot"
	"github.com/wzshiming/jumpway/app/control"
	"github.com/wzshiming/jumpway/daemon"
	"github.com/wzshiming/jumpway/icon"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/settings"
)

// App is the tray: its menu shows the controller's snapshot and drives the controller.
type App struct {
	control *control.Controller
	tray    *systray.SystemTray
	store   *settings.Store
	// snapshot is the state the menu shows, the controller's.
	snapshot func() control.Snapshot

	mu        sync.Mutex
	menuItems *menuItems
	// tooltip is the text the tray icon shows on hover.
	tooltip string
}

var _ control.Observer = (*App)(nil)

// NewApp returns the tray of the config in store.
func NewApp(store *settings.Store) *App {
	c := control.New(store, control.Options{Startup: daemon.Startup{}})
	a := &App{control: c, store: store, snapshot: c.Snapshot}
	c.SetObserver(a)
	notify.On(syscall.SIGINT, a.Quit)
	notify.On(syscall.SIGTERM, func() { a.do(a.Quit) })
	return a
}

// Run shows the tray until Quit. It returns an error when JumpWay could not run, so that it exits with a failure,
// which the OS service restarts it after, and not with the success of a Quit.
func (a *App) Run() error {
	_, stopWatchdog, err := boot.Start(a.store, a.control, filepath.Join(a.store.Dir(), "logs"))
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
	// After Leave, as by Quit, it does nothing.
	a.control.Stop()
	exited := make(chan struct{})
	go func() {
		a.control.Wait()
		close(exited)
	}()
	select {
	case <-exited:
	case <-time.After(stopTimeout):
		log.Warn("Quit without waiting for the runtime any longer", "waited", stopTimeout)
	}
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
	a.control.StartAfterFailures(a.store.Dir())
}

// do runs fn on the controller's actions worker so menu callbacks neither block the UI
// thread nor overlap with each other or with the controller's own changes.
func (a *App) do(fn func()) {
	a.control.Do(fn)
}

// Rebuild rebuilds the menu after a reload.
func (a *App) Rebuild() error { return a.rebuildMenu() }

// Update relabels the menu after a status change.
func (a *App) Update() { a.updateStatus() }

// stopTimeout is how long Run waits for the runtime to stop.
const stopTimeout = 20 * time.Second

// Quit removes the tray and leaves the runtime running, with the rules, the transparent proxy and the system proxy as
// they are, for the next run to take up.
func (a *App) Quit() {
	a.control.Leave()
	a.remove()
}

// StopAndQuit stops the runtime, turns the system proxy off and removes the tray.
func (a *App) StopAndQuit() {
	a.control.Stop()
	a.remove()
}

func (a *App) remove() {
	if a.tray != nil {
		a.tray.Remove()
	}
}
