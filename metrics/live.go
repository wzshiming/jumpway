package metrics

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"sort"
	"time"

	"github.com/wzshiming/jumpway/sockowner"
)

// processLookupTimeout bounds the socket owner lookup a snapshot waits for.
const processLookupTimeout = 2 * time.Second

// processLookupAttempts is how many failed lookups a connection waits through for its process, one per snapshot, before
// it goes without: a lookup that timed out or failed now may well work at the next snapshot.
const processLookupAttempts = 3

// liveConn is an open connection or UDP session of a rule, listed in snapshots until it closes.
type liveConn struct {
	id   uint64
	rule *Rule
	// network is the transport the connection was dialed over: tcp or udp.
	network string
	client  string
	// clientNetwork is the transport the client reached this machine over: tcp or udp.
	clientNetwork string
	pending       sockowner.Socket
	// failedLookups counts the lookups of pending that failed.
	failedLookups int
	process       sockowner.Process
	target        string
	host          string
	via           string
	path          []PathHop
	// route is the path of the routes of its rule the connection took, see SetRoute, nil when not told.
	route   *string
	started time.Time
	count   *counter
	// conn is what Registry.Disconnect closes: the connection, or the whole UDP session of a peer.
	conn io.Closer
}

// addLive registers entry, a new connection of entry.rule, as live, unless the rule was replaced since it was dialed.
// It fills in the entry's id, target host, client socket to resolve and own counter; the caller holds r.mu.
func (r *Registry) addLive(entry *liveConn) bool {
	if r.rules[entry.rule.name] != entry.rule {
		return false
	}
	entry.id = r.nextID.Add(1)
	entry.host = r.hosts.host(entry.target)
	entry.pending = entry.rule.pending(entry.clientNetwork, entry.client)
	entry.count = newCounter(r.lastTick)
	r.live[entry.id] = entry
	return true
}

// resolveProcesses looks up the processes owning the client sockets of new local connections,
// unless another snapshot is already doing so.
func (r *Registry) resolveProcesses() {
	r.mu.RLock()
	lookup := r.lookup
	var pending []*liveConn
	var sockets []sockowner.Socket
	if lookup != nil {
		for _, entry := range r.live {
			if entry.pending.Addr.IsValid() {
				pending = append(pending, entry)
				sockets = append(sockets, entry.pending)
			}
		}
	}
	r.mu.RUnlock()
	if len(pending) == 0 {
		return
	}
	if !r.resolving.TryLock() {
		return
	}
	defer r.resolving.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), processLookupTimeout)
	owners, err := lookup(ctx, sockets)
	cancel()
	r.mu.Lock()
	for _, entry := range pending {
		if err != nil {
			// A platform that cannot tell the owners never will; any other failure is tried again at a later snapshot.
			if entry.failedLookups++; entry.failedLookups < processLookupAttempts && !errors.Is(err, sockowner.ErrUnsupported) {
				continue
			}
		} else if process, ok := sockowner.Owner(owners, entry.pending); ok {
			entry.process = process
		}
		entry.pending = sockowner.Socket{}
	}
	r.mu.Unlock()
}

// LiveClient is a current connection, keyed by the client's address.
type LiveClient struct {
	ID   uint64
	Rule string
	// Network is the transport the client reached this machine over: tcp or udp.
	Network string
	Client  netip.AddrPort
	Target  string
}

// LiveClients lists the current connections whose client address is known,
// without resolving their processes.
func (r *Registry) LiveClients() []LiveClient {
	r.mu.RLock()
	defer r.mu.RUnlock()
	clients := make([]LiveClient, 0, len(r.live))
	for _, entry := range r.live {
		client, err := netip.ParseAddrPort(entry.client)
		if err != nil {
			continue
		}
		clients = append(clients, LiveClient{
			ID:      entry.id,
			Rule:    entry.rule.name,
			Network: entry.clientNetwork,
			Client:  netip.AddrPortFrom(client.Addr().Unmap(), client.Port()),
			Target:  entry.target,
		})
	}
	sort.Slice(clients, func(i, j int) bool { return clients[i].ID < clients[j].ID })
	return clients
}
