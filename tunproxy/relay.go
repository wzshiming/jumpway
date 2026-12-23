package tunproxy

import (
	"context"
	"io"
	"maps"
	"net"
	"net/netip"
	"sync/atomic"
	"syscall"

	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/tproxy"
	tproxybypass "github.com/wzshiming/tproxy/bypass"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
	tunbypass "github.com/wzshiming/tun/bypass"

	"github.com/wzshiming/jumpway/config"
)

// RunRelay is the RunFunc of the helper of the TPROXY capture, whether it runs in the capture helper or in JumpWay
// itself with administrator privileges: elevated.RunRelay, but for JumpWay's own sockets, which leave through it. While the TUN runs beside the capture, the set config.TUNRoutesSet of the config
// holds its routes, which the helper takes out of the config: a socket to a destination they hold is bound to the
// interface of the default route as well as marked, so that it stays off the TUN as well as out of the capture.
// Without the set, as when the TPROXY entry runs alone, the sockets are those of tproxyelevated.RunRelay.
func RunRelay(ctx context.Context, args []string, out io.Writer) error {
	s := newRelaySockets()
	r := tproxyelevated.Relayer{
		Open: func(ctx context.Context, cfg tproxy.Config) (*tproxy.Capture, error) {
			cfg = s.take(cfg)
			return tproxy.Open(ctx, cfg)
		},
		Update: func(ctx context.Context, c *tproxy.Capture, cfg tproxy.Config) error {
			return s.update(cfg, func(cfg tproxy.Config) error { return c.Update(ctx, cfg) })
		},
		Dialer:         s,
		PacketListener: s,
	}
	return r.Run(ctx, args, out)
}

// relaySockets opens JumpWay's own sockets, in the helper or, on Windows, in JumpWay itself, see StartTProxy: out of the
// capture of Mark and, to the routes of the TUN, off the TUN.
type relaySockets struct {
	// mark is the Mark of the capture, that of the config Open was given.
	mark atomic.Pointer[tproxybypass.Mark]
	// routes are the routes of the TUN, nil while it does not run.
	routes atomic.Pointer[netset.Prefixes]
	// bind binds a socket to destination address to the interface of the default route when the routes hold it.
	bind func(network, address string, c syscall.RawConn) error
}

// take keeps the routes of the TUN and the Mark of cfg, and returns cfg less the set of the routes, which no rule names.
func (s *relaySockets) take(cfg tproxy.Config) tproxy.Config {
	mark := cfg.Mark
	s.mark.Store(&mark)
	routes, ok := cfg.Sets[config.TUNRoutesSet]
	if !ok {
		s.routes.Store(nil)
		return cfg
	}
	set := netset.PrefixesOf(routes...)
	s.routes.Store(&set)
	cfg.Sets = maps.Clone(cfg.Sets)
	delete(cfg.Sets, config.TUNRoutesSet)
	return cfg
}

// newRelaySockets returns the sockets of a capture whose config take is yet to be given.
func newRelaySockets() *relaySockets {
	s := &relaySockets{}
	s.bind = tunbypass.NewDialer(s.tunRoutes).Control
	return s
}

// update takes cfg, the config update changes the capture to, less the set of the routes; when update fails the capture
// keeps the rules of before, and the sockets the routes.
func (s *relaySockets) update(cfg tproxy.Config, update func(tproxy.Config) error) error {
	routes := s.routes.Load()
	if err := update(s.take(cfg)); err != nil {
		s.routes.Store(routes)
		return err
	}
	return nil
}

// tunRoutes are the routes of the TUN, none while it does not run.
func (s *relaySockets) tunRoutes() netset.Prefixes {
	if routes := s.routes.Load(); routes != nil {
		return *routes
	}
	return netset.Prefixes{}
}

func (s *relaySockets) currentMark() tproxybypass.Mark {
	if m := s.mark.Load(); m != nil {
		return *m
	}
	return tproxybypass.Mark{}
}

// DialContext dials address on network out of the capture, and off the TUN when its routes hold the destination.
func (s *relaySockets) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	mark := s.currentMark()
	if s.routes.Load() == nil {
		return (&tproxybypass.Dialer{Mark: mark}).DialContext(ctx, network, address)
	}
	return dialMarked(ctx, mark, s.dialer(mark), network, address)
}

// dialer is the dialer of the sockets that are marked with mark and bound off the TUN, names resolved the same way.
func (s *relaySockets) dialer(mark tproxybypass.Mark) net.Dialer {
	control := func(network, address string, c syscall.RawConn) error {
		if err := mark.Control(network, address, c); err != nil {
			return err
		}
		return s.bind(network, address, c)
	}
	d := net.Dialer{Control: control}
	resolve := net.Dialer{Control: control}
	d.Resolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
		// The address is the one of a DNS server, never a name.
		return dialMarked(ctx, mark, resolve, network, address)
	}}
	return d
}

// ListenPacket opens a UDP socket out of the capture, as ListenPacketTo does for no destination.
func (s *relaySockets) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	return s.ListenPacketTo(ctx, network, address, "")
}

// ListenPacketTo opens a UDP socket out of the capture for datagrams to destination, the first datagram of a session
// of JumpWay's: while the TUN runs, bound off the TUN as well when the routes of the TUN hold destination, and for
// "udp" in the family of destination, IPv4 for a name or none.
func (s *relaySockets) ListenPacketTo(ctx context.Context, network, address, destination string) (net.PacketConn, error) {
	mark := s.currentMark()
	if s.routes.Load() == nil {
		return (&tproxybypass.ListenConfig{Mark: mark}).ListenPacket(ctx, network, address)
	}
	switch network {
	case "udp", "udp4", "udp6":
	default:
		return nil, &net.OpError{Op: "listen", Net: network, Err: net.UnknownNetworkError(network)}
	}
	network, dst := listenFamily(network, destination)
	lc := net.ListenConfig{Control: func(network, address string, rc syscall.RawConn) error {
		if err := mark.Control(network, address, rc); err != nil {
			return err
		}
		if dst == "" {
			return nil
		}
		return s.bind(network, dst, rc)
	}}
	return listenMarked(ctx, mark, lc, network, address)
}

// listenFamily returns the network a UDP socket for datagrams to destination opens on, "udp" taking the family of
// destination, IPv4 for a name or none, and destination as the address the bind of the socket checks, "" for a name
// or none.
func listenFamily(network, destination string) (string, string) {
	addrPort, err := netip.ParseAddrPort(destination)
	if err != nil {
		if network == "udp" {
			network = "udp4"
		}
		return network, ""
	}
	ip := addrPort.Addr().Unmap()
	if network == "udp" {
		network = "udp6"
		if ip.Is4() {
			network = "udp4"
		}
	}
	return network, netip.AddrPortFrom(ip, addrPort.Port()).String()
}
