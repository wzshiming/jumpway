package jumpway

import (
	"errors"
	"net"
	"strings"
)

// IsClosedConnError reports whether err was caused by operating on a closed connection.
// It also matches net.ErrClosed's text, for errors that carry it without wrapping it, such as one a proxy library
// formatted with %v rather than %w, which errors.Is cannot see.
func IsClosedConnError(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, net.ErrClosed) ||
		strings.Contains(strings.ToLower(err.Error()), net.ErrClosed.Error())
}
