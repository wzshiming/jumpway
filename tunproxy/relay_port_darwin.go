package tunproxy

import (
	"errors"
	"syscall"
)

// portTaken reports a bind that failed because the port is taken.
func portTaken(err error) bool {
	return errors.Is(err, syscall.EADDRINUSE) || errors.Is(err, syscall.EACCES)
}
