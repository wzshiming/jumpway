package metrics

import (
	"testing"
	"time"
)

// The clock benchmarks are not in a *_bench_test.go file, which CI also runs on the base, where transferNow is
// missing: they show for the pull request alone, side by side.

func BenchmarkClockTimeNow(b *testing.B) {
	for b.Loop() {
		_ = time.Now().UnixNano()
	}
}

func BenchmarkClockTransferNow(b *testing.B) {
	for b.Loop() {
		_ = transferNow()
	}
}
