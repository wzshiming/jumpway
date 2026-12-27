package privileged

import (
	"context"

	"github.com/wzshiming/jumpway/privileged/asuser"
)

// RuntimeCommand is the subcommand of jumpway that runs the runtime with the privileges of whoever starts it: the
// process that carries the traffic of the rules, see package supervisor of the app. With administrator privileges,
// which the captures of the transparent proxy need, the privileged service runs it instead, see Host.
const RuntimeCommand = "runtime"

// Dispatch runs the subcommand of jumpway that args, os.Args[1:], name when it is one of those that have to do with
// administrator privileges, and returns its exit code with true; it returns false for any other. main calls it first
// thing, so that these run nothing else of JumpWay:
//
//   - `privileged-service`, which installs, removes and runs the service that has serve run the runtime, see Install;
//   - `run-as-user`, with which a runtime that has the privileges runs a program without them, see package asuser.
func Dispatch(args []string, serve func(context.Context, Host) error) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	switch args[0] {
	case Command:
		return Main(args[1:], serve), true
	case asuser.Command:
		return asuser.Main(args[1:]), true
	}
	return 0, false
}
