package engine

import (
	"context"
	"fmt"
	"io"
	"net"
	"testing"

	"github.com/wzshiming/bridge"
)

// These benchmarks drive sniffDialer as it is on the base of a pull request as well, so that CI compares them.

// sniffBenchRequest is what the client of a benchmark sends first: an HTTP request, which tells its protocol at once.
const sniffBenchRequest = "GET / HTTP/1.1\r\nHost: bench.example\r\n\r\n"

// benchTarget is a TCP listener on the loopback that reads all each connection sends, and tells how much it read
// once the client ended what it sends, then closes it with a reset, as benchSink does: closed by the client first,
// each of the many short connections of a benchmark would otherwise hold its port in TIME_WAIT, which on macOS and
// Windows uses up the ports of the loopback within a run, and stalls the dials of the next.
func benchTarget(b *testing.B) (address string, read <-chan int64) {
	b.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { l.Close() })
	counts := make(chan int64, 64)
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				n, _ := io.Copy(io.Discard, conn)
				conn.(*net.TCPConn).SetLinger(0)
				counts <- n
			}()
		}
	}()
	return l.Addr().String(), counts
}

// benchDialers are the dialers a benchmark compares: the TCP dialer itself, and sniffDialer sniffing every dial of
// it.
func benchDialers() map[string]bridge.Dialer {
	var plain net.Dialer
	return map[string]bridge.Dialer{
		"plain":   &plain,
		"sniffed": sniffDialer{Dialer: &plain, needs: func(context.Context, string, string) bool { return true }},
	}
}

// BenchmarkSniffDialUpload is the upload of a connection dialled through sniffDialer, as a client of a proxy
// listener sends a file, in writes of 4 and 32 KiB to a target on the loopback, beside that of a connection dialled
// plainly.
func BenchmarkSniffDialUpload(b *testing.B) {
	for _, size := range []int{4 << 10, 32 << 10} {
		for _, name := range []string{"plain", "sniffed"} {
			b.Run(fmt.Sprintf("%s/%dKiB", name, size>>10), func(b *testing.B) { benchUpload(b, name, size) })
		}
	}
}

// benchUpload uploads through a connection of the dialer name, in writes of size bytes.
func benchUpload(b *testing.B, name string, size int) {
	address, read := benchTarget(b)
	conn, err := benchDialers()[name].DialContext(context.Background(), "tcp", address)
	if err != nil {
		b.Fatal(err)
	}
	defer conn.Close()
	if _, err := io.WriteString(conn, sniffBenchRequest); err != nil {
		b.Fatal(err)
	}
	buf := make([]byte, size)
	b.SetBytes(int64(len(buf)))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := conn.Write(buf); err != nil {
			b.Fatal(err)
		}
	}
	conn.(interface{ CloseWrite() error }).CloseWrite()
	if n, want := <-read, int64(len(sniffBenchRequest))+int64(b.N)*int64(len(buf)); n != want {
		b.Fatalf("the target read %d bytes, want all %d written", n, want)
	}
}

// BenchmarkSniffDialConnection is a short connection dialled through sniffDialer, as a client of a proxy listener
// makes one for a request: the dial, the request, and the end of the connection once the target read it, beside one
// dialled plainly. Its allocations are those of a connection.
func BenchmarkSniffDialConnection(b *testing.B) {
	for _, name := range []string{"plain", "sniffed"} {
		b.Run(name, func(b *testing.B) {
			address, read := benchTarget(b)
			dialer := benchDialers()[name]
			b.ReportAllocs()
			for range b.N {
				conn, err := dialer.DialContext(context.Background(), "tcp", address)
				if err != nil {
					b.Fatal(err)
				}
				if _, err := io.WriteString(conn, sniffBenchRequest); err != nil {
					b.Fatal(err)
				}
				conn.(interface{ CloseWrite() error }).CloseWrite()
				if n := <-read; n != int64(len(sniffBenchRequest)) {
					b.Fatalf("the target read %d bytes, want the request", n)
				}
				io.Copy(io.Discard, conn)
				conn.Close()
			}
		})
	}
}
