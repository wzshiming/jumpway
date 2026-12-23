package privileged

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// Dispatch runs the subcommand of jumpway that args, os.Args[1:], name when it is one of those that run with
// administrator privileges, and returns its exit code with true; it returns false for any other. main calls it first
// thing, so that these run nothing else of JumpWay:
//
//   - `capture-helper`, which holds the TUN and the TPROXY capture, see CaptureHelperCommand;
//   - `privileged-session`, which starts it for the JumpWay that started it, see Launcher;
//   - `privileged-service`, which installs, removes and runs the service that starts them, see Install.
func Dispatch(args []string) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	switch args[0] {
	case CaptureHelperCommand:
		// A signal stops the roles of the capture helper as JumpWay closing its connection does, removing what they
		// set up on the system.
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
		defer stop()
		return RunCaptureHelper(ctx, args[1:]), true
	case SessionCommand:
		return RunSession(args[1:]), true
	case Command:
		return Main(args[1:]), true
	}
	return 0, false
}
