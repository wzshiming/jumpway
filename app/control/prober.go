package control

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"time"

	"github.com/wzshiming/jumpway/app/api"
)

// Prober is that of the runtime, but for what goes out as another process does, see api.ProbeVia.Process: that this
// process sends itself, as it knows the system proxy.
func (c *Controller) Prober() api.Prober { return prober{c.runtime, c} }

type prober struct {
	api.Prober
	c *Controller
}

// errProcessAlone is of a way that names more than this process.
var errProcessAlone = errors.New("give a rule, a node or process, only one of them")

// ProbeTransport implements api.Prober.
func (p prober) ProbeTransport(ctx context.Context, via api.ProbeVia) (http.RoundTripper, error) {
	if !via.Process {
		return p.Prober.ProbeTransport(ctx, via)
	}
	if via.Rule != "" || via.Node != "" {
		return nil, errProcessAlone
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = p.c.processProxy
	transport.DisableKeepAlives = true
	transport.DialContext = (&net.Dialer{Timeout: 15 * time.Second}).DialContext
	return transport, nil
}

// ProbePacket implements api.Prober.
func (p prober) ProbePacket(ctx context.Context, via api.ProbeVia) (net.PacketConn, error) {
	if !via.Process {
		return p.Prober.ProbePacket(ctx, via)
	}
	if via.Rule != "" || via.Node != "" {
		return nil, errProcessAlone
	}
	return (&net.ListenConfig{}).ListenPacket(ctx, "udp", "")
}

// Listening are the addresses of this machine that the rules listen on, and PID the process they run in, 0 for none:
// what tells the connections to them from the others.
func (c *Controller) Listening() []netip.AddrPort {
	var addresses []netip.AddrPort
	for _, rule := range c.runtime.Snapshot().Rules {
		if !rule.Running || rule.Remote {
			continue
		}
		// Address has the port, and in place of every address of this machine loopback alone.
		address, err := netip.ParseAddrPort(rule.Address)
		if err != nil {
			continue
		}
		if host, _, err := net.SplitHostPort(rule.ListenAddress); err == nil && (host == "" || net.ParseIP(host).IsUnspecified()) {
			address = netip.AddrPortFrom(netip.IPv6Unspecified(), address.Port())
		}
		addresses = append(addresses, address)
	}
	return addresses
}

// PID is the process of the runtime, see Listening.
func (c *Controller) PID() int { return c.runtime.PID() }
