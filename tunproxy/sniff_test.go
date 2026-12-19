package tunproxy

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/sniff"
)

// ttSniffedDial is what a dial knew of its flow.
type ttSniffedDial struct {
	address, domain string
	protocol        sniff.Protocol
}

// TestHandlerSniffsTheFlowsSniffTells checks that the flows Options.Sniff tells are read before they are dialled, for
// their dial to know the protocol and the domain of their client, and that the others are dialled as they come.
func TestHandlerSniffsTheFlowsSniffTells(test *testing.T) {
	dials := make(chan ttSniffedDial, 1)
	opts := Options{
		Dialer: netflow.DialFunc(func(ctx context.Context, network, address string) (net.Conn, error) {
			dials <- ttSniffedDial{address: address, domain: netflow.Domain(ctx), protocol: sniff.ProtocolOf(ctx)}
			return nil, errors.New("refused")
		}),
		Sniff: func(_ context.Context, f netflow.Flow) bool { return f.Target().Port() == 80 },
	}
	for _, scenario := range []struct {
		name, target string
		ctx          context.Context
		want         ttSniffedDial
	}{
		{"sniffed", "192.0.2.1:80", context.Background(), ttSniffedDial{"192.0.2.1:80", "example.com", sniff.HTTP}},
		{"left as it comes", "192.0.2.1:8080", context.Background(), ttSniffedDial{"192.0.2.1:8080", "", ""}},
		// The domain a flow had before, as that of a fake address, is the one its dial keeps.
		{"sniffed with a domain known", "192.0.2.1:80", netflow.WithDomain(context.Background(), "known.example"), ttSniffedDial{"192.0.2.1:80", "known.example", sniff.HTTP}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			client, server := net.Pipe()
			defer client.Close()
			flow := ttNewFlow("tcp", scenario.target)
			flow.conn = server
			done := make(chan struct{})
			go func() {
				defer close(done)
				Handler(opts).ServeFlow(scenario.ctx, flow.typed())
			}()
			go client.Write([]byte("GET / HTTP/1.1\r\nHost: Example.com\r\n\r\n"))
			if got := ttWithin(test, dials, "the dial of the flow"); got != scenario.want {
				test.Fatalf("the dial knew %+v, want %+v", got, scenario.want)
			}
			client.Close()
			ttWithin(test, done, "the flow to end")
		})
	}
}
