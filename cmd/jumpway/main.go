package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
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
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
	"github.com/wzshiming/tun/elevated"
)

func main() {
	if len(os.Args) >= 2 && os.Args[1] == elevated.Command {
		os.Exit(elevated.Helper(os.Args[2:]))
	}
	if len(os.Args) >= 2 && os.Args[1] == tproxyelevated.Command {
		// The TPROXY capture with administrator privileges; a signal stops it as its parent closing does, removing its rules.
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
		code := tproxyelevated.Helper(ctx, os.Args[2:], tproxyelevated.RunRelay)
		stop()
		os.Exit(code)
	}
	if len(os.Args) >= 2 && os.Args[1] == privileged.Command {
		// Install, remove or run the service that keeps the administrator authorization of the helpers above.
		os.Exit(privileged.Main(os.Args[2:]))
	}
	log.Info(i18n.Args(), "list", os.Args)
	if len(os.Args) == 2 {
		daemon.Exec(os.Args[1])
		return
	}

	// The helpers above start through the privileged service when it is installed, without a prompt.
	privileged.Enable()

	dir, err := config.DefaultDir()
	if err != nil {
		log.Error(err, "Get User Home Directory")
		os.Exit(2)
	}
	store := config.NewStore(dir)
	if headlessMode(store, daemon.NoDesktop()) {
		// The runtime and its web UI without a tray, until the OS service stops or a signal.
		server := headless.New(store)
		if err := daemon.Run(server.Start, server.Stop); err != nil {
			log.Error(err, "Run headless")
			os.Exit(1)
		}
		return
	}
	a := tray.NewApp(store)
	a.Run()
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
