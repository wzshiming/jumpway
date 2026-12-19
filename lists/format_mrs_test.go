package lists

import (
	"bytes"
	"encoding/binary"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

// encodeMRS writes a .mrs of the behavior kind as mihomo does, of the domains or of the ranges of addresses, each
// written first-last.
func encodeMRS(t *testing.T, kind byte, entries []string) string {
	t.Helper()
	var body bytes.Buffer
	body.Write(mrsMagic)
	body.WriteByte(kind)
	write := func(v any) {
		if err := binary.Write(&body, binary.BigEndian, v); err != nil {
			t.Fatal(err)
		}
	}
	write(int64(len(entries)))
	write(int64(3))
	body.WriteString("xyz")
	body.WriteByte(1)
	switch kind {
	case mrsDomain:
		// The trie of mihomo, of the domains from their end, sorted, walked by levels.
		keys := make([]string, 0, len(entries))
		for _, entry := range entries {
			key := []byte(entry)
			slices.Reverse(key)
			keys = append(keys, string(key))
		}
		slices.Sort(keys)
		var leaves, labelBits []uint64
		var labels []byte
		set := func(bits *[]uint64, i int) {
			for i>>6 >= len(*bits) {
				*bits = append(*bits, 0)
			}
			(*bits)[i>>6] |= 1 << (i & 63)
		}
		type elt struct{ s, e, col int }
		queue, bit := []elt{{0, len(keys), 0}}, 0
		for i := 0; i < len(queue); i++ {
			e := queue[i]
			if e.col == len(keys[e.s]) {
				e.s++
				set(&leaves, i)
			}
			for j := e.s; j < e.e; {
				from := j
				for ; j < e.e && keys[j][e.col] == keys[from][e.col]; j++ {
				}
				queue = append(queue, elt{from, j, e.col + 1})
				labels = append(labels, keys[from][e.col])
				bit++
			}
			set(&labelBits, bit)
			bit++
		}
		for _, bits := range [][]uint64{leaves, labelBits} {
			write(int64(len(bits)))
			for _, word := range bits {
				write(word)
			}
		}
		write(int64(len(labels)))
		body.Write(labels)
	case mrsIPCIDR:
		write(int64(len(entries)))
		for _, entry := range entries {
			first, last, _ := strings.Cut(entry, "-")
			write(netip.MustParseAddr(first).As16())
			write(netip.MustParseAddr(last).As16())
		}
	}
	var out bytes.Buffer
	encoder, err := zstd.NewWriter(&out)
	if err != nil {
		t.Fatal(err)
	}
	encoder.Write(body.Bytes())
	encoder.Close()
	return out.String()
}

func TestDecodeMRS(t *testing.T) {
	// As mihomo writes +.both.example: with both.example.
	b, list := decodeWith(t, FormatClash, nil, encodeMRS(t, mrsDomain, []string{
		"exact.example", "+.both.example", "both.example", "*.one.example", "a.b", "+.under.example",
	}))
	if want := (tally{read: 5}); b.tally != want {
		t.Fatalf("counted %+v, want %+v", b.tally, want)
	}
	holds(t, list, map[string]bool{
		"exact.example": true, "x.exact.example": false,
		"both.example": true, "a.b.both.example": true,
		"x.one.example": true, "x.y.one.example": false, "one.example": false,
		"a.b": true, "b": false, "other.example": false,
		// As mihomo writes .under.example: +.under.example alone.
		"under.example": false, "a.under.example": true,
	})

	b, list = decodeWith(t, FormatClash, Options{"behavior": {"ipcidr"}}, encodeMRS(t, mrsIPCIDR, []string{
		"::ffff:192.0.2.0-::ffff:192.0.2.255", "::ffff:198.51.100.3-::ffff:198.51.100.9", "2001:db8::-2001:db8::ffff",
	}))
	if want := (tally{read: 3}); b.tally != want {
		t.Fatalf("counted %+v, want %+v", b.tally, want)
	}
	holds(t, list, map[string]bool{
		"192.0.2.0": true, "192.0.2.255": true, "192.0.3.0": false,
		"198.51.100.2": false, "198.51.100.3": true, "198.51.100.9": true, "198.51.100.10": false,
		"2001:db8::1": true, "2001:db8::1:0": false,
	})

	// A .mrs of another behavior than the one asked, and one that is cut short, are refused.
	for _, content := range []string{
		encodeMRS(t, mrsDomain, []string{"a.example"}),
		encodeMRS(t, mrsDomain, []string{"a.example"})[:20],
	} {
		var b Builder
		if err := decodeClash(strings.NewReader(content), &b, clashIPCIDR); err == nil {
			t.Error("a .mrs that is not of the behavior ipcidr, or whole, was read")
		}
	}
}

// What a .mrs, which anyone may serve, holds is bounded before it is read.
func TestDecodeMRSBounds(t *testing.T) {
	var b Builder
	if err := decodeClash(strings.NewReader(encodeMRS(t, mrsDomain, []string{strings.Repeat("a", 300)})), &b, ""); err == nil {
		t.Error("a .mrs of a domain longer than any was read")
	}
	// A bitmap of 2^24 words of zeros: a few kilobytes compressed, more than a list may be decompressed.
	var body bytes.Buffer
	body.Write(mrsMagic)
	body.WriteByte(mrsDomain)
	binary.Write(&body, binary.BigEndian, [2]int64{1, 0})
	body.WriteByte(1)
	binary.Write(&body, binary.BigEndian, int64(1<<24))
	body.Write(make([]byte, 8<<24))
	var out bytes.Buffer
	encoder, _ := zstd.NewWriter(&out)
	encoder.Write(body.Bytes())
	encoder.Close()
	if err := decodeClash(strings.NewReader(out.String()), &b, ""); err == nil {
		t.Errorf("a .mrs that decompresses to more than a list may be was read: %v", err)
	}
}

func TestRangePrefixes(t *testing.T) {
	for _, tt := range []struct {
		first, last string
		want        []string
	}{
		{"10.0.0.0", "10.255.255.255", []string{"10.0.0.0/8"}},
		{"10.0.0.1", "10.0.0.6", []string{"10.0.0.1/32", "10.0.0.2/31", "10.0.0.4/31", "10.0.0.6/32"}},
		{"0.0.0.0", "255.255.255.255", []string{"0.0.0.0/0"}},
		{"::", "::1", []string{"::/127"}},
	} {
		prefixes, err := rangePrefixes(netip.MustParseAddr(tt.first), netip.MustParseAddr(tt.last))
		var got []string
		for _, prefix := range prefixes {
			got = append(got, prefix.String())
		}
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("rangePrefixes(%s, %s) = %v, %v, want %v", tt.first, tt.last, got, err, tt.want)
		}
	}
	if _, err := rangePrefixes(netip.MustParseAddr("10.0.0.2"), netip.MustParseAddr("10.0.0.1")); err == nil {
		t.Error("a range that ends before it starts was taken")
	}
}
