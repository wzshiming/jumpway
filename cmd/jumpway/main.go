package main

import (
	"os"
	"runtime/debug"
	_ "time/tzdata"

	// Every network and layer permuteproxy bundles, so a way hop may be any permuteproxy URI:
	// stacked layers such as socks5+tls or http+zstd+quic, unix sockets, cmd:, nc: and exec:.
	_ "github.com/wzshiming/permuteproxy/protocols/all"

	"github.com/wzshiming/elevate"

	"github.com/wzshiming/jumpway/app/headless"
	"github.com/wzshiming/jumpway/app/tray"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/daemon"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/privileged"
)

func main() {
	// What runs with administrator privileges, the helpers of the TUN and TPROXY entries and what starts them.
	if code, ok := privileged.Dispatch(os.Args[1:]); ok {
		os.Exit(code)
	}
	if os.Getenv("GOGC") == "" {
		// Twice as eager as Go's default: what a burst of traffic left in the heap otherwise lets it grow to twice that before
		// it is collected. It saves about a fifth of the peak memory of a UDP flood after bulk transfers, for no more
		// processor time than the measurements vary by.
		debug.SetGCPercent(50)
	}
	log.Info(i18n.Args(), "list", os.Args)
	if len(os.Args) == 2 {
		daemon.Exec(os.Args[1])
		return
	}

	dir, err := config.DefaultDir()
	if err != nil {
		log.Error(err, "Get User Home Directory")
		os.Exit(2)
	}
	store := config.NewStore(dir)
	// An OS service installed by an earlier JumpWay gets the restart behaviour of this one.
	daemon.Refresh()
	launcher := newLauncher(store)
	run := runTray
	if headlessMode(store, daemon.NoDesktop()) {
		run = runHeadless
	}
	if err := run(store, launcher); err != nil {
		os.Exit(1)
	}
}

// newLauncher starts the TUN and TPROXY helpers with administrator privileges, keeping the privileged service while
// the config in store asks to.
func newLauncher(store *config.Store) elevate.Launcher {
	return privileged.Launcher(func() bool {
		conf, err := store.Load()
		return err == nil && conf.KeepPrivilegedService()
	})
}

// runHeadless runs the runtime and its web UI without a tray, until the OS service stops or a signal.
func runHeadless(store *config.Store, launcher elevate.Launcher) error {
	server := headless.New(store, launcher)
	if err := daemon.Run(server.Start, server.Stop); err != nil {
		log.Error(err, "Run headless")
		return err
	}
	return nil
}

// runTray shows the tray until Quit. Run logs why it failed.
func runTray(store *config.Store, launcher elevate.Launcher) error {
	return tray.NewApp(store, launcher).Run()
}

// headlessMode tells whether JumpWay runs without a tray, as the config's tray chooses. A config that cannot be read
// runs the tray, which reports it; a system service with no desktop to show the tray on runs headless whatever the
// config chooses.
//
// To read the config's choice, it writes the default config first when there is none, as the tray and the headless
// server would on start.
func headlessMode(store *config.Store, noDesktop bool) bool {
	if noDesktop {
		log.Info("Run headless", "reason", "no desktop")
		return true
	}
	if err := store.Init(); err != nil {
		return false
	}
	conf, err := store.Load()
	if err != nil {
		return false
	}
	return !conf.ShowTray()
}
