package jumpway

import (
	"go/ast"
	"reflect"
	"slices"
	"testing"

	"github.com/wzshiming/socks4"
	"github.com/wzshiming/socks5"
	"github.com/wzshiming/sshproxy"
)

// The SOCKS and SSH listeners build a Server per connection from the template's exported fields, since the servers
// hold state (a lock, their connections) that must not be copied: a field a new release adds must be copied there
// too, or connections lose its setting.
func TestServeConnsCopyEveryExportedField(test *testing.T) {
	for _, testCase := range []struct {
		name   string
		server reflect.Type
		copied []string
	}{
		{
			name:   "newSSHServeConn",
			server: reflect.TypeFor[sshproxy.Server](),
			copied: []string{
				"Context", "ServerConfig", "Logger", "ProxyDial", "ProxyListen", "UserPermissions", "BytesPool",
				"Environ", "Dir", "HandshakeTimeout", "AcceptEnv", "GatewayPorts", "MaxConnections", "MaxChannels",
				"MaxForwards", "IdleTimeout", "KeepAliveInterval", "KeepAliveCountMax",
			},
		},
		{
			name:   "newSOCKS5ServeConn",
			server: reflect.TypeFor[socks5.Server](),
			copied: []string{
				"Context", "Authentication", "ProxyDial", "ProxyListen", "ProxyListenPacket",
				"ProxyOutgoingListenPacket", "PacketForwardAddress", "ProxyListenBind", "ListenBindReuseTimeout",
				"ListenBindAcceptTimeout", "HandshakeTimeout", "Logger", "BytesPool",
			},
		},
		{
			name:   "newSOCKS4ServeConn",
			server: reflect.TypeFor[socks4.Server](),
			copied: []string{
				"Context", "Authentication", "ProxyDial", "ProxyListenBind", "ListenBindReuseTimeout",
				"ListenBindAcceptTimeout", "HandshakeTimeout", "Logger", "BytesPool",
			},
		},
	} {
		var exported []string
		for field := range testCase.server.Fields() {
			if ast.IsExported(field.Name) {
				exported = append(exported, field.Name)
			}
		}
		slices.Sort(exported)
		copied := slices.Sorted(slices.Values(testCase.copied))
		if !slices.Equal(exported, copied) {
			test.Errorf("%s has the exported fields %q, %s sets %q", testCase.server, exported, testCase.name, copied)
		}
	}
}
