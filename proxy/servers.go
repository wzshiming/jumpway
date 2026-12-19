package proxy

import (
	"context"
	"net"
	"slices"

	"github.com/wzshiming/anyproxy"
	shadowsocksadapter "github.com/wzshiming/anyproxy/proxies/shadowsocks"
	socks4adapter "github.com/wzshiming/anyproxy/proxies/socks4"
	socks5adapter "github.com/wzshiming/anyproxy/proxies/socks5"
	sshproxyadapter "github.com/wzshiming/anyproxy/proxies/sshproxy"
	"github.com/wzshiming/bridge"
	"github.com/wzshiming/cmux/pattern"
	"github.com/wzshiming/httpproxy"
	"github.com/wzshiming/shadowsocks"
	"github.com/wzshiming/socks4"
	"github.com/wzshiming/socks5"
	"github.com/wzshiming/sshproxy"
)

// init replaces anyproxy's own server for each of these schemes, process-wide, so that every anyproxy listener in
// the program serves each connection with a context carrying its client's address, see clientContext; statistics
// are attributed to each client instead of anyproxy's shared server context.
func init() {
	anyproxy.Register("http", newHTTPServeConn)
	anyproxy.Register("socks5", newSOCKS5ServeConn)
	anyproxy.Register("socks4", newSOCKS4ServeConn)
	anyproxy.Register("ssh", newSSHServeConn)
	anyproxy.Register("ss", newShadowsocksServeConn)
}

type serveConnFunc func(net.Conn)

func (serve serveConnFunc) ServeConn(conn net.Conn) {
	serve(conn)
}

var httpPatterns = append(pattern.Pattern[pattern.HTTP], pattern.Pattern[pattern.HTTP2]...)

func newHTTPServeConn(ctx context.Context, scheme, address string, conf *anyproxy.Config) (anyproxy.ServeConn, []string, error) {
	server, err := httpproxy.NewSimpleServer(scheme + "://" + address)
	if err != nil {
		return nil, nil, err
	}
	if conf.Users != nil {
		auth := map[string]string{}
		for _, user := range conf.Users {
			password, _ := user.Password()
			auth[user.Username()] = password
		}
		server.Authentication = httpproxy.BasicAuthFunc(func(username, password string) bool {
			expected, ok := auth[username]
			return ok && expected == password
		})
	}
	server.Logger = conf.Logger
	if conf.Dialer != nil {
		server.ProxyDial = conf.Dialer.DialContext
	}
	server.BytesPool = conf.BytesPool
	return serveConnFunc(func(conn net.Conn) {
		// httpproxy serves each connection itself now; a copy per connection carries the client's address.
		server := server.Server
		server.Context = clientContext(ctx, conn)
		server.ServeConn(conn)
	}), httpPatterns, nil
}

func newSOCKS5ServeConn(ctx context.Context, scheme, address string, conf *anyproxy.Config) (anyproxy.ServeConn, []string, error) {
	host, patterns, err := socks5adapter.NewServeConn(ctx, scheme, address, conf)
	if err != nil {
		return nil, nil, err
	}
	template := host.(*socks5.SimpleServer)
	listenPacket, _ := conf.Dialer.(bridge.ListenPacketConfig)
	return serveConnFunc(func(conn net.Conn) {
		// SOCKS servers embed a mutex, so the template is never copied whole.
		server := socks5.Server{
			Context:                   clientContext(ctx, conn),
			Authentication:            template.Authentication,
			ProxyDial:                 template.ProxyDial,
			ProxyListen:               template.ProxyListen,
			ProxyListenPacket:         template.ProxyListenPacket,
			ProxyOutgoingListenPacket: template.ProxyOutgoingListenPacket,
			PacketForwardAddress:      template.PacketForwardAddress,
			ProxyListenBind:           template.ProxyListenBind,
			ListenBindReuseTimeout:    template.ListenBindReuseTimeout,
			ListenBindAcceptTimeout:   template.ListenBindAcceptTimeout,
			HandshakeTimeout:          template.HandshakeTimeout,
			Logger:                    template.Logger,
			BytesPool:                 template.BytesPool,
		}
		if listenPacket != nil {
			var target net.PacketConn
			defer func() {
				if target != nil {
					target.Close()
				}
			}()
			// The target socket opens before the relay so a refusal is answered with a failure reply.
			server.ProxyListenPacket = func(ctx context.Context, network, address string) (net.PacketConn, error) {
				var err error
				target, err = listenPacket.ListenPacket(ctx, "udp", ":0")
				if err != nil {
					return nil, err
				}
				return (&net.ListenConfig{}).ListenPacket(ctx, network, address)
			}
			server.ProxyOutgoingListenPacket = func(context.Context, string, string) (net.PacketConn, error) {
				return target, nil
			}
		}
		server.ServeConn(conn)
	}), patterns, nil
}

func newSOCKS4ServeConn(ctx context.Context, scheme, address string, conf *anyproxy.Config) (anyproxy.ServeConn, []string, error) {
	host, patterns, err := socks4adapter.NewServeConn(ctx, scheme, address, conf)
	if err != nil {
		return nil, nil, err
	}
	template := host.(*socks4.SimpleServer)
	return serveConnFunc(func(conn net.Conn) {
		server := socks4.Server{
			Context:                 clientContext(ctx, conn),
			Authentication:          template.Authentication,
			ProxyDial:               template.ProxyDial,
			ProxyListenBind:         template.ProxyListenBind,
			ListenBindReuseTimeout:  template.ListenBindReuseTimeout,
			ListenBindAcceptTimeout: template.ListenBindAcceptTimeout,
			HandshakeTimeout:        template.HandshakeTimeout,
			Logger:                  template.Logger,
			BytesPool:               template.BytesPool,
		}
		server.ServeConn(conn)
	}), patterns, nil
}

func newSSHServeConn(ctx context.Context, scheme, address string, conf *anyproxy.Config) (anyproxy.ServeConn, []string, error) {
	if !hasHostKey(conf.RawQueries) {
		// Without a host key of its own sshproxy would make an RSA key per listener, slow to make and new to the
		// clients at every start; the key of the config directory, or of the process, is given in its place.
		query, err := sshHostKey()
		if err != nil {
			return nil, nil, err
		}
		withKey := *conf
		withKey.RawQueries = append(slices.Clip(conf.RawQueries), query)
		conf = &withKey
	}
	host, patterns, err := sshproxyadapter.NewServeConn(ctx, scheme, address, conf)
	if err != nil {
		return nil, nil, err
	}
	template := &host.(*sshproxy.SimpleServer).Server
	return serveConnFunc(func(conn net.Conn) {
		// A Server of its own per connection, for the client's address in its Context; the template's state,
		// a lock and the connections it serves, is not copied.
		server := sshproxy.Server{
			Context:           clientContext(ctx, conn),
			ServerConfig:      template.ServerConfig,
			Logger:            template.Logger,
			ProxyDial:         template.ProxyDial,
			ProxyListen:       template.ProxyListen,
			UserPermissions:   template.UserPermissions,
			BytesPool:         template.BytesPool,
			Environ:           template.Environ,
			Dir:               template.Dir,
			HandshakeTimeout:  template.HandshakeTimeout,
			AcceptEnv:         template.AcceptEnv,
			GatewayPorts:      template.GatewayPorts,
			MaxConnections:    template.MaxConnections,
			MaxChannels:       template.MaxChannels,
			MaxForwards:       template.MaxForwards,
			IdleTimeout:       template.IdleTimeout,
			KeepAliveInterval: template.KeepAliveInterval,
			KeepAliveCountMax: template.KeepAliveCountMax,
		}
		server.ServeConn(conn)
	}), patterns, nil
}

func newShadowsocksServeConn(ctx context.Context, scheme, address string, conf *anyproxy.Config) (anyproxy.ServeConn, []string, error) {
	host, patterns, err := shadowsocksadapter.NewServeConn(ctx, scheme, address, conf)
	if err != nil {
		return nil, nil, err
	}
	template := host.(*shadowsocks.SimpleServer)
	return serveConnFunc(func(conn net.Conn) {
		server := template.Server
		server.Context = clientContext(ctx, conn)
		server.ServeConn(conn)
	}), patterns, nil
}
