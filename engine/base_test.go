package engine

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/wzshiming/bridge"
)

func TestLocalBaseBoundsEachDialOfThisMachine(t *testing.T) {
	errDialed := errors.New("dialed")
	for _, network := range []string{"tcp", "tcp4", "tcp6", "udp", "udp4", "udp6"} {
		var deadline time.Time
		var bounded bool
		base := localBase{Network: localNetwork, dialer: bridge.DialFunc(func(ctx context.Context, _, _ string) (net.Conn, error) {
			deadline, bounded = ctx.Deadline()
			return nil, errDialed
		})}
		start := time.Now()
		if _, err := base.DialContext(context.Background(), network, "192.0.2.1:443"); !errors.Is(err, errDialed) {
			t.Fatalf("%s: DialContext error = %v, want the dialer's", network, err)
		}
		if !bounded || deadline.Before(start.Add(dialTimeout)) || deadline.After(time.Now().Add(dialTimeout)) {
			t.Errorf("%s: dial deadline %v (set %v), want %v from the dial", network, deadline, bounded, dialTimeout)
		}
	}
}

func TestLocalBaseKeepsTheEarlierDeadlineOfTheCaller(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	want, _ := ctx.Deadline()
	var got time.Time
	base := localBase{Network: localNetwork, dialer: bridge.DialFunc(func(ctx context.Context, _, _ string) (net.Conn, error) {
		got, _ = ctx.Deadline()
		return nil, errors.ErrUnsupported
	})}
	base.DialContext(ctx, "tcp", "192.0.2.1:443")
	if !got.Equal(want) {
		t.Fatalf("dial deadline %v, want the caller's %v", got, want)
	}
}
