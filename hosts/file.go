package hosts

import (
	"bufio"
	"errors"
	"io"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"
)

// Parse reads a hosts file: each line an address and the names it maps to that address, apart by spaces or tabs, as
// 127.0.0.1 localhost, "#" starting a comment to the end of the line. A name maps to the addresses of every line it is
// on, in their order, and an address back to the first name of the first line it is on. A line whose address does not
// parse, or has a zone, as fe80::1%lo0, is left out, and so is a name with "*", which a hosts file does not match as a
// pattern. Parse fails only when r does.
func Parse(r io.Reader) (*Table, error) {
	table, _, err := ParseCounted(r)
	return table, err
}

// ParseCounted reads a hosts file as Parse does, and also returns how many of its lines were left out: those with more
// than a comment that map no name.
func ParseCounted(r io.Reader) (table *Table, skipped int, err error) {
	var entries []Entry
	reader := bufio.NewReader(r)
	for first := true; ; first = false {
		line, err := reader.ReadString('\n')
		if first {
			line = strings.TrimPrefix(line, "\ufeff")
		}
		if entry, ok := parseLine(line); ok {
			entries = append(entries, entry...)
		} else if text, _, _ := strings.Cut(line, "#"); strings.TrimSpace(text) != "" {
			skipped++
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, skipped, err
		}
	}
	return New(entries), skipped, nil
}

// parseLine returns the entries of a line of a hosts file, one per name, and whether it has any.
func parseLine(line string) ([]Entry, bool) {
	if comment := strings.IndexByte(line, '#'); comment >= 0 {
		line = line[:comment]
	}
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return nil, false
	}
	addr, err := netip.ParseAddr(fields[0])
	if err != nil || addr.Zone() != "" {
		return nil, false
	}
	var entries []Entry
	for _, name := range fields[1:] {
		if name = Normalize(name); name != "" && !strings.Contains(name, "*") {
			entries = append(entries, Entry{Domain: name, Addresses: []netip.Addr{addr}})
		}
	}
	return entries, len(entries) != 0
}

// CheckInterval is how often at most a File looks whether its file changed.
const CheckInterval = 5 * time.Second

// File is the Table of a hosts file, see Parse, read again when the file changes: once at least CheckInterval passed
// since it last looked, a lookup looks at the modification time and the size of the file and reads it again when
// either changed. A file that cannot be read maps nothing until it can. A File is safe for concurrent use.
type File struct {
	path string
	// onError, unless nil, is called with the error of a read that failed, see NewFile.
	onError func(error)

	mu sync.Mutex
	// checked is when the file was last looked at; zero until it is.
	checked time.Time
	// modTime and size are those of the file as it was read; read tells it was.
	modTime time.Time
	size    int64
	read    bool
	table   *Table
	// failed is the error of the last read, which was reported; "" once a read succeeds.
	failed string
}

// NewFile returns the File of the hosts file at path, which it reads at the first lookup or Refresh. onError, unless
// nil, is called by a lookup with the error of a read that failed, as of a file that is not there, unless the read
// before failed with the same error; it is called from the goroutine of the lookup, which waits for it.
func NewFile(path string, onError func(error)) *File {
	return &File{path: path, onError: onError}
}

// Path is the path of the hosts file of f.
func (f *File) Path() string { return f.path }

// Lookup returns the addresses of domain in the file.
func (f *File) Lookup(domain string) ([]netip.Addr, bool) { return f.current().Lookup(domain) }

// Name returns the first name of addr in the file.
func (f *File) Name(addr netip.Addr) (string, bool) { return f.current().Name(addr) }

// Refresh looks at the file now, whenever it last did, and reads it again if it changed; it returns the error of a
// read that failed, which it leaves to its caller to report: the lookups report it no more until a read fails with
// another one.
func (f *File) Refresh() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, err := f.refresh(time.Now())
	return err
}

// current returns the Table of the file, read again if it changed, see File.
func (f *File) current() *Table {
	f.mu.Lock()
	var report error
	if now := time.Now(); f.checked.IsZero() || now.Sub(f.checked) >= CheckInterval || now.Before(f.checked) {
		if changed, err := f.refresh(now); changed {
			report = err
		}
	}
	table := f.table
	f.mu.Unlock()
	if report != nil && f.onError != nil {
		f.onError(report)
	}
	return table
}

// refresh looks at the file at now, and reads it again if it changed since it was read; it returns the error of a
// read that failed, and whether that error is another than the one of the read before. f is locked.
func (f *File) refresh(now time.Time) (changed bool, err error) {
	f.checked = now
	info, err := os.Stat(f.path)
	if err == nil && f.read && info.ModTime().Equal(f.modTime) && info.Size() == f.size {
		return false, nil
	}
	var table *Table
	if err == nil {
		table, err = ReadFile(f.path)
	}
	if err != nil {
		f.table, f.read = nil, false
		changed = f.failed != err.Error()
		f.failed = err.Error()
		return changed, err
	}
	f.table, f.read, f.failed = table, true, ""
	f.modTime, f.size = info.ModTime(), info.Size()
	return false, nil
}

// ReadFile reads the hosts file at path, see Parse.
func ReadFile(path string) (*Table, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return Parse(file)
}
