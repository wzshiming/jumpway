package resolver

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"sync"
	"testing"

	"github.com/wzshiming/netflow/handler/dns"
)

// benchServeTCP serves z over TCP on the loopback until the benchmark ends, as serveTCP does for a test, and waits
// then for its goroutines to return.
func benchServeTCP(b *testing.B, z zone) dns.Upstream {
	b.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		b.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var conns []net.Conn
	b.Cleanup(func() {
		l.Close()
		mu.Lock()
		for _, conn := range conns {
			conn.Close()
		}
		mu.Unlock()
		wg.Wait()
	})
	wg.Go(func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, conn)
			mu.Unlock()
			wg.Go(func() {
				defer conn.Close()
				for {
					var size [2]byte
					if _, err := io.ReadFull(conn, size[:]); err != nil {
						return
					}
					query := make([]byte, binary.BigEndian.Uint16(size[:]))
					if _, err := io.ReadFull(conn, query); err != nil {
						return
					}
					if reply := z.answer(query); reply != nil {
						conn.Write(dns.AppendFrame(nil, reply))
					}
				}
			})
		}
	})
	return dns.Upstream{Network: "tcp", Address: l.Addr().String()}
}

// benchResolver is a Resolver of the server of testZone that ends with the benchmark, its session as well, having
// answered example.com once, so that the lookups after are answered from the cache of its handler.
func benchResolver(b *testing.B) *Resolver {
	b.Helper()
	upstream := benchServeTCP(b, testZone)
	ctx, cancel := context.WithCancel(context.Background())
	r := New(ctx, Options{Servers: []dns.Upstream{upstream}})
	b.Cleanup(func() {
		cancel()
		r.mu.Lock()
		if r.session != nil {
			r.session.end(context.Canceled)
		}
		r.mu.Unlock()
	})
	if _, err := r.LookupNetIP(context.Background(), "example.com"); err != nil {
		b.Fatal(err)
	}
	return r
}

// BenchmarkLookupNetIPCached is a lookup of a domain whose replies the handler holds, as most lookups of the routes
// are: the A and AAAA queries go to the handler over the pipe of the session, which answers them from its cache.
func BenchmarkLookupNetIPCached(b *testing.B) {
	b.Run("serial", func(b *testing.B) {
		r := benchResolver(b)
		ctx := context.Background()
		b.ReportAllocs()
		for b.Loop() {
			if addrs, err := r.LookupNetIP(ctx, "example.com"); err != nil || len(addrs) != 3 {
				b.Fatalf("LookupNetIP = %v, %v", addrs, err)
			}
		}
	})
	b.Run("parallel", func(b *testing.B) {
		r := benchResolver(b)
		b.ReportAllocs()
		b.RunParallel(func(pb *testing.PB) {
			ctx := context.Background()
			for pb.Next() {
				if addrs, err := r.LookupNetIP(ctx, "example.com"); err != nil || len(addrs) != 3 {
					b.Errorf("LookupNetIP = %v, %v", addrs, err)
					return
				}
			}
		})
	})
}
