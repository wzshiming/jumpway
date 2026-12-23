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
	// bulkBufferSize is the size of the buffers of a buffered copy in bulk.
	bulkBufferSize = 256 << 10
	// spliceChunkMax is the most bytes countedCopy splices at once, before it counts them.
	spliceChunkMax = 1 << 20
)

// copyBuffers is the pool of the buffers of the buffered copy of countedCopy.
var copyBuffers = sync.Pool{New: func() any {
	buffer := make([]byte, copyBufferSize)
	return &buffer
}}

// bulkBuffers is the pool of the buffers a buffered copy takes while its reads fill one of copyBuffers.
var bulkBuffers = sync.Pool{New: func() any {
	buffer := make([]byte, bulkBufferSize)
	return &buffer
}}

// maxWrappers bounds how many wrappers a conn is looked through.
const maxWrappers = 16

// unwrap is what v, a reader or writer, reads from or writes to below the conns that count it and the wrappers that pass
// their reads, writes and copies on, as their method RelayConn() net.Conn tells, and those conns: a conn of a chain is
// counted for its rule and for its hop. What is below is a socket often, which a copy can splice.
func unwrap[T any](v T) (counted conns, inner T) {
	inner = v
	for range maxWrappers {
		var next net.Conn
		var count *conn
		switch c := any(inner).(type) {
		case *conn:
			count, next = c, c.Conn
		case *fullConeConn:
			count, next = c.conn, c.conn.Conn
		case interface{ RelayConn() net.Conn }:
			next = c.RelayConn()
		}
		below, ok := next.(T)
		if !ok {
			break
		}
		if count != nil {
			counted = append(counted, count)
		}
		inner = below
	}
	return counted, inner
}

// countedCopy copies src to dst until EOF, as io.Copy does, and counts in from what it reads and in to what it
// writes, either of which may be empty: src and dst are what from and to read from and write to, or the reader and
// writer of the copy themselves. It reads into a buffer of its own, and counts each read and write as it comes. When
// dst is a *net.TCPConn that splices from src, and a read fills the buffer, as those of a bulk transfer do, it lets dst
// splice from src what src has received already, while that is more than a buffer, and counts each splice once it is
// through: a splice that waits for no more than src has keeps the counts as live as the reads do.
func countedCopy(to conns, dst io.Writer, from conns, src io.Reader) (written int64, err error) {
	var splicer *net.TCPConn
	var received func() int
	if spliceCopy && splices(src) {
		if splicer, _ = dst.(*net.TCPConn); splicer != nil {
			received = receivedBy(src)
		}
	}
	small := copyBuffers.Get().(*[]byte)
	defer copyBuffers.Put(small)
	// buffer is small, or, where nothing splices, one of bulkBuffers from a read that filled it until one that would fit in
	// small.
	buffer := small
	release := func() {
		if buffer != small {
			bulkBuffers.Put(buffer)
			buffer = small
		}
	}
	defer release()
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
		bulk = read >= len(*small)
		if !bulk {
			release()
		} else if buffer == small && received == nil {
			buffer = bulkBuffers.Get().(*[]byte)
		}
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

// conns are the conns a copy counts in, of the conn it reads from or writes to.
type conns []*conn

// recordCopied counts size bytes read from or written to the conns, as record does.
func (c conns) recordCopied(size int64, read bool) {
	if size > 0 {
		for _, conn := range c {
			conn.record(int(size), read)
		}
	}
}
