//go:build !darwin && !linux && !windows

package sockowner

import "context"

// Owners is unsupported on this platform.
func Owners(ctx context.Context) (map[Socket]Process, error) {
	return nil, ErrUnsupported
}

// executable is unsupported on this platform.
func executable(context.Context, int) (string, error) {
	return "", ErrUnsupported
}
