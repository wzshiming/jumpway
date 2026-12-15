package engine

import (
	"net"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/capture"
)

// ttAccepter is a fake flow that hands its conn over through Accept, whatever its network.
type ttAccepter interface {
	netflow.Flow
	Accept() (net.Conn, error)
}

// ttTyped is f as the TCPFlow or UDPFlow of its network, which the handlers take a flow as.
func ttTyped(f ttAccepter) netflow.Flow {
	return capture.NewFlow(f.Network(), f.Target(), f.Client(), f.Accept, capture.Refuse{Reject: f.Reject}).Served()
}
