package main

import (
	"os"
	_ "time/tzdata"

	// Every network and layer permuteproxy bundles, so a way hop may be any permuteproxy URI:
	// stacked layers such as socks5+tls or http+zstd+quic, unix sockets, cmd:, nc: and exec:.
	_ "github.com/wzshiming/permuteproxy/protocols/all"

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
	launcher := privileged.Launcher(func() bool {
		conf, err := store.Load()
		return err == nil && conf.KeepPrivilegedService()
	})
	if headlessMode(store, daemon.NoDesktop()) {
		// The runtime and its web UI without a tray, until the OS service stops or a signal.
		server := headless.New(store, launcher)
		if err := daemon.Run(server.Start, server.Stop); err != nil {
			log.Error(err, "Run headless")
			os.Exit(1)
		}
		return
	}
	a := tray.NewApp(store, launcher)
	if err := a.Run(); err != nil {
		os.Exit(1)
	}
}

// headlessMode tells whether JumpWay runs without a tray, as the config's tray chooses. A config that cannot be read
// runs the tray, which reports it; a system service with no desktop to show the tray on runs headless whatever the
// config chooses.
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
