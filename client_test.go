package jumpway

import (
	"context"
	"net"
	"testing"
)

func TestClientAddr(t *testing.T) {
	ctx := context.Background()
	if got := ClientAddr(ctx); got != nil {
		t.Fatalf("ClientAddr() = %v, want nil", got)
	}
	for _, addr := range []net.Addr{
		&net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 12345},
		&net.UDPAddr{IP: net.ParseIP("::1"), Port: 53},
	} {
		if got := ClientAddr(WithClientAddr(ctx, addr)); got != addr {
			t.Fatalf("ClientAddr() = %v, want %v", got, addr)
		}
	}
	if got := ClientAddr(WithClientAddr(WithClientAddr(ctx, &net.TCPAddr{}), nil)); got != nil {
		t.Fatalf("ClientAddr(nil) = %v, want nil", got)
	}
}
