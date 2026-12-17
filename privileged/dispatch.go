package privileged

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	tproxyelevated "github.com/wzshiming/tproxy/elevated"
	tunelevated "github.com/wzshiming/tun/elevated"
)

// Dispatch runs the subcommand of jumpway that args, os.Args[1:], name when it is one of those that run with
// administrator privileges, and returns its exit code with true; it returns false for any other. main calls it first
// thing, so that these run nothing else of JumpWay:
//
//   - `tun-helper` and `tproxy-elevated`, the helpers of the TUN and TPROXY entries;
//   - `privileged-session`, which starts them for the JumpWay that started it, see Launcher;
//   - `privileged-service`, which installs, removes and runs the service that starts them, see Install.
func Dispatch(args []string) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	switch args[0] {
	case tunelevated.Command, tproxyelevated.Command:
		// The helpers of the TUN and TPROXY entries; a signal stops each as its parent closing does, removing what it
		// set up on the system.
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
		defer stop()
		if args[0] == tunelevated.Command {
			return tunelevated.Helper(ctx, args[1:]), true
		}
		return tproxyelevated.Helper(ctx, args[1:], tproxyelevated.RunRelay), true
	case SessionCommand:
		return RunSession(args[1:]), true
	case Command:
		return Main(args[1:]), true
	}
	return 0, false
}
