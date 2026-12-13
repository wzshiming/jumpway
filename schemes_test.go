package jumpway

import (
	"go/ast"
	"reflect"
	"slices"
	"testing"

	"github.com/wzshiming/sshproxy"
)

// newSSHServeConn builds a Server per connection from the template's exported fields: a field sshd adds must be
// copied there too, or connections lose its setting.
func TestSSHServeConnCopiesEveryExportedField(test *testing.T) {
	var exported []string
	for field := range reflect.TypeFor[sshproxy.Server]().Fields() {
		if ast.IsExported(field.Name) {
			exported = append(exported, field.Name)
		}
	}
	copied := []string{
		"Context", "ServerConfig", "Logger", "ProxyDial", "ProxyListen", "UserPermissions", "BytesPool", "Environ",
		"Dir", "HandshakeTimeout", "AcceptEnv", "GatewayPorts", "MaxConnections", "MaxChannels", "MaxForwards",
		"IdleTimeout", "KeepAliveInterval", "KeepAliveCountMax",
	}
	slices.Sort(exported)
	slices.Sort(copied)
	if !slices.Equal(exported, copied) {
		test.Fatalf("sshproxy.Server has the exported fields %q, newSSHServeConn sets %q", exported, copied)
	}
}
