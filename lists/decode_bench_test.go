package lists

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/wzshiming/jumpway/route"
)

// benchCorpus is a list of FormatText of 170k entries, as the published lists of domains and of the networks of a
// country are: 60k domains with every domain under them, 40k of full:, 40k of ".", and 30k CIDRs of IPv4 and IPv6,
// with a comment now and then. It is made once, see benchCorpusOnce.
var (
	benchCorpus     []byte
	benchCorpusOnce sync.Once
)

// benchCorpusEntries is the number of entries of benchCorpus.
const benchCorpusEntries = 170_000

// corpus returns benchCorpus, made at the first call.
func corpus() []byte {
	benchCorpusOnce.Do(func() {
		var buf bytes.Buffer
		buf.Grow(benchCorpusEntries * 24)
		for i := range 60_000 {
			if i%1000 == 0 {
				fmt.Fprintf(&buf, "# section %d\n", i/1000)
			}
			fmt.Fprintf(&buf, "site%d.example\n", i)
		}
		for i := range 40_000 {
			fmt.Fprintf(&buf, "full:host%d.full.example\n", i)
		}
		for i := range 40_000 {
			fmt.Fprintf(&buf, ".zone%d.under.example\n", i)
		}
		for i := range 20_000 {
			fmt.Fprintf(&buf, "%d.%d.%d.0/24\n", 1+i/256%200, i%256, i/51200)
		}
		for i := range 10_000 {
			fmt.Fprintf(&buf, "2001:db8:%x::/48\n", i)
		}
		benchCorpus = buf.Bytes()
	})
	return benchCorpus
}

// BenchmarkCorpusDecodeText is the reading of a list of 170k entries of FormatText, and the building of its Set, as a
// Manager does with the content of a source.
func BenchmarkCorpusDecodeText(b *testing.B) {
	content := corpus()
	b.SetBytes(int64(len(content)))
	b.ReportAllocs()
	for b.Loop() {
		var builder Builder
		if err := decodeText(bytes.NewReader(content), &builder); err != nil {
			b.Fatal(err)
		}
		if builder.read != benchCorpusEntries || builder.skipped != 0 {
			b.Fatalf("read %d entries and skipped %d, want %d and 0", builder.read, builder.skipped, benchCorpusEntries)
		}
		builder.build()
	}
}

// BenchmarkCorpusManagerGet is what the routes ask of the lists of a Manager while many connections are routed at
// once: the list of a name, alone and with the match of a domain by it, the list being a file of benchCorpus.
func BenchmarkCorpusManagerGet(b *testing.B) {
	dir := b.TempDir()
	file := filepath.Join(dir, "corpus.txt")
	if err := os.WriteFile(file, corpus(), 0o600); err != nil {
		b.Fatal(err)
	}
	m := New(nil, nil)
	b.Cleanup(m.Close)
	m.Configure(filepath.Join(dir, "cache"), map[string]List{
		"corpus": {Sources: []Source{{File: file, Format: FormatText}}},
		"small":  {Entries: []string{"small.example", "192.0.2.0/24"}},
	})
	if m.Get("corpus") == nil {
		b.Fatal("no list corpus")
	}
	b.Run("get", func(b *testing.B) {
		b.ReportAllocs()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				if m.Get("corpus") == nil {
					b.Error("no list corpus")
					return
				}
			}
		})
	})
	b.Run("match", func(b *testing.B) {
		template := route.NewRequest("tcp", "www.site59999.example:443")
		template.Sniffed = true
		b.ReportAllocs()
		b.RunParallel(func(pb *testing.PB) {
			ctx := context.Background()
			for pb.Next() {
				r := template
				if m.Get("corpus").Match(ctx, nil, &r) != route.Yes {
					b.Error("www.site59999.example is not of the list corpus")
					return
				}
			}
		})
	})
}
