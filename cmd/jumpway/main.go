package main

import (
	"os"
	_ "time/tzdata"

	// Every network and layer permuteproxy bundles, so a way hop may be any permuteproxy URI:
	// stacked layers such as socks5+tls or http+zstd+quic, unix sockets, cmd:, nc: and exec:.
	_ "github.com/wzshiming/permuteproxy/protocols/all"

	"github.com/wzshiming/jumpway/app/tray"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/daemon"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/tun/elevated"
)

func main() {
	if len(os.Args) >= 2 && os.Args[1] == elevated.Command {
		os.Exit(elevated.Helper(os.Args[2:]))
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
	a := tray.NewApp(config.NewStore(dir))
	a.Run()
}
