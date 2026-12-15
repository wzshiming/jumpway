package proxy

import "sync"

// bufferSize is the size of the buffers that copy a connection's data.
const bufferSize = 32 * 1024

// bytesPool hands out bufferSize buffers.
type bytesPool struct {
	sync.Pool
}

func (b *bytesPool) Get() []byte {
	buf := b.Pool.Get().([]byte)
	buf = buf[:cap(buf)]
	return buf
}

func (b *bytesPool) Put(d []byte) {
	if cap(d) < bufferSize {
		return
	}
	b.Pool.Put(d)
}

// bufferPool is the pool of the copy buffers of the proxies and forwarding.
var bufferPool = &bytesPool{
	Pool: sync.Pool{
		New: func() interface{} {
			return make([]byte, bufferSize)
		},
	},
}
