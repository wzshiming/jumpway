package metrics

import (
	"io"
	"syscall"

	"golang.org/x/sys/unix"
)

// spliceCopy tells whether *net.TCPConn.ReadFrom splices from another socket, as on Linux it does.
const spliceCopy = true

// receivedBy is a func that is the count of bytes src, a socket, has received and not yet given to a read, as the
// SIOCINQ ioctl tells it, or 0 when it cannot tell; nil when src is no socket. The func is made once for a copy, so
// that asking costs no allocation.
func receivedBy(src io.Reader) func() int {
	conn, ok := src.(syscall.Conn)
	if !ok {
		return nil
	}
	raw, err := conn.SyscallConn()
	if err != nil {
		return nil
	}
	pending := 0
	control := func(fd uintptr) {
		var err error
		if pending, err = unix.IoctlGetInt(int(fd), unix.SIOCINQ); err != nil {
			pending = 0
		}
	}
	return func() int {
		pending = 0
		if raw.Control(control) != nil {
			return 0
		}
		return pending
	}
}
