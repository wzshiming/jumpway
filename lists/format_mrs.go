package lists

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"strings"

	"github.com/klauspost/compress/zstd"
)

// zstdMagic starts a frame of Zstandard, which a binary provider of mihomo, .mrs, is.
var zstdMagic = []byte{0x28, 0xb5, 0x2f, 0xfd}

// mrsMagic starts what a .mrs holds, once it is decompressed: "MRS" and the version 1.
var mrsMagic = []byte{'M', 'R', 'S', 1}

// The behaviors a .mrs is of, as mihomo numbers them.
const (
	mrsDomain = 0
	mrsIPCIDR = 1
)

// A .mrs is what anyone may serve: what it decompresses to, a length it gives and the bytes of the domains it holds
// are bounded before they are read.
const (
	// mrsMaxSize is the most bytes a .mrs may decompress to, as many as a list may download.
	mrsMaxSize = maxSize
	// mrsMaxLen is the longest length it may give.
	mrsMaxLen = mrsMaxSize
	// mrsMaxDomains is the most bytes of domains its trie may hold, a few times the size of a list.
	mrsMaxDomains = 4 * maxSize
	// mrsMaxDepth is the longest a domain may be.
	mrsMaxDepth = 253
)

// decodeMRS reads a binary provider of mihomo, .mrs, of the behavior domain or ipcidr, compressed with Zstandard:
// "MRS" and its version, 1; a byte of its behavior; the number of its entries and the length of more it holds, which
// is skipped, each an int64 in big-endian; and then
//
//   - domain: a byte of version, 1, and the trie of the domains, each written from its end, as Clash writes it, but
//     +.example.com with example.com for the first and alone for .example.com; as a succinct trie of
//     LOUDS: the bits of the nodes that end a domain, those of the labels of each node, its children and a 1 after
//     them, and the labels, each a length and as many uint64 or bytes;
//   - ipcidr: a byte of version, 1, and its ranges of addresses: their number and of each the first and the last
//     address, of 16 bytes, an address of IPv4 mapped into IPv6.
//
// Each domain is read as an entry of the behavior domain, see addClashDomain, and each range as the networks it is.
func decodeMRS(content []byte, b *Builder, behavior string) (err error) {
	decoder, err := zstd.NewReader(bytes.NewReader(content), zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(1<<30))
	if err != nil {
		return err
	}
	defer decoder.Close()
	limited := &io.LimitedReader{R: decoder, N: mrsMaxSize + 1}
	r := bufio.NewReader(limited)
	defer func() {
		if limited.N <= 0 {
			err = fmt.Errorf("decompresses to more than %d bytes", mrsMaxSize)
		}
	}()
	head := make([]byte, len(mrsMagic)+1)
	if _, err := io.ReadFull(r, head); err != nil {
		return fmt.Errorf("is no .mrs provider: %w", err)
	}
	if !bytes.Equal(head[:len(mrsMagic)], mrsMagic) {
		return errors.New("is compressed, but no .mrs provider of version 1")
	}
	kind := head[len(mrsMagic)]
	switch {
	case kind == mrsDomain && (behavior == "" || behavior == clashDomain):
	case kind == mrsIPCIDR && (behavior == "" || behavior == clashIPCIDR):
	default:
		return fmt.Errorf("is a .mrs provider of the behavior %d, not %q", kind, behavior)
	}
	var count, extra int64
	if err := binary.Read(r, binary.BigEndian, &count); err != nil {
		return err
	}
	if err := binary.Read(r, binary.BigEndian, &extra); err != nil {
		return err
	}
	if extra < 0 || extra > mrsMaxLen {
		return fmt.Errorf("has more of %d bytes", extra)
	}
	if _, err := io.CopyN(io.Discard, r, extra); err != nil {
		return err
	}
	version, err := r.ReadByte()
	if err != nil {
		return err
	}
	if version != 1 {
		return fmt.Errorf("holds its entries in the version %d, not 1", version)
	}
	if kind == mrsIPCIDR {
		return decodeMRSRanges(r, b)
	}
	return decodeMRSDomains(r, b)
}

// mrsLen reads a length of a .mrs.
func mrsLen(r io.Reader) (int, error) {
	var n int64
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return 0, err
	}
	if n < 0 || n > mrsMaxLen {
		return 0, fmt.Errorf("gives the length %d", n)
	}
	return int(n), nil
}

// mrsBits reads a bitmap of a .mrs: its length in uint64 and those, the bit i of which is that of i&63 of the uint64
// i>>6.
func mrsBits(r io.Reader) ([]uint64, error) {
	n, err := mrsLen(r)
	if err != nil {
		return nil, err
	}
	if n > mrsMaxLen/8 {
		return nil, fmt.Errorf("gives the length %d of a bitmap", n)
	}
	var words []uint64
	for range n {
		var word uint64
		if err := binary.Read(r, binary.BigEndian, &word); err != nil {
			return nil, err
		}
		words = append(words, word)
	}
	return words, nil
}

func bitOf(words []uint64, i int) bool {
	return i>>6 < len(words) && words[i>>6]&(1<<(i&63)) != 0
}

// decodeMRSDomains reads the trie of the domains of a .mrs, its nodes in the order of a walk by levels: the labels of
// node i, each a 0 of the bitmap of the labels, are those to its children, the nodes after the last one so far, and a
// 1 ends them. The domain of a node that ends one is the labels from the root to it, in the other order.
func decodeMRSDomains(r io.Reader, b *Builder) error {
	leaves, err := mrsBits(r)
	if err != nil {
		return err
	}
	labelBits, err := mrsBits(r)
	if err != nil {
		return err
	}
	n, err := mrsLen(r)
	if err != nil {
		return err
	}
	labels := make([]byte, 0, min(n, 1<<20))
	for len(labels) < n {
		chunk := make([]byte, min(n-len(labels), 1<<20))
		if _, err := io.ReadFull(r, chunk); err != nil {
			return err
		}
		labels = append(labels, chunk...)
	}
	// Of each node, its parent, the label to it and how deep it is; the root is node 0.
	parents, edges, depths := []int32{-1}, []byte{0}, []uint8{0}
	label, size := 0, 0
	for node, bit := 0, 0; node < len(parents); node++ {
		for ; !bitOf(labelBits, bit); bit++ {
			if bit >= len(labelBits)*64 || label >= len(labels) {
				return errors.New("ends inside its trie of domains")
			}
			if depths[node] >= mrsMaxDepth {
				return fmt.Errorf("holds a domain longer than %d bytes", mrsMaxDepth)
			}
			parents = append(parents, int32(node))
			edges = append(edges, labels[label])
			depths = append(depths, depths[node]+1)
			label++
		}
		bit++
		if bitOf(leaves, node) {
			if size += int(depths[node]); size > mrsMaxDomains {
				return fmt.Errorf("holds more than %d bytes of domains", mrsMaxDomains)
			}
		}
	}
	var domains []string
	var reversed []byte
	for node := range parents {
		if !bitOf(leaves, node) {
			continue
		}
		reversed = reversed[:0]
		for at := node; at > 0; at = int(parents[at]) {
			reversed = append(reversed, edges[at])
		}
		// The labels from the node to the root are the domain from its start.
		domains = append(domains, string(reversed))
	}
	// mihomo keeps an entry +.example.com as example.com and +.example.com, and .example.com, of the domains under
	// it alone, as +.example.com without example.com.
	held := make(map[string]bool, len(domains))
	for _, domain := range domains {
		held[domain] = true
	}
	for _, domain := range domains {
		if under, ok := strings.CutPrefix(domain, "+."); ok && !held[under] {
			domain = "." + under
		} else if !ok && held["+."+domain] {
			// Read with its +.example.com.
			continue
		}
		b.Entry(addClashDomain(b.Set().Domains(), domain))
	}
	return nil
}

// decodeMRSRanges reads the ranges of addresses of a .mrs.
func decodeMRSRanges(r io.Reader, b *Builder) error {
	n, err := mrsLen(r)
	if err != nil {
		return err
	}
	for range n {
		var from, to [16]byte
		if err := binary.Read(r, binary.BigEndian, &from); err != nil {
			return err
		}
		if err := binary.Read(r, binary.BigEndian, &to); err != nil {
			return err
		}
		prefixes, err := rangePrefixes(netip.AddrFrom16(from).Unmap(), netip.AddrFrom16(to).Unmap())
		if !b.Entry(err) {
			continue
		}
		for _, prefix := range prefixes {
			if err := b.Set().AddPrefix(prefix); err != nil {
				return err
			}
		}
	}
	return nil
}

// rangePrefixes returns the networks that are the addresses from first to last.
func rangePrefixes(first, last netip.Addr) ([]netip.Prefix, error) {
	if first.Is4() != last.Is4() || last.Less(first) {
		return nil, fmt.Errorf("%s-%s is no range of addresses", first, last)
	}
	var prefixes []netip.Prefix
	for {
		// The widest network that starts at first and ends at last or before it.
		bits := first.BitLen()
		for bits > 0 {
			wider := netip.PrefixFrom(first, bits-1)
			if wider.Masked().Addr() != first || lastOf(wider).Compare(last) > 0 {
				break
			}
			bits--
		}
		prefix := netip.PrefixFrom(first, bits)
		prefixes = append(prefixes, prefix)
		end := lastOf(prefix)
		if end == last {
			return prefixes, nil
		}
		first = end.Next()
	}
}

// lastOf returns the last address of prefix.
func lastOf(prefix netip.Prefix) netip.Addr {
	addr := prefix.Addr().As16()
	bits := prefix.Bits()
	if prefix.Addr().Is4() {
		bits += 96
	}
	for i := bits; i < 128; i++ {
		addr[i/8] |= 0x80 >> (i % 8)
	}
	last := netip.AddrFrom16(addr)
	if prefix.Addr().Is4() {
		return last.Unmap()
	}
	return last
}
