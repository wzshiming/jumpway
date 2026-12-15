package tunproxy

import (
	"context"
	"io"

	"github.com/wzshiming/tproxy"
	"github.com/wzshiming/tproxy/elevated"
)

// TProxyOptions configure ServeTProxy.
type TProxyOptions struct {
	// Config is the capture to open.
	Config tproxy.Config
	// Run runs the capture side, elevated.RunRelay with the arguments it is given; nil means elevated.Run with no
	// launcher, which prompts for administrator privileges and runs it in a child with them unless JumpWay has them.
	Run func(ctx context.Context, args []string, out io.Writer, run elevated.RunFunc) error
	// Escape, unless nil, opens JumpWay's own sockets through the capture side while it is up.
	Escape *elevated.Escape
	// Up, unless nil, is called once with the backend of the capture once it is open.
	Up func(backend string)
	// Log, unless nil, is called with each line the capture side logs.
	Log func(line string)
	// Flows handle the captured flows as for a TUN; the fields only Serve reads are unused, see Handler.
	Flows Options
}

// ServeTProxy runs the packet filter capture with Run and serves its flows with Handler(opts.Flows) until ctx ends or
// the capture stops, see elevated.Serve: the flows are served here whether the capture runs in a child with
// administrator privileges or in this process. A machine that cannot tell where a datagram was sent, as a Linux kernel
// without nf_conntrack_netlink, still captures TCP and the UDP of single ports, DNS among them. It returns ctx.Err()
// once ctx ends, and otherwise why the capture stopped, elevated.ErrDenied when the prompt for the privileges was
// refused. The program dispatches elevated.Command to elevated.Helper with elevated.RunRelay.
func ServeTProxy(ctx context.Context, opts TProxyOptions) error {
	return elevated.Serve(ctx, opts.Config, Handler(opts.Flows), opts.elevatedOptions())
}

// StartTProxy is ServeTProxy until the capture is open, see elevated.Start: it returns the capture, which serves its
// flows until ctx ends, the capture stops or it is closed, and whose Update changes its rules and sets meanwhile.
func StartTProxy(ctx context.Context, opts TProxyOptions) (*elevated.Capture, error) {
	return elevated.Start(ctx, opts.Config, Handler(opts.Flows), opts.elevatedOptions())
}

// elevatedOptions are the options of package elevated that opts describe.
func (opts TProxyOptions) elevatedOptions() elevated.Options {
	return elevated.Options{
		Escape:             opts.Escape,
		Up:                 opts.Up,
		Log:                opts.Log,
		DropUnsupportedUDP: true,
		Run:                opts.Run,
	}
}
