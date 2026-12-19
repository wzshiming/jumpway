package engine

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/wzshiming/jumpway/route"
	"github.com/wzshiming/jumpway/sockowner"
)

// The ways a process is found, which the tests replace.
var (
	lookupOwners   = sockowner.Lookup
	executableOf   = sockowner.Executable
	interfaceAddrs = net.InterfaceAddrs
)

// localAddrsTTL is how long the addresses of this machine are taken as they were last read, and localAddrsRetry how
// soon an address not among them has them read again, as an interface, as that of the TUN, may have come since.
const (
	localAddrsTTL   = 30 * time.Second
	localAddrsRetry = time.Second
)

// localAddrs are the addresses of the interfaces of this machine, see isLocal.
var localAddrs struct {
	mu    sync.Mutex
	read  time.Time
	addrs []netip.Addr
}

// isLocal reports whether addr is an address of this machine, of which a connection may come from a process of it.
func isLocal(addr netip.Addr) bool {
	addr = addr.Unmap().WithZone("")
	if addr.IsLoopback() {
		return true
	}
	localAddrs.mu.Lock()
	defer localAddrs.mu.Unlock()
	age := time.Since(localAddrs.read)
	if age > localAddrsTTL || age > localAddrsRetry && !slices.Contains(localAddrs.addrs, addr) {
		if addrs, err := interfaceAddrs(); err == nil {
			localAddrs.read, localAddrs.addrs = time.Now(), localAddrs.addrs[:0]
			for _, a := range addrs {
				if prefix, err := netip.ParsePrefix(a.String()); err == nil {
					localAddrs.addrs = append(localAddrs.addrs, prefix.Addr().Unmap().WithZone(""))
				}
			}
		}
	}
	return slices.Contains(localAddrs.addrs, addr)
}

// processTTL is how long the process of a socket is taken as it was found: a connection is routed more than once, as
// before it is sniffed and as it is dialled, and its socket is its own while it lasts.
const processTTL = 5 * time.Second

// socketProcesses are the processes of the sockets found within processTTL.
var socketProcesses struct {
	mu    sync.Mutex
	found map[sockowner.Socket]foundProcess
}

type foundProcess struct {
	process route.Process
	at      time.Time
}

// processOf is route.Env.Process: the process of this machine whose socket of network is source, which a connection
// from another machine has none of.
func processOf(ctx context.Context, network string, source netip.AddrPort) (route.Process, bool) {
	if !source.IsValid() || !isLocal(source.Addr()) {
		return route.Process{}, false
	}
	socket := sockowner.Socket{Network: network, Addr: netip.AddrPortFrom(source.Addr().Unmap().WithZone(""), source.Port())}
	now := time.Now()
	socketProcesses.mu.Lock()
	found, ok := socketProcesses.found[socket]
	socketProcesses.mu.Unlock()
	if ok && now.Sub(found.at) < processTTL {
		return found.process, found.process != (route.Process{})
	}
	owners, err := lookupOwners(ctx, []sockowner.Socket{socket})
	if err != nil {
		return route.Process{}, false
	}
	var process route.Process
	if owner, ok := owners[socket]; ok {
		process.Name = owner.Name
		process.Path = executableOfProcess(ctx, owner, now)
	}
	socketProcesses.mu.Lock()
	if socketProcesses.found == nil {
		socketProcesses.found = make(map[sockowner.Socket]foundProcess)
	}
	if len(socketProcesses.found) >= 256 {
		for socket, found := range socketProcesses.found {
			if now.Sub(found.at) >= processTTL {
				delete(socketProcesses.found, socket)
			}
		}
	}
	socketProcesses.found[socket] = foundProcess{process, now}
	socketProcesses.mu.Unlock()
	return process, process != (route.Process{})
}

// executableTTL is how long the executable path of a process is taken as it was found, and executablesMax how many
// processes are kept: a process opens many connections, and its executable stays the same while it runs.
const (
	executableTTL  = time.Minute
	executablesMax = 256
)

// executables are the executable paths of the processes found within executableTTL, empty for one that could not be
// inspected, keyed by PID and name, as a PID taken again by another process most likely comes with another name.
var executables struct {
	mu    sync.Mutex
	found map[sockowner.Process]foundExecutable
}

type foundExecutable struct {
	path string
	at   time.Time
}

// executableOfProcess returns the whole path of the executable of owner, as executableOf tells it, inspecting the
// process only once within executableTTL; it is empty where the process cannot be inspected.
func executableOfProcess(ctx context.Context, owner sockowner.Process, now time.Time) string {
	executables.mu.Lock()
	found, ok := executables.found[owner]
	executables.mu.Unlock()
	if ok && now.Sub(found.at) < executableTTL {
		return found.path
	}
	path, err := executableOf(ctx, owner.PID)
	if err != nil {
		path = ""
		// A lookup cut short says nothing of the process: it is inspected again next time.
		if ctx.Err() != nil {
			return ""
		}
	}
	executables.mu.Lock()
	defer executables.mu.Unlock()
	if executables.found == nil {
		executables.found = make(map[sockowner.Process]foundExecutable)
	}
	if len(executables.found) >= executablesMax {
		for process, found := range executables.found {
			if now.Sub(found.at) >= executableTTL {
				delete(executables.found, process)
			}
		}
		// Every process is fresh: one of them, any, makes room.
		for process := range executables.found {
			if len(executables.found) < executablesMax {
				break
			}
			delete(executables.found, process)
		}
	}
	executables.found[owner] = foundExecutable{path, now}
	return path
}
