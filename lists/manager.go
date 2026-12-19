package lists

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/wzshiming/jumpway/hosts"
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

const (
	// fetchTimeout bounds a download, its body included.
	fetchTimeout = time.Minute
	// retryDelay is how long after a failed download the next one is tried, see Manager.retry.
	retryDelay = 5 * time.Minute
)

// List is a list: Entries, and what each of its Sources holds, so that one list can gather the rules of one kind from
// several places.
type List struct {
	// Entries are entries of FormatText; one that starts with "!" is an exception, which no source holds either.
	Entries []string
	// Sources are the files and URLs of the list.
	Sources []Source
}

// Source is a file or a URL of a list: exactly one of the two, in a format.
type Source struct {
	// File is the path of a file to read, as it is: the caller resolves it.
	File string
	// URL is an http or https URL to download.
	URL string
	// Format names the format of File or URL; empty tells it by the content, see FormatAuto.
	Format string
	// Options are the options of that format, which it defines, see Format.New.
	Options Options
	// Interval is how often URL is downloaded again; 0 means DefaultInterval.
	Interval time.Duration
	// Via names the transport URL is downloaded through, which the Manager is told of, see Manager.Via; empty
	// downloads it with the client of the Manager.
	Via string
}

// Check reports why l is no list.
func (l List) Check() error {
	if len(l.Entries) == 0 && len(l.Sources) == 0 {
		return errors.New("has neither entries nor sources")
	}
	for i, entry := range l.Entries {
		var b Builder
		if !b.Text(entry) {
			return fmt.Errorf("entries[%d] %q is no address, CIDR or domain", i, entry)
		}
	}
	for i, source := range l.Sources {
		if err := source.Check(); err != nil {
			return fmt.Errorf("sources[%d] %w", i, err)
		}
	}
	return nil
}

// Check reports why s is not a source of a list.
func (s Source) Check() error {
	switch {
	case s.File != "" && s.URL != "":
		return errors.New("file and url cannot both be set")
	case s.File == "" && s.URL == "":
		return errors.New("has neither file nor url")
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
	_, err := newDecoder(s.Format, s.Options)
	return err
}

// Status is the state of a list.
type Status struct {
	Name string `json:"name"`
	// Entries is the number of entries the list holds: its own and those read of its sources.
	Entries int `json:"entries"`
	// Sources are the states of its sources, in their order.
	Sources []SourceStatus `json:"sources,omitempty"`
}

// SourceStatus is the state of a source of a list.
type SourceStatus struct {
	// Entries is the number of entries read of it.
	Entries int `json:"entries"`
	// Ignored is the number of its entries that are well written but tell what a connection is not matched by, as the
	// rules of a blocker that hide a part of a page, and are left out.
	Ignored int `json:"ignored,omitempty"`
	// Skipped is the number of its entries that could not be read.
	Skipped int `json:"skipped,omitempty"`
	// Format is the format it was read in, which it told when its source names none.
	Format string `json:"format,omitempty"`
	// Updated is when its file was read or its URL downloaded; zero before the first time.
	Updated time.Time `json:"updated,omitzero"`
	// Error is why the last read or download failed; the source holds what it held before.
	Error string `json:"error,omitempty"`
	// Loading tells that its URL is being downloaded, or is about to be.
	Loading bool `json:"loading,omitempty"`
}

// Manager holds the lists of a config, see New. A nil Manager holds none, and takes none.
type Manager struct {
	// client downloads the lists.
	client *http.Client
	// via, unless nil, is the transport a list downloads through by the name of its Source.Via, nil for none.
	via atomic.Pointer[func(name string) http.RoundTripper]
	// log, unless nil, is told what becomes of each load of a source of a list, by the name of the list and the index
	// of the source.
	log func(name string, source int, status SourceStatus)
	// retry is how long after a failed download the next one is tried, twice as long after each failure in a row and
	// never longer than the interval of the source.
	retry time.Duration
	// hosts tells that the lists are hosts files, see NewHosts.
	hosts bool
	// detected, unless nil, is told the format the content of a source that names none was told to be, see OnDetect.
	detected atomic.Pointer[func(name string, index int, source Source, format string)]

	mu     sync.Mutex
	lists  map[string]*list
	closed bool
	// downloads has the lock of each cache file, held while it is downloaded: the sources of one URL, as those that
	// take different parts of one file by their options, share its download.
	downloads map[string]*sync.Mutex
}

// list is one list of a Manager.
type list struct {
	name string
	// key tells the list and its caches apart from another: a Configure with the same keeps the list.
	key string
	// entries are what its Entries hold, and except what they except, nil for none.
	entries route.Condition
	except  route.Condition
	count   int
	sources []*source
	// held is what the list holds, never nil.
	held atomic.Pointer[route.Condition]
	// hosts are the hosts files of its sources, in their order, of a list of NewHosts.
	hosts atomic.Pointer[hosts.Sources]
	// stop ends the downloads of the list.
	stop context.CancelFunc
	// composing guards held while it is put together of the sources.
	composing sync.Mutex
	// hostsFiles tells that the sources are hosts files, see NewHosts.
	hostsFiles bool
}

// source is a source of a list.
type source struct {
	list  *list
	index int
	Source
	// decode reads the content of the file or the download; nil for a format that cannot.
	decode Decoder
	// cache is the file the download is kept in, which is that of every source of its URL.
	cache string
	// held is what the source holds, nil until it is read, and table the same of a source of a hosts file.
	held  atomic.Pointer[holding]
	table atomic.Pointer[hosts.Table]
	// now asks for a download at once, see Manager.Refresh.
	now chan struct{}
	// loading tells that a download is under way or due.
	loading atomic.Bool
	// told tells that the format its content was told to be was told OnDetect, which it is once.
	told atomic.Bool

	mu     sync.Mutex
	status SourceStatus
}

// New returns a Manager without lists, which downloads with client, http.DefaultClient when nil, and tells log, unless
// nil, of every load of a source.
func New(client *http.Client, log func(name string, source int, status SourceStatus)) *Manager {
	if client == nil {
		client = http.DefaultClient
	}
	return &Manager{client: client, log: log, retry: retryDelay, lists: map[string]*list{}, downloads: map[string]*sync.Mutex{}}
}

// OnDetect has detected told, once for each source configured, and again after each Configure, the format the
// content of a source that names none, or FormatAuto, was first read in, of a content that held an entry: the name of its list, its index there, the source as configured, and the format. It
// is called while m is locked, maybe, and must not call m. It is not called for hosts files.
func (m *Manager) OnDetect(detected func(name string, index int, source Source, format string)) {
	if m == nil {
		return
	}
	m.detected.Store(&detected)
}

// Get returns the list name as it is now, for the routes to match, see route.Env: nil for a name that is no list, and
// a list of its entries alone for one whose sources were not read yet. It is a *route.Set when its one part is.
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
		status := Status{Name: l.name, Entries: l.count}
		for _, s := range l.sources {
			s.mu.Lock()
			source := s.status
			s.mu.Unlock()
			source.Loading = s.loading.Load()
			status.Entries += source.Entries
			status.Sources = append(status.Sources, source)
		}
		statuses = append(statuses, status)
	}
	slices.SortFunc(statuses, func(a, b Status) int { return strings.Compare(a.Name, b.Name) })
	return statuses
}

// Via has the sources that name a Via download through the transport transport returns for that name; one for which
// it returns nil fails to download. Call it before Configure.
func (m *Manager) Via(transport func(name string) http.RoundTripper) {
	if m != nil {
		m.via.Store(&transport)
	}
}

// Configure makes lists, by name, the lists of m, their downloads kept in cacheDir. A list that did not change keeps
// what it holds and its downloads; its files are read again. The files are read, and the downloads kept from before,
// before it returns, so that the lists hold them at once; what is to be downloaded is in the background, and a source
// holds nothing until then.
func (m *Manager) Configure(cacheDir string, lists map[string]List) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	for name, l := range m.lists {
		if _, ok := lists[name]; !ok {
			l.stop()
			delete(m.lists, name)
		}
	}
	for name, config := range lists {
		key, _ := json.Marshal(struct {
			List List
			Dir  string
		}{config, cacheDir})
		if l, ok := m.lists[name]; ok {
			if l.key == string(key) {
				for _, s := range l.sources {
					// The config may have lost the format told since: it is told again.
					s.told.Store(false)
					if s.File != "" && s.decode != nil {
						m.readFile(s)
					}
				}
				continue
			}
			l.stop()
		}
		ctx, stop := context.WithCancel(context.Background())
		l := &list{name: name, key: string(key), stop: stop, hostsFiles: m.hosts}
		var entries Builder
		for _, entry := range config.Entries {
			if entries.Text(entry) {
				l.count++
			}
		}
		l.entries = entries.set.Build()
		if !entries.except.empty() {
			l.except = entries.except.build()
		}
		for i, config := range config.Sources {
			l.sources = append(l.sources, &source{list: l, index: i, Source: config, now: make(chan struct{}, 1)})
		}
		l.compose()
		m.lists[name] = l
		for _, s := range l.sources {
			decode, err := m.decoder(s.Source)
			if err != nil {
				// What Source.Check refuses: the source holds nothing.
				_ = m.load(s, nil, time.Time{}, err)
				continue
			}
			s.decode = decode
			switch {
			case s.File != "":
				m.readFile(s)
			case s.URL != "":
				sum := sha256.Sum256([]byte(s.URL))
				s.cache = filepath.Join(cacheDir, hex.EncodeToString(sum[:16]))
				if m.downloads[s.cache] == nil {
					m.downloads[s.cache] = &sync.Mutex{}
				}
				held, _ := m.readCache(s)
				s.loading.Store(held.IsZero() || !time.Now().Before(s.due(held)))
				go m.download(ctx, s, m.downloads[s.cache], held)
			}
		}
	}
}

// compose puts what l holds together: its entries and what its sources hold, without what its entries or any of its
// sources except; or the hosts files of its sources, in their order.
func (l *list) compose() {
	l.composing.Lock()
	defer l.composing.Unlock()
	if l.hostsFiles {
		var files hosts.Sources
		for _, s := range l.sources {
			if table := s.table.Load(); table != nil {
				files = append(files, table)
			}
		}
		l.hosts.Store(&files)
	}
	var parts, excepts []route.Condition
	if l.count != 0 {
		parts = append(parts, l.entries)
	}
	if l.except != nil {
		excepts = append(excepts, l.except)
	}
	for _, s := range l.sources {
		if held := s.held.Load(); held != nil {
			parts = append(parts, held.list)
			if held.except != nil {
				excepts = append(excepts, held.except)
			}
		}
	}
	var held route.Condition
	switch len(parts) {
	case 0:
		held = l.entries
	case 1:
		held = parts[0]
	default:
		held = route.Any(parts...)
	}
	switch len(excepts) {
	case 0:
	case 1:
		held = excepting{list: held, except: excepts[0]}
	default:
		held = excepting{list: held, except: route.Any(excepts...)}
	}
	l.held.Store(&held)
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

// Refresh loads the sources of the list name again now rather than when they are due: their files are read before
// Refresh returns, and their URLs are downloaded in the background, see SourceStatus.Loading. A list of entries alone
// has nothing to load.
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
	for _, s := range l.sources {
		switch {
		case s.decode == nil:
		case s.File != "":
			m.readFile(s)
		case s.URL != "":
			s.loading.Store(true)
			select {
			case s.now <- struct{}{}:
			default:
			}
		}
	}
	return nil
}

// interval is how often the URL of s is downloaded again.
func (s *source) interval() time.Duration {
	if s.Interval == 0 {
		return DefaultInterval
	}
	return s.Interval
}

// due is when the URL of s is downloaded next after the download made at held: now without one.
func (s *source) due(held time.Time) time.Time {
	if held.IsZero() {
		return time.Now()
	}
	return held.Add(s.interval())
}

// build returns what s holds with content, what its format reads of it, with how many entries of it were read,
// ignored and not understood, and the format it was read in.
func (s *source) build(content []byte) (held holding, counted tally, format string, err error) {
	var b Builder
	format, err = s.decodeInto(content, &b)
	if err != nil {
		return holding{}, b.tally, format, err
	}
	return b.holding(), b.tally, format, nil
}

// decodeInto decodes content into b by the format of s, and returns the format it was read in. What a format cannot
// bear of a content, which anyone may serve, fails the load, not the process.
func (s *source) decodeInto(content []byte, b *Builder) (format string, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("the format failed on the content: %v", recovered)
		}
	}()
	b.format = s.Format
	err = s.decode(bytes.NewReader(content), b)
	return b.format, err
}

// load makes content, read at updated, what s holds; a content that cannot be read, or err, why it could not be got,
// leaves s as it is but for its status.
func (m *Manager) load(s *source, content []byte, updated time.Time, err error) error {
	var held holding
	var table *hosts.Table
	var counted tally
	var format string
	switch {
	case err != nil:
	case s.list.hostsFiles:
		table, counted, err = buildHosts(content)
		format = formatHosts
	default:
		held, counted, format, err = s.build(content)
	}
	if err == nil && counted.read == 0 && len(bytes.TrimSpace(content)) != 0 {
		switch {
		case counted.skipped != 0:
			// As the page of an error served in place of the list.
			err = errors.New("holds no entry that could be read")
		case counted.ignored != 0:
			err = errors.New("holds no entry a connection is matched by")
		}
	}
	s.mu.Lock()
	if err != nil {
		s.status.Error = err.Error()
	} else {
		if table != nil {
			s.table.Store(table)
		} else {
			s.held.Store(&held)
		}
		s.status = SourceStatus{Entries: counted.read, Ignored: counted.ignored, Skipped: counted.skipped, Format: format, Updated: updated}
	}
	status := s.status
	s.mu.Unlock()
	if err == nil {
		s.list.compose()
		// A content that held no entry told no format: a file not filled in yet is no text.
		if detected := m.detected.Load(); detected != nil && !s.list.hostsFiles && format != "" && counted.read != 0 &&
			(s.Format == "" || s.Format == FormatAuto) && s.told.CompareAndSwap(false, true) {
			(*detected)(s.list.name, s.index, s.Source, format)
		}
	}
	if m.log != nil {
		m.log(s.list.name, s.index, status)
	}
	return err
}

// readFile reads the file of s into it.
func (m *Manager) readFile(s *source) {
	content, err := os.ReadFile(s.File)
	if err == nil && len(content) > maxSize {
		err = fmt.Errorf("%s is longer than %d bytes", s.File, maxSize)
	}
	_ = m.load(s, content, time.Now(), err)
}

// readCache loads into s the download kept of its URL, and returns when it was made, zero when none is kept, and why
// what is kept could not be loaded.
func (m *Manager) readCache(s *source) (time.Time, error) {
	info, err := os.Stat(s.cache)
	if err != nil {
		return time.Time{}, err
	}
	content, err := os.ReadFile(s.cache)
	if err != nil {
		return time.Time{}, err
	}
	return info.ModTime(), m.load(s, content, info.ModTime(), nil)
}

// download keeps s no older than its interval, until ctx ends: it loads a download of its URL whenever the interval
// passed since the last it loaded or could not read, which was made at held, zero without one, and whenever Refresh
// asks. downloading is the lock of its cache.
func (m *Manager) download(ctx context.Context, s *source, downloading *sync.Mutex, held time.Time) {
	interval := s.interval()
	next := s.due(held)
	failures := 0
	for {
		// The download another source of the URL made meanwhile serves a download that is due, not one asked for.
		fresh := interval
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-s.now:
			timer.Stop()
			fresh = 0
		case <-timer.C:
		}
		s.loading.Store(true)
		updated, err := m.refresh(ctx, s, downloading, held, fresh)
		if ctx.Err() != nil {
			return
		}
		// Unless Refresh asked for another meanwhile.
		s.loading.Store(len(s.now) != 0)
		if !updated.IsZero() {
			held = updated
		}
		if err != nil {
			// A server that is down for a moment is asked again soon, and a source that cannot be read, as one whose
			// options name what its file does not hold, does not download the file over and over.
			next = time.Now().Add(min(m.retry<<min(failures, 16), interval))
			failures++
			continue
		}
		failures, next = 0, updated.Add(interval)
	}
}

// refresh loads into s a download of its URL younger than fresh, and returns when it was made: the one another source
// of the URL kept since held, or else a new one. A download that is kept was read by a source, so that one s cannot
// read is not downloaded again for it: the time is returned with the error.
func (m *Manager) refresh(ctx context.Context, s *source, downloading *sync.Mutex, held time.Time, fresh time.Duration) (time.Time, error) {
	downloading.Lock()
	defer downloading.Unlock()
	if ctx.Err() != nil {
		return time.Time{}, ctx.Err()
	}
	if info, err := os.Stat(s.cache); err == nil && info.ModTime().After(held) && time.Since(info.ModTime()) < fresh {
		if updated, err := m.readCache(s); !updated.IsZero() {
			return updated, err
		}
	}
	if err := m.fetch(ctx, s); err != nil {
		return time.Time{}, err
	}
	// Not before the download was kept, which is not to be taken for another's later.
	return time.Now(), nil
}

// fetch downloads s into it and into its cache.
func (m *Manager) fetch(ctx context.Context, s *source) error {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	content, err := m.get(ctx, s.URL, s.Via)
	if ctx.Err() != nil && errors.Is(ctx.Err(), context.Canceled) {
		// The list was dropped or changed meanwhile: its status is no longer anyone's.
		return ctx.Err()
	}
	if err := m.load(s, content, time.Now(), err); err != nil {
		return err
	}
	// A cache that cannot be written costs the next start a download, no more.
	if err := writeFile(s.cache, content); err != nil && m.log != nil {
		m.log(s.list.name, s.index, SourceStatus{Error: fmt.Sprintf("keep the download: %v", err)})
	}
	return nil
}

// get returns the body of url, downloaded through the transport via names or with the client of m for none, at most
// maxSize bytes of it.
func (m *Manager) get(ctx context.Context, url, via string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	client := m.client
	if via != "" {
		var transport http.RoundTripper
		if find := m.via.Load(); find != nil {
			transport = (*find)(via)
		}
		if transport == nil {
			return nil, fmt.Errorf("download_rule %q is not running", via)
		}
		client = &http.Client{Transport: transport, Timeout: m.client.Timeout, CheckRedirect: m.client.CheckRedirect}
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
