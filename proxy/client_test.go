package proxy

import (
	"context"
	"net"
	"testing"

	"github.com/wzshiming/netflow"
)

// clientContext carries the client of conn as netflow's handlers carry that of a captured flow, so that metrics reads
// both alike.
func TestClientContextCarriesTheClientAsNetflowDoes(t *testing.T) {
	conn, far := net.Pipe()
	defer conn.Close()
	defer far.Close()
	if got := netflow.ClientAddr(clientContext(context.Background(), conn)); got != conn.RemoteAddr() {
		t.Fatalf("netflow.ClientAddr = %v, want the remote address of the conn, %v", got, conn.RemoteAddr())
	}
}
