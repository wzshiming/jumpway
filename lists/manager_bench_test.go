package lists

import (
	"bytes"
	"fmt"
	"strconv"
	"testing"
)

// benchEntries is the number of entries of the list the benchmarks read, as many as the larger lists published hold.
const benchEntries = 170_000

// benchList returns a list of FormatText of benchEntries entries, written as the published lists are: mostly domains,
// some of each other kind, and comments.
func benchList() []byte {
	var buf bytes.Buffer
	buf.WriteString("# A list generated for the benchmarks.\n\n")
	for i := range benchEntries {
		switch i % 20 {
		case 0:
			fmt.Fprintf(&buf, "10.%d.%d.0/24\n", i>>16&0xff, i>>8&0xff)
		case 1:
			fmt.Fprintf(&buf, "full:www%d.example%d.org\n", i, i%97)
		case 2:
			fmt.Fprintf(&buf, ".cdn%d.example.net # a comment\n", i)
		case 3:
			fmt.Fprintf(&buf, "ads%d.example.com @ads\n", i)
		case 4:
			fmt.Fprintf(&buf, "# section %d\n", i)
			fmt.Fprintf(&buf, "s%d.example.com\n", i)
		default:
			fmt.Fprintf(&buf, "host%d.domain%d.example.com\n", i, i%1000)
		}
	}
	return buf.Bytes()
}

// BenchmarkDecodeText reads a list of benchEntries entries of FormatText into what a list holds.
func BenchmarkDecodeText(b *testing.B) {
	content := benchList()
	b.SetBytes(int64(len(content)))
	b.ReportAllocs()
	for b.Loop() {
		var builder Builder
		if err := decodeText(bytes.NewReader(content), &builder); err != nil {
			b.Fatal(err)
		}
		if builder.read != benchEntries {
			b.Fatalf("read %d entries, want %d", builder.read, benchEntries)
		}
		_ = builder.holding()
	}
}

// BenchmarkGetParallel asks a Manager for its lists from many goroutines at once, as the routes do for every list
// condition of every connection.
func BenchmarkGetParallel(b *testing.B) {
	m := New(nil, nil)
	defer m.Close()
	lists := map[string]List{}
	var names []string
	for i := range 16 {
		names = append(names, "list"+strconv.Itoa(i))
		lists[names[i]] = List{Entries: []string{"example" + strconv.Itoa(i) + ".com"}}
	}
	m.Configure(b.TempDir(), lists)
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			if m.Get(names[i&15]) == nil {
				b.Fatal("a list is missing")
			}
			i++
		}
	})
}
