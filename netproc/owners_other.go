//go:build !darwin && !linux && !windows

package netproc

import (
	"context"
	"errors"
)

// Owners is unsupported on this platform.
func Owners(ctx context.Context) (map[Socket]Process, error) {
	return nil, errors.ErrUnsupported
}
