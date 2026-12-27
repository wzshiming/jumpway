//go:build !windows

package bored

import (
	"context"
	"io"
)

// underManager runs run, which ends by a signal as one of a terminal does and whose output the service manager keeps.
func underManager(ctx context.Context, _ target, output io.Writer, run func(context.Context, io.Writer) error) error {
	return run(ctx, output)
}
