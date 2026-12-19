package proxy

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/wzshiming/bridge/chain"
)

// This benchmark uses only the exported API, so that CI runs it on the base of a pull request as well, to compare.

// errBenchListenerClosed is what benchListener's Accept returns, which ends RunProxy as soon as it has started.
var errBenchListenerClosed = errors.New("bench listener closed")

// benchListener accepts nothing: RunProxy builds its servers, then returns at the first Accept.
type benchListener struct{}

func (benchListener) Accept() (net.Conn, error) { return nil, errBenchListenerClosed }
func (benchListener) Close() error              { return nil }
func (benchListener) Addr() net.Addr            { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1080} }

// BenchmarkRunProxyStart is the start of a listener of a rule with the default protocols, http, socks5, socks4 and
// ssh, up to its first Accept: the time a rule takes from starting to listen to serving its first client.
func BenchmarkRunProxyStart(b *testing.B) {
	schemes := []Scheme{{Type: "http"}, {Type: "socks5"}, {Type: "socks4"}, {Type: "ssh"}}
	ctx := context.Background()
	b.ReportAllocs()
	for b.Loop() {
		if err := RunProxy(ctx, benchListener{}, chain.Local, schemes); !errors.Is(err, errBenchListenerClosed) {
			b.Fatal(err)
		}
	}
}
