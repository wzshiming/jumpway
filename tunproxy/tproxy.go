package tunproxy

import (
	"context"
	"io"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/tproxy"
	"github.com/wzshiming/tproxy/elevated"
)

// TProxyOptions configure StartTProxy.
type TProxyOptions struct {
	// Config is the capture to open.
	Config tproxy.Config
	// Run runs the capture side, elevated.RunRelay with the arguments it is given; nil means elevated.Run with no
	// launcher, which prompts for administrator privileges and runs it in a child with them unless JumpWay has them.
	Run func(ctx context.Context, args []string, out io.Writer, run elevated.RunFunc) error
	// Escape, unless nil, opens JumpWay's own sockets out of the capture while it is up.
	Escape *elevated.Escape
	// Dialer and PacketListener open the sockets of Escape on Windows, where JumpWay opens them itself rather than the
	// capture side; nil means sockets as those of RunRelay, out of the capture and off the TUN.
	Dialer         netflow.Dialer
	PacketListener netflow.PacketListener
	// Up, unless nil, is called once with the backend of the capture once it is open.
	Up func(backend string)
	// Log, unless nil, is called with each line the capture side logs.
	Log func(line string)
	// Flows handle the captured flows as for a TUN; the fields only Serve reads are unused, see Handler.
	Flows Options
}

// StartTProxy runs the packet filter capture with Run until it is open, see elevated.Start: it returns the capture,
// which serves its flows with Handler(opts.Flows) until ctx ends, the capture stops or it is closed, and whose Update
// changes its rules and sets meanwhile. The flows are served here whether the capture runs in a child with
// administrator privileges or in this process. A machine that cannot tell where a datagram was sent, as a Linux kernel
// without nf_conntrack_netlink, still captures TCP and the UDP of single ports, DNS among them. The program dispatches
// elevated.Command to elevated.Helper with elevated.RunRelay.
func StartTProxy(ctx context.Context, opts TProxyOptions) (*TProxyCapture, error) {
	sockets := newRelaySockets()
	sockets.take(opts.Config)
	if opts.Dialer == nil {
		opts.Dialer = sockets
	}
	if opts.PacketListener == nil {
		opts.PacketListener = sockets
	}
	c, err := elevated.Start(ctx, opts.Config, Handler(opts.Flows), opts.elevatedOptions())
	if err != nil {
		return nil, err
	}
	return &TProxyCapture{Capture: c, sockets: sockets}, nil
}

// TProxyCapture is a capture of StartTProxy.
type TProxyCapture struct {
	*elevated.Capture
	// sockets open JumpWay's own sockets on Windows, which follow the routes of the TUN in the config of the capture.
	sockets *relaySockets
}

// Update replaces the rules and the sets of the capture with those of cfg, see elevated.Capture.Update.
func (c *TProxyCapture) Update(ctx context.Context, cfg tproxy.Config) error {
	// The capture side takes the set of the routes out of cfg itself.
	return c.sockets.update(cfg, func(tproxy.Config) error { return c.Capture.Update(ctx, cfg) })
}

// elevatedOptions are the options of package elevated that opts describe.
func (opts TProxyOptions) elevatedOptions() elevated.Options {
	return elevated.Options{
		Escape:             opts.Escape,
		Dialer:             opts.Dialer,
		PacketListener:     opts.PacketListener,
		Up:                 opts.Up,
		Log:                opts.Log,
		DropUnsupportedUDP: true,
		Run:                opts.Run,
	}
}
