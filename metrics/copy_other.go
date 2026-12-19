//go:build !linux

package metrics

import "io"

// spliceCopy tells whether *net.TCPConn.ReadFrom splices from another socket: elsewhere than on Linux it copies
// through a buffer of its own for each call, which the buffered copy of countedCopy does better.
const spliceCopy = false

// receivedBy is nil: without splicing countedCopy needs not know what a socket has received.
func receivedBy(io.Reader) func() int { return nil }
