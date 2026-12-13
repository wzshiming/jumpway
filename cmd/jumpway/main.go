package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata"

	_ "github.com/wzshiming/permuteproxy/protocols/command"
	_ "github.com/wzshiming/permuteproxy/protocols/httpproxy"
	_ "github.com/wzshiming/permuteproxy/protocols/local"
	_ "github.com/wzshiming/permuteproxy/protocols/netcat"
	_ "github.com/wzshiming/permuteproxy/protocols/shadowsocks"
	_ "github.com/wzshiming/permuteproxy/protocols/snappy"
	_ "github.com/wzshiming/permuteproxy/protocols/socks4"
	_ "github.com/wzshiming/permuteproxy/protocols/socks5"
	_ "github.com/wzshiming/permuteproxy/protocols/sshproxy"
	_ "github.com/wzshiming/permuteproxy/protocols/tls"

	"github.com/wzshiming/jumpway/app/tray"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/daemon"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/tunproxy"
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
		code := tproxyelevated.Helper(ctx, os.Args[2:], tunproxy.RunTProxy)
		stop()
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
	a := tray.NewApp(config.NewStore(dir))
	a.Run()
}
