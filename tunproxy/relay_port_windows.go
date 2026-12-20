package tunproxy

import (
	"errors"
	"syscall"
)

// wsaeAddrInUse is WSAEADDRINUSE, which package syscall does not define.
const wsaeAddrInUse = syscall.Errno(10048)

// portTaken reports a bind that failed because the port is taken, or belongs to a range Windows keeps for itself.
func portTaken(err error) bool {
	return errors.Is(err, wsaeAddrInUse) || errors.Is(err, syscall.WSAEACCES)
}
