package main

import (
	"os"
	_ "time/tzdata"

	// Every network and layer permuteproxy bundles, so a way hop may be any permuteproxy URI:
	// stacked layers such as socks5+tls or http+zstd+quic, unix sockets, cmd:, nc: and exec:.
	_ "github.com/wzshiming/permuteproxy/protocols/all"

	"github.com/wzshiming/jumpway/app/bored"
	"github.com/wzshiming/jumpway/app/headless"
	"github.com/wzshiming/jumpway/app/supervisor"
	"github.com/wzshiming/jumpway/app/tray"
	"github.com/wzshiming/jumpway/daemon"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/privileged"
	"github.com/wzshiming/jumpway/settings"
)

func main() {
	if code, ok := privileged.Dispatch(os.Args[1:], supervisor.Serve); ok {
		os.Exit(code)
	}
	// The process that carries the traffic, which the app has started.
	if len(os.Args) > 1 && os.Args[1] == privileged.RuntimeCommand {
		os.Exit(supervisor.Main(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == bored.Command {
		os.Exit(bored.Main(os.Args[2:]))
	}
	log.Info(i18n.Args(), "list", os.Args)
	if len(os.Args) == 2 {
		daemon.Exec(os.Args[1])
		if os.Args[1] == "stop" || os.Args[1] == "remove" {
			stopRuntime()
		}
		return
	}

	dir, err := settings.DefaultDir()
	if err != nil {
		log.Error(err, "Get User Home Directory")
		os.Exit(2)
	}
	store := settings.NewStore(dir)
	// An OS service installed by an earlier JumpWay gets the restart behaviour of this one.
	daemon.Refresh()
	run := runTray
	if headlessMode(store, daemon.NoDesktop()) {
		run = runHeadless
	}
	if err := run(store); err != nil {
		os.Exit(1)
	}
}

// stopRuntime stops the runtime that JumpWay left running when it quit.
func stopRuntime() {
	dir, err := settings.DefaultDir()
	if err != nil {
		log.Warn("Stop the runtime", "err", err)
		return
	}
	found, err := supervisor.StopRunning(dir)
	switch {
	case err != nil:
		log.Warn("Stop the runtime", "err", err)
	case found:
		log.Info("Stop the runtime", "status", "stopped")
	}
}

// runHeadless runs the runtime and its web UI without a tray, until the OS service stops or a signal.
func runHeadless(store *settings.Store) error {
	server := headless.New(store)
	if err := daemon.Run(server.Start, server.Stop); err != nil {
		log.Error(err, "Run headless")
		return err
	}
	return nil
}

// runTray shows the tray until Quit. Run logs why it failed.
func runTray(store *settings.Store) error {
	return tray.NewApp(store).Run()
}

// headlessMode tells whether JumpWay runs without a tray, as the config's tray chooses. A config that cannot be read
// runs the tray, which reports it; a system service with no desktop to show the tray on runs headless whatever the
// config chooses.
//
// To read the config's choice, it writes the default config first when there is none, as the tray and the headless
// server would on start.
func headlessMode(store *settings.Store, noDesktop bool) bool {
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
