// Package supervisortest has the tests of what starts the runtime run it as a process of their own executable.
package supervisortest

import (
	"os"

	"github.com/wzshiming/jumpway/app/supervisor"
	"github.com/wzshiming/jumpway/privileged"

	// The networks of the runtime, as cmd/jumpway registers them.
	_ "github.com/wzshiming/permuteproxy/protocols/all"
)

// Main is to run first in TestMain: it runs the runtime where this process is to be one, and does not return then.
func Main() {
	if len(os.Args) > 1 && os.Args[1] == privileged.RuntimeCommand {
		os.Exit(supervisor.Main(os.Args[2:]))
	}
	supervisor.WithoutServiceManager()
}
