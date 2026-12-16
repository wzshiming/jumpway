package proxy

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/bridge/config"
	"github.com/wzshiming/hostmatcher"
	_ "github.com/wzshiming/permuteproxy/protocols/socks5"
)

func TestNewListenConfigLocal(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	listenConfig, err := NewListenConfig(ctx, chain.Local, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if listenConfig != chain.Local {
		t.Fatalf("NewListenConfig(nil) = %v, want chain.Local", listenConfig)
	}
	listener, err := listenConfig.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	conn, err := net.DialTimeout("tcp", listener.Addr().String(), 100*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
}

func TestNewListenConfigIgnoresDialRouting(t *testing.T) {
	originalNoProxy, originalOnlyProxy := chain.NoProxy, chain.OnlyProxy
	t.Cleanup(func() {
		chain.NoProxy, chain.OnlyProxy = originalNoProxy, originalOnlyProxy
	})
	chain.NoProxy = hostmatcher.NewMatcher([]string{"*"})
	chain.OnlyProxy = hostmatcher.NewMatcher([]string{"*"})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var dials []string
	base := bridge.DialFunc(func(ctx context.Context, network, address string) (net.Conn, error) {
		dials = append(dials, network+" "+address)
		return nil, errors.New("base dialer refused")
	})
	listenConfig, err := NewListenConfig(ctx, base, []config.Node{{LB: []string{"ssh://u:p@127.0.0.1:1"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if chain.Default.DialerFunc == nil {
		t.Fatal("NewListenConfig changed the default chain's dial routing")
	}
	listener, err := listenConfig.Listen(ctx, "tcp", "127.0.0.1:0")
	if listener != nil {
		listener.Close()
	}
	if err == nil {
		t.Fatal("Listen succeeded although the base dialer refused the listen hop")
	}
	if !slices.Contains(dials, "tcp 127.0.0.1:1") {
		t.Fatalf("base dials = %q, want the listen hop's tcp 127.0.0.1:1", dials)
	}
}

func TestNewListenConfigCannotListen(t *testing.T) {
	for _, scheme := range []string{"socks4", "socks4a", "socks5", "socks5h", "socks5+tls", "socks4+snappy+tls"} {
		t.Run(scheme, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			listenConfig, err := NewListenConfig(ctx, chain.Local, []config.Node{{LB: []string{scheme + "://127.0.0.1:1"}}}, nil)
			if err == nil {
				listener, listenErr := listenConfig.Listen(ctx, "tcp", "127.0.0.1:0")
				if listener != nil {
					listener.Close()
				}
				err = listenErr
			}
			if err == nil || !strings.Contains(err.Error(), "listen") {
				t.Fatalf("non-listening hop error = %v, want an error containing listen", err)
			}
		})
	}
	t.Run("socks_transit_hop", func(t *testing.T) {
		way := []config.Node{
			{LB: []string{"ssh://u:p@127.0.0.1:1"}},
			{LB: []string{"socks5://127.0.0.1:1"}},
		}
		if _, err := NewListenConfig(context.Background(), chain.Local, way, nil); err != nil {
			t.Fatalf("SOCKS transit hop should not prevent constructing an SSH listen chain: %v", err)
		}
	})
}

func TestNewListenConfigWrapperCannotListen(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	way := []config.Node{{LB: []string{"ssh://u:p@127.0.0.1:1"}}}
	listenConfig, err := NewListenConfig(ctx, chain.Local, way, func(index int, url string, dialer bridge.Dialer) bridge.Dialer {
		return bridge.DialFunc(dialer.DialContext)
	})
	if err != nil {
		t.Fatal(err)
	}
	listener, err := listenConfig.Listen(ctx, "tcp", "127.0.0.1:0")
	if listener != nil {
		listener.Close()
		t.Error("dial-only wrapper returned a listener")
	}
	if err == nil || !strings.Contains(err.Error(), "could not listen") {
		t.Fatalf("Listen error = %v, want could not listen", err)
	}
}
