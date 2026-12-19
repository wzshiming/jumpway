package log

import (
	"io"
	"path/filepath"
	"testing"
)

// discardFile is a log file that drops what it is written, as a stand-in for the disk.
type discardFile struct{}

func (discardFile) Write(p []byte) (int, error) { return io.Discard.Write(p) }

func (discardFile) Close() error { return nil }

// BenchmarkInfo measures a line of a connection as the engine logs it, to a redirected file.
func BenchmarkInfo(b *testing.B) {
	if err := Redirect(filepath.Join(b.TempDir(), "bench.log")); err != nil {
		b.Fatal(err)
	}
	install(discardFile{})
	b.Cleanup(func() { _ = Close() })
	b.ReportAllocs()
	for b.Loop() {
		Info("Connect", "proxy", true, "address", "example.com:443", "rule", "default")
	}
}

// BenchmarkInfoParallel measures the same lines logged from many goroutines, as connections are.
func BenchmarkInfoParallel(b *testing.B) {
	if err := Redirect(filepath.Join(b.TempDir(), "bench.log")); err != nil {
		b.Fatal(err)
	}
	install(discardFile{})
	b.Cleanup(func() { _ = Close() })
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			Info("Connect", "proxy", true, "address", "example.com:443", "rule", "default")
		}
	})
}
