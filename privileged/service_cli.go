package privileged

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/wzshiming/jumpway/log"
)

// Command is the subcommand of jumpway that manages and runs the service: `jumpway privileged-service install`,
// `remove`, `status`, and `run`, which the service itself runs.
const Command = "privileged-service"

// Main runs `jumpway privileged-service args…`, the service with serve, and returns its exit code.
func Main(args []string, serve func(context.Context, Host) error) int {
	if len(args) == 0 {
		usage(os.Stderr)
		return 2
	}
	var err error
	switch command, rest := args[0], args[1:]; command {
	case "install":
		fs := flag.NewFlagSet(Command+" install", flag.ContinueOnError)
		user := fs.String("user", "", "the user the service runs the transparent proxy for: a user ID, or a SID on Windows; by default the user who asked for administrator privileges")
		if err := fs.Parse(rest); err != nil {
			return 2
		}
		if *user == "" {
			*user, err = invokingUser()
		}
		if err == nil {
			err = installHere(*user)
		}
	case "remove":
		err = removeHere()
	case "status":
		err = logStatus()
	case "run":
		fs := flag.NewFlagSet(Command+" run", flag.ContinueOnError)
		user := fs.String("user", "", "the user the service runs the transparent proxy for")
		if err := fs.Parse(rest); err != nil {
			return 2
		}
		err = runService(*user, serve)
	default:
		usage(os.Stderr)
		return 2
	}
	if err != nil {
		log.Error(err, Command+" "+args[0])
		return 1
	}
	return 0
}

func usage(w io.Writer) {
	_, _ = fmt.Fprintf(w, "usage: jumpway %s install [-user ID] | remove | status\n", Command)
}
