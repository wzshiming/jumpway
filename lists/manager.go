package lists

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wzshiming/jumpway/route"
)

const (
	// DefaultInterval is how often a list of a URL is downloaded again when its source sets no interval.
	DefaultInterval = 24 * time.Hour
	// MinInterval is the shortest interval accepted, to keep the load on the servers of the lists low.
	MinInterval = time.Hour
	// maxSize is the most bytes a downloaded list may have; a longer one fails.
	maxSize = 64 << 20
)

// retryDelay is how long after a failed download the next one is tried, see Manager.retry.
const retryDelay = 5 * time.Minute

// Source is where a list comes from: Entries, and the content of File or of URL, at most one of the two.
type Source struct {
	// Entries are entries of FormatText.
	Entries []string
	// File is the path of a file to read, as it is: the caller resolves it.
	File string
	// URL is an http or https URL to download.
	URL string
	// Format names the format of File or URL; empty means FormatText.
	Format string
	// Options are the options of that format, which it defines, see Format.New.
	Options Options
	// Interval is how often URL is downloaded again; 0 means DefaultInterval.
	Interval time.Duration
	// Via names the way URL is downloaded through, which Transport carries; empty downloads it with the client of the
	// Manager. A list that changes its Via is another list, unlike one whose Transport changes where it dials.
	Via string
	// Transport, unless nil, carries the downloads of URL in place of the transport of the client of the Manager.
	Transport http.RoundTripper `json:"-"`
}

// Check reports why s is not the source of a list.
func (s Source) Check() error {
	switch {
	case s.File != "" && s.URL != "":
		return errors.New("file and url cannot both be set")
	case s.File == "" && s.URL == "" && len(s.Entries) == 0:
		return errors.New("has none of entries, file and url")
	case s.Interval != 0 && s.URL == "":
		return errors.New("update_interval is only used with url")
	case s.Interval < 0 || s.Interval != 0 && s.Interval < MinInterval:
		return fmt.Errorf("update_interval %s is shorter than %s", s.Interval, MinInterval)
	case s.Via != "" && s.URL == "":
		return errors.New("download_rule is only used with url")
	}
	if s.URL != "" && !strings.HasPrefix(s.URL, "http://") && !strings.HasPrefix(s.URL, "https://") {
		return fmt.Errorf("url %q is no http or https URL", s.URL)
	}
	if (s.Format != "" || len(s.Options) != 0) && s.File == "" && s.URL == "" {
		return errors.New("format and options are only used with file or url")
	}
	if _, err := newDecoder(s.Format, s.Options); err != nil {
		return err
	}
	var b route.SetBuilder
	for i, entry := range s.Entries {
		if addEntry(&b, entry) != nil {
			return fmt.Errorf("entries[%d] %q is no address, CIDR or domain", i, entry)
		}
	}
	return nil
}

// Status is the state of a list.
type Status struct {
	Name string `json:"name"`
	// Entries is the number of entries the list holds.
	Entries int `json:"entries"`
	// Skipped is the number of entries of its file or URL that could not be read.
	Skipped int `json:"skipped,omitempty"`
	// Updated is when its file was read or its URL downloaded; zero before the first time.
	Updated time.Time `json:"updated,omitzero"`
	// Error is why the last read or download failed; the list holds what it held before.
	Error string `json:"error,omitempty"`
	// Loading tells that its URL is being downloaded, or is about to be.
	Loading bool `json:"loading,omitempty"`
}

// Manager holds the lists of a config, see New. A nil Manager holds none, and takes none.
type Manager struct {
	// client downloads the lists.
	client *http.Client
	// log, unless nil, is told what becomes of each load of a list.
	log func(status Status)
	// retry is how long after a failed download the next one is tried, twice as long after each failure in a row and
	// never longer than the interval of the list.
	retry time.Duration

	mu     sync.Mutex
	lists  map[string]*list
	closed bool
	// downloads has the lock of each cache file, a channel of one slot held while it is downloaded: the lists of one
	// URL, as those that take different parts of one file by their options, share its download. A list waits for it
	// until its own downloads end, as a download has no time limit.
	downloads map[string]chan struct{}
}

// list is one list of a Manager.
type list struct {
	name string
	// key tells the source and the cache of the list apart from another's: a Configure with the same keeps the list.
	key    string
	source Source
	// decode reads the content of the file or the download of the list; nil for a format that cannot.
	decode Decoder
	// cache is the file the download of the list is kept in, which is that of every list of its URL.
	cache string
	// held is what the list holds, never nil.
	held atomic.Pointer[route.Condition]
	// stop ends the downloads of the list.
	stop context.CancelFunc
	// now asks for a download of the list at once, see Manager.Refresh.
	now chan struct{}
	// loading tells that a download of the list is under way or due.
	loading atomic.Bool

	mu     sync.Mutex
	status Status
}

// New returns a Manager without lists, which downloads with client, http.DefaultClient when nil, and tells log, unless
// nil, of every load.
func New(client *http.Client, log func(Status)) *Manager {
	if client == nil {
		client = http.DefaultClient
	}
	return &Manager{client: client, log: log, retry: retryDelay, lists: map[string]*list{}, downloads: map[string]chan struct{}{}}
}

// Get returns the list name as it is now, for the routes to match, see route.Env: nil for a name that is no list, and
// a list of its entries alone for one whose file or download was not read yet. It is a *route.Set unless its format
// made it something else.
func (m *Manager) Get(name string) route.Condition {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	l := m.lists[name]
	m.mu.Unlock()
	if l == nil {
		return nil
	}
	return *l.held.Load()
}

// Status returns the state of every list, sorted by name.
func (m *Manager) Status() []Status {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	lists := slices.Collect(maps.Values(m.lists))
	m.mu.Unlock()
	statuses := make([]Status, 0, len(lists))
	for _, l := range lists {
		l.mu.Lock()
		status := l.status
		l.mu.Unlock()
		status.Loading = l.loading.Load()
		statuses = append(statuses, status)
	}
	slices.SortFunc(statuses, func(a, b Status) int { return strings.Compare(a.Name, b.Name) })
	return statuses
}

// Configure makes sources, by name, the lists of m, their downloads kept in cacheDir. A list whose source did not
// change keeps what it holds and its downloads; its file is read again. The files are read, and the downloads kept
// from before, before it returns, so that the lists hold them at once; what is to be downloaded is in the background,
// and the list holds its Entries alone until then.
func (m *Manager) Configure(cacheDir string, sources map[string]Source) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	for name, l := range m.lists {
		if _, ok := sources[name]; !ok {
			l.stop()
			delete(m.lists, name)
		}
	}
	for name, source := range sources {
		key, _ := json.Marshal(struct {
			Source Source
			Dir    string
		}{source, cacheDir})
		if l, ok := m.lists[name]; ok {
			if l.key == string(key) {
				if source.File != "" {
					m.readFile(l)
				}
				continue
			}
			l.stop()
		}
		ctx, stop := context.WithCancel(context.Background())
		l := &list{name: name, key: string(key), source: source, stop: stop, now: make(chan struct{}, 1), status: Status{Name: name, Entries: len(source.Entries)}}
		held, _, _, _ := l.build(nil)
		l.held.Store(&held)
		m.lists[name] = l
		decode, err := newDecoder(source.Format, source.Options)
		if err != nil {
			// What Source.Check refuses: the list holds its entries alone.
			_ = m.load(l, nil, time.Time{}, err)
			continue
		}
		l.decode = decode
		switch {
		case source.File != "":
			m.readFile(l)
		case source.URL != "":
			sum := sha256.Sum256([]byte(source.URL))
			l.cache = filepath.Join(cacheDir, hex.EncodeToString(sum[:16]))
			if m.downloads[l.cache] == nil {
				m.downloads[l.cache] = make(chan struct{}, 1)
			}
			held, _ := m.readCache(l)
			l.loading.Store(held.IsZero() || !time.Now().Before(l.due(held)))
			go m.download(ctx, l, m.downloads[l.cache], held)
		}
	}
}

// Close ends the downloads of m, which then holds its lists as they are and takes no other.
func (m *Manager) Close() {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	for _, l := range m.lists {
		l.stop()
	}
}

// Refresh loads the list name again now rather than when it is due: its file is read before Refresh returns, and its
// URL is downloaded in the background, see Status.Loading. A list of entries alone has nothing to load.
func (m *Manager) Refresh(name string) error {
	if m == nil {
		return fmt.Errorf("list %q not found", name)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.lists[name]
	if l == nil || m.closed {
		return fmt.Errorf("list %q not found", name)
	}
	switch {
	case l.decode == nil:
	case l.source.File != "":
		m.readFile(l)
	case l.source.URL != "":
		l.loading.Store(true)
		select {
		case l.now <- struct{}{}:
		default:
		}
	}
	return nil
}

// interval is how often the URL of l is downloaded again.
func (l *list) interval() time.Duration {
	if l.source.Interval == 0 {
		return DefaultInterval
	}
	return l.source.Interval
}

// due is when the URL of l is downloaded next after the download made at held: now without one.
func (l *list) due(held time.Time) time.Time {
	if held.IsZero() {
		return time.Now()
	}
	return held.Add(l.interval())
}

// build returns what l holds with content, the entries of its source and what its format reads of content, with how
// many entries of content were read and how many could not be; a nil content has none.
func (l *list) build(content []byte) (held route.Condition, read, skipped int, err error) {
	var b Builder
	for _, entry := range l.source.Entries {
		_ = addEntry(&b.set, entry)
	}
	if content != nil {
		if err := l.decodeInto(content, &b); err != nil {
			return nil, b.read, b.skipped, err
		}
	}
	return b.build(), b.read, b.skipped, nil
}

// decodeInto decodes content into b by the format of l. What a format cannot bear of a content, which anyone may
// serve, fails the load, not the process.
func (l *list) decodeInto(content []byte, b *Builder) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("the format failed on the content: %v", recovered)
		}
	}()
	return l.decode(bytes.NewReader(content), b)
}

// load makes content, read at updated, what l holds besides its entries; a content that cannot be read, or err, why it
// could not be got, leaves l as it is but for its status.
func (m *Manager) load(l *list, content []byte, updated time.Time, err error) error {
	var held route.Condition
	read, skipped := 0, 0
	if err == nil {
		held, read, skipped, err = l.build(content)
	}
	if err == nil && read == 0 && len(bytes.TrimSpace(content)) != 0 && skipped != 0 {
		// As the page of an error served in place of the list.
		err = errors.New("holds no entry that could be read")
	}
	l.mu.Lock()
	if err != nil {
		l.status.Error = err.Error()
	} else {
		l.held.Store(&held)
		l.status = Status{Name: l.name, Entries: len(l.source.Entries) + read, Skipped: skipped, Updated: updated}
	}
	status := l.status
	l.mu.Unlock()
	if m.log != nil {
		m.log(status)
	}
	return err
}

// readFile reads the file of l into it.
func (m *Manager) readFile(l *list) {
	content, err := os.ReadFile(l.source.File)
	if err == nil && len(content) > maxSize {
		err = fmt.Errorf("%s is longer than %d bytes", l.source.File, maxSize)
	}
	_ = m.load(l, content, time.Now(), err)
}

// readCache loads into l the download kept of its URL, and returns when it was made, zero when none is kept, and why
// what is kept could not be loaded.
func (m *Manager) readCache(l *list) (time.Time, error) {
	info, err := os.Stat(l.cache)
	if err != nil {
		return time.Time{}, err
	}
	content, err := os.ReadFile(l.cache)
	if err != nil {
		return time.Time{}, err
	}
	return info.ModTime(), m.load(l, content, info.ModTime(), nil)
}

// download keeps l no older than its interval, until ctx ends: it loads a download of its URL whenever the interval
// passed since the last it loaded or could not read, which was made at held, zero without one, and whenever Refresh
// asks. downloading is the lock of its cache.
func (m *Manager) download(ctx context.Context, l *list, downloading chan struct{}, held time.Time) {
	interval := l.interval()
	next := l.due(held)
	failures := 0
	for {
		// The download another list of the URL made meanwhile serves a download that is due, not one asked for.
		fresh := interval
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-l.now:
			timer.Stop()
			fresh = 0
		case <-timer.C:
		}
		l.loading.Store(true)
		updated, err := m.refresh(ctx, l, downloading, held, fresh)
		if ctx.Err() != nil {
			return
		}
		// Unless Refresh asked for another meanwhile.
		l.loading.Store(len(l.now) != 0)
		if !updated.IsZero() {
			held = updated
		}
		if err != nil {
			// A server that is down for a moment is asked again soon, and a list that cannot be read, as one whose
			// options name what its file does not hold, does not download the file over and over.
			next = time.Now().Add(min(m.retry<<min(failures, 16), interval))
			failures++
			continue
		}
		failures, next = 0, updated.Add(interval)
	}
}

// refresh loads into l a download of its URL younger than fresh, and returns when it was made: the one another list
// of the URL kept since held, or else a new one. A download that is kept was read by a list, so that one l cannot read
// is not downloaded again for it: the time is returned with the error.
func (m *Manager) refresh(ctx context.Context, l *list, downloading chan struct{}, held time.Time, fresh time.Duration) (time.Time, error) {
	select {
	case downloading <- struct{}{}:
	case <-ctx.Done():
		return time.Time{}, ctx.Err()
	}
	defer func() { <-downloading }()
	if ctx.Err() != nil {
		return time.Time{}, ctx.Err()
	}
	if info, err := os.Stat(l.cache); err == nil && info.ModTime().After(held) && time.Since(info.ModTime()) < fresh {
		if updated, err := m.readCache(l); !updated.IsZero() {
			return updated, err
		}
	}
	if err := m.fetch(ctx, l); err != nil {
		return time.Time{}, err
	}
	// Not before the download was kept, which is not to be taken for another's later.
	return time.Now(), nil
}

// fetch downloads l into it and into its cache. It sets no time limit, the body included, as a long list over a slow
// way takes what it takes: ctx alone, which ends with the list, ends it.
func (m *Manager) fetch(ctx context.Context, l *list) error {
	content, err := m.get(ctx, l.source)
	if ctx.Err() != nil {
		// The list was dropped or changed meanwhile: its status is no longer anyone's.
		return ctx.Err()
	}
	if err := m.load(l, content, time.Now(), err); err != nil {
		return err
	}
	// A cache that cannot be written costs the next start a download, no more.
	if err := writeFile(l.cache, content); err != nil && m.log != nil {
		m.log(Status{Name: l.name, Error: fmt.Sprintf("keep the download: %v", err)})
	}
	return nil
}

// get returns the body of the URL of source, at most maxSize bytes of it, downloaded over its Transport if it has one.
func (m *Manager) get(ctx context.Context, source Source) ([]byte, error) {
	url := source.URL
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	client := m.client
	if source.Transport != nil {
		via := *client
		via.Transport = source.Transport
		client = &via
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %s for %s", resp.Status, url)
	}
	content, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err != nil {
		return nil, err
	}
	if len(content) > maxSize {
		return nil, fmt.Errorf("%s is longer than %d bytes", url, maxSize)
	}
	return content, nil
}

// writeFile replaces the file at path with content at once, through a temporary file of its directory.
func writeFile(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
