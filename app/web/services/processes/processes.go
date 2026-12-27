package processes

import (
	"context"
	"net"
	"net/netip"
	"os"
	"sync"
	"time"

	gnet "github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
	"github.com/wzshiming/jumpway/app/traffic"
)

// Source lists the running rules' current connections and targets.
type Source interface {
	LiveClients() []traffic.LiveClient
	// TUNAddresses are the TUN device's addresses.
	TUNAddresses() []netip.Addr
	// Hosts are the names a DNS reply last answered with each of addrs, or empty.
	Hosts(addrs []netip.Addr) []string
	// Since is when the statistics were last reset, which also clears the observed targets.
	Since() time.Time
}

// Runtime is the process the rules run in, one of JumpWay's own.
type Runtime interface {
	// PID is its process ID; it may change, and be that of this process.
	PID() int
	// Listening are the TCP addresses its rules listen on: a runtime with administrator privileges hides its sockets
	// from a JumpWay without them.
	Listening() []netip.AddrPort
}

// reuse is how long a report answers further requests, so that several open
// pages share one scan of the system's sockets.
const reuse = time.Second

// ProcessesService exposes the local processes that hold network sockets
// #path:"/processes/"#
type ProcessesService struct {
	source  Source
	runtime Runtime

	mu      sync.Mutex
	report  Report
	scanned time.Time
	cache   map[int32]cachedInfo
	seen    observed

	// Overridden in tests.
	now         func() time.Time
	connections func(context.Context) ([]gnet.ConnectionStat, error)
	localIPs    func() []netip.Addr
	lookup      func(context.Context, int32) (Info, int64)
	createTime  func(context.Context, int32) int64
	self        int32
}

type cachedInfo struct {
	created int64
	info    Info
}

// NewProcessesService returns the service that scans this machine's sockets and matches them to the connections of source, which
// those of runtime carry.
func NewProcessesService(source Source, runtime Runtime) *ProcessesService {
	return &ProcessesService{
		source:  source,
		runtime: runtime,
		cache:   make(map[int32]cachedInfo),
		now:     time.Now,
		connections: func(ctx context.Context) ([]gnet.ConnectionStat, error) {
			return gnet.ConnectionsWithContext(ctx, "inet")
		},
		localIPs:   interfaceIPs,
		lookup:     lookupInfo,
		createTime: createTime,
		self:       int32(os.Getpid()),
	}
}

// Get the local processes with TCP or UDP sockets and how each socket's traffic is routed
// #route:"GET /"#
func (s *ProcessesService) Get() (report *Report, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.scan(); err != nil {
		return nil, err
	}
	current := s.report
	return &current, nil
}

// GetTargets lists the peers local processes reached without jumpway, as scans of the system's sockets saw them
// #route:"GET /targets"#
func (s *ProcessesService) GetTargets() (report *ObservedReport, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.scan(); err != nil {
		return nil, err
	}
	current := s.seen.report()
	return &current, nil
}

// scan reads the system's sockets, unless a recent scan can answer, and records the direct ones.
func (s *ProcessesService) scan() error {
	now := s.now()
	if !s.scanned.IsZero() && now.Sub(s.scanned) < reuse {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stats, err := s.connections(ctx)
	if err != nil {
		return err
	}
	seen := make(map[int32]bool)
	b := build{
		self:     map[int32]bool{s.self: true, int32(s.runtime.PID()): true},
		rules:    s.runtime.Listening(),
		clients:  s.source.LiveClients(),
		localIPs: s.localIPs(),
		tun:      s.source.TUNAddresses(),
		info: func(pid int32) Info {
			seen[pid] = true
			return s.info(ctx, pid)
		},
	}
	s.report = b.report(stats)
	s.scanned = now
	s.seen.record(now, s.source.Since(), b.direct, s.source.Hosts)
	for pid := range s.cache {
		if !seen[pid] {
			delete(s.cache, pid)
		}
	}
	return nil
}

// info returns a process's details, cached for as long as the same process
// keeps the PID.
func (s *ProcessesService) info(ctx context.Context, pid int32) Info {
	cached, ok := s.cache[pid]
	if ok && cached.created != 0 && cached.created == s.createTime(ctx, pid) {
		return cached.info
	}
	info, created := s.lookup(ctx, pid)
	s.cache[pid] = cachedInfo{created: created, info: info}
	return info
}

func createTime(ctx context.Context, pid int32) int64 {
	created, _ := (&process.Process{Pid: pid}).CreateTimeWithContext(ctx)
	return created
}

// lookupInfo reads what the caller may see of a process; fields it may not see stay empty.
func lookupInfo(ctx context.Context, pid int32) (Info, int64) {
	p := &process.Process{Pid: pid}
	var info Info
	info.Name, _ = p.NameWithContext(ctx)
	info.Exe, _ = p.ExeWithContext(ctx)
	info.User, _ = p.UsernameWithContext(ctx)
	created, _ := p.CreateTimeWithContext(ctx)
	return info, created
}

func interfaceIPs() []netip.Addr {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	ips := make([]netip.Addr, 0, len(addrs))
	for _, addr := range addrs {
		if prefix, err := netip.ParsePrefix(addr.String()); err == nil {
			ips = append(ips, prefix.Addr())
		}
	}
	return ips
}
