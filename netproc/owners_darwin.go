//go:build darwin

package netproc

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
)

// Owners returns the established TCP and the bound UDP socket owners the caller may inspect, normally the same user without root.
func Owners(ctx context.Context) (map[Socket]Process, error) {
	output, err := exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", "-iTCP", "-sTCP:ESTABLISHED", "-iUDP", "-F", "pctPn").Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if len(output) != 0 {
		return parseLsof(bytes.NewReader(output)), nil
	}
	var exitError *exec.ExitError
	if err != nil && !errors.As(err, &exitError) {
		return nil, err
	}
	return make(map[Socket]Process), nil
}
