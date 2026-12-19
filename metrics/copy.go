package metrics

import (
	"errors"
	"io"
	"net"
	"sync"
)

const (
	// copyBufferSize is the size of the buffers of the buffered copy of countedCopy, and the least a splice of it
	// moves.
	copyBufferSize = 32 << 10
	// spliceChunkMax is the most bytes countedCopy splices at once, before it counts them.
	spliceChunkMax = 1 << 20
)

// copyBuffers is the pool of the buffers of the buffered copy of countedCopy.
var copyBuffers = sync.Pool{New: func() any {
	buffer := make([]byte, copyBufferSize)
	return &buffer
}}

// unwrap is the conn of r, as a reader, and what it reads from, when r is one; else nil and r itself.
func unwrap(r io.Reader) (*conn, io.Reader) {
	switch v := r.(type) {
	case *conn:
		return v, v.Conn
	case *fullConeConn:
		return v.conn, v.conn.Conn
	}
	return nil, r
}

// unwrapWriter is the conn of w, as a writer, and what it writes to, when w is one; else nil and w itself.
func unwrapWriter(w io.Writer) (*conn, io.Writer) {
	switch v := w.(type) {
	case *conn:
		return v, v.Conn
	case *fullConeConn:
		return v.conn, v.conn.Conn
	}
	return nil, w
}

// countedCopy copies src to dst until EOF, as io.Copy does, and counts in from what it reads and in to what it
// writes, either of which may be nil: src and dst are what from and to read from and write to, or the reader and
// writer of the copy themselves. It reads into a buffer of its own, and counts each read and write as it comes. When
// dst is a *net.TCPConn that splices from src, and a read fills the buffer, as those of a bulk transfer do, it lets dst
// splice from src what src has received already, while that is more than a buffer, and counts each splice once it is
// through: a splice that waits for no more than src has keeps the counts as live as the reads do.
func countedCopy(to *conn, dst io.Writer, from *conn, src io.Reader) (written int64, err error) {
	var splicer *net.TCPConn
	var received func() int
	if spliceCopy && splices(src) {
		if splicer, _ = dst.(*net.TCPConn); splicer != nil {
			received = receivedBy(src)
		}
	}
	buffer := copyBuffers.Get().(*[]byte)
	defer copyBuffers.Put(buffer)
	limited := &io.LimitedReader{R: src}
	bulk := false
	for {
		if received != nil && bulk {
			if pending := received(); pending >= copyBufferSize {
				limited.N = min(int64(pending), spliceChunkMax)
				size, err := splicer.ReadFrom(limited)
				from.recordCopied(size, true)
				to.recordCopied(size, false)
				written += size
				if err != nil || limited.N > 0 {
					// ReadFrom stops short of what src has received, without an error, only at EOF.
					return written, err
				}
				continue
			}
		}
		read, readErr := src.Read(*buffer)
		if read > 0 {
			from.recordCopied(int64(read), true)
			wrote, writeErr := dst.Write((*buffer)[:read])
			if wrote < 0 || wrote > read {
				wrote = 0
				if writeErr == nil {
					writeErr = errors.New("metrics: invalid write result")
				}
			}
			to.recordCopied(int64(wrote), false)
			written += int64(wrote)
			if writeErr != nil {
				return written, writeErr
			}
			if wrote != read {
				return written, io.ErrShortWrite
			}
		}
		bulk = read == len(*buffer)
		if readErr != nil {
			if readErr == io.EOF {
				return written, nil
			}
			return written, readErr
		}
	}
}

// splices tells whether *net.TCPConn.ReadFrom splices from src: a TCP conn, or a stream Unix one. The conn a
// *net.TCPConn hands its WriteTo's writer, which hides its own WriteTo, is a TCP conn of a type of its own, which only
// TCP conns have the keep-alive settings of.
func splices(src io.Reader) bool {
	switch v := src.(type) {
	case *net.TCPConn:
		return true
	case *net.UnixConn:
		for _, addr := range []net.Addr{v.LocalAddr(), v.RemoteAddr()} {
			if unix, ok := addr.(*net.UnixAddr); ok && unix != nil {
				return unix.Net == "unix"
			}
		}
		return false
	case interface {
		net.Conn
		SetKeepAliveConfig(net.KeepAliveConfig) error
	}:
		return true
	}
	return false
}

// recordCopied counts size bytes read from or written to c, as record does, when c is a conn.
func (c *conn) recordCopied(size int64, read bool) {
	if c != nil && size > 0 {
		c.record(int(size), read)
	}
}
