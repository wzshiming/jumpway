package supervisor

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"

	"github.com/wzshiming/bored/client"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/boredapi"
	"github.com/wzshiming/jumpway/app/translate"
	"github.com/wzshiming/jumpway/settings/config"
)

// errNotRunning is of a question while no runtime runs.
var errNotRunning = errors.New("the runtime does not run")

// restoring is a client whose hops have the files of the user in place of the copies, see result.Files.
type restoring struct {
	*boredapi.Client
	files map[string]string
}

func (r restoring) Metrics(ctx context.Context, families ...string) ([]byte, error) {
	text, err := r.Client.Metrics(ctx, families...)
	if len(r.files) != 0 {
		text = []byte(restore(r.files, string(text)))
	}
	return text, err
}

func (r restoring) Connections(ctx context.Context, rule string) ([]client.Connection, error) {
	connections, err := r.Client.Connections(ctx, rule)
	for i := range connections {
		c := &connections[i]
		c.Via = restore(r.files, c.Via)
		for j := range c.Path {
			c.Path[j].URL = restore(r.files, c.Path[j].URL)
		}
	}
	return connections, err
}

// Lists implements api.Inspector.
func (s *Supervisor) Lists() []client.List {
	l := s.current().live
	if l == nil {
		return []client.List{}
	}
	return s.statuses(l, l.client.Lists)
}

// HostsFiles implements api.Inspector.
func (s *Supervisor) HostsFiles() []client.List {
	view := s.current()
	if view.live == nil || view.names == nil {
		return []client.List{}
	}
	statuses := s.statuses(view.live, view.live.client.HostsFiles)
	for i := range statuses {
		if name, ok := view.names.Resolver(statuses[i].Name); ok {
			statuses[i].Name = name
		}
	}
	slices.SortFunc(statuses, func(a, b client.List) int { return strings.Compare(a.Name, b.Name) })
	return statuses
}

// statuses is what ask, a question to l, answers, in the names of the settings.
func (s *Supervisor) statuses(l *live, ask func(context.Context) ([]client.List, error)) []client.List {
	ctx, cancel := context.WithTimeout(s.ctx, statusTimeout)
	defer cancel()
	told, err := ask(ctx)
	if err != nil {
		return []client.List{}
	}
	names := s.current().names
	for _, list := range told {
		for i, source := range list.Sources {
			list.Sources[i].Error = names.Error(restore(l.files, source.Error))
		}
	}
	return append([]client.List{}, told...)
}

// RefreshList implements api.Inspector.
func (s *Supervisor) RefreshList(name string) error {
	return s.refresh(func(ctx context.Context, view view) error { return view.live.client.RefreshList(ctx, name) })
}

// RefreshHostsFiles implements api.Inspector.
func (s *Supervisor) RefreshHostsFiles(name string) error {
	return s.refresh(func(ctx context.Context, view view) error {
		return view.live.client.RefreshHostsFiles(ctx, view.names.ResolverOf(name))
	})
}

// refresh has the runtime read files again as ask asks it. One with administrator privileges reads copies, which it makes
// anew of a configuration it is told of.
func (s *Supervisor) refresh(ask func(context.Context, view) error) error {
	s.work.Lock()
	defer s.work.Unlock()
	view := s.current()
	if view.live == nil || view.names == nil {
		return errNotRunning
	}
	if s.how.elevated {
		// What else is wrong with it was told already.
		_ = s.run(view.conf, s.how)
		if view = s.current(); view.live == nil {
			return errNotRunning
		}
	}
	ctx, cancel := context.WithTimeout(s.ctx, statusTimeout)
	defer cancel()
	if err := ask(ctx, view); err != nil {
		return errors.New(view.names.Error(restore(view.live.files, boredapi.Reason(err).Error())))
	}
	return nil
}

// TraceRoute implements api.Inspector.
func (s *Supervisor) TraceRoute(ctx context.Context, routes []config.Route, network, address, protocol string) (api.RouteTrace, error) {
	view := s.current()
	if view.live == nil || view.names == nil {
		return api.RouteTrace{}, errNotRunning
	}
	converted, err := translate.Routes(view.conf, routes)
	if err != nil {
		return api.RouteTrace{}, err
	}
	told, err := view.live.client.Trace(ctx, client.TraceRequest{Routes: converted, Network: network, Address: address, Protocol: protocol})
	if err != nil {
		return api.RouteTrace{}, errors.New(view.names.Error(boredapi.Reason(err).Error()))
	}
	trace := api.RouteTrace{Network: told.Network, Protocol: told.Protocol, Domain: told.Domain, Address: told.Address, Port: told.Port, Addresses: told.Addresses}
	trace.Path, trace.Rules = view.names.Handoffs(routes, told.Path)
	for _, location := range told.Locations {
		trace.Locations = append(trace.Locations, api.RouteLocation(location))
	}
	return trace, nil
}

// Locate implements api.Inspector.
func (s *Supervisor) Locate(addresses []string) map[string]client.Located {
	view := s.current()
	conf := view.conf
	if conf == nil {
		conf = &config.Config{}
	}
	located := make(map[string]client.Located, len(addresses))
	if conf.IPLocation.Disabled {
		return located
	}
	request := client.LocateRequest{Names: conf.IPLocation.Resolves()}
	var names []string
	for _, address := range addresses {
		if _, err := netip.ParseAddr(address); err != nil {
			names = append(names, address)
			continue
		}
		request.Addresses = append(request.Addresses, address)
		located[address] = client.Located{Status: client.LocatedPending, NamesPending: request.Names}
	}
	request.Resolve = conf.ResolvedNames(names)
	for _, name := range request.Resolve {
		located[name] = client.Located{Status: client.LocatedPending}
	}
	request.Addresses = append(request.Addresses, request.Resolve...)
	if view.live == nil || len(request.Addresses) == 0 {
		return located
	}
	ctx, cancel := context.WithTimeout(s.ctx, statusTimeout)
	defer cancel()
	told, err := view.live.client.Locate(ctx, request)
	if err != nil {
		return located
	}
	for address, known := range told {
		known.Error = view.names.Error(restore(view.live.files, known.Error))
		located[address] = known
	}
	return located
}

// GeoIP implements api.Inspector.
func (s *Supervisor) GeoIP() client.GeoIP {
	view := s.current()
	if view.conf != nil && view.conf.IPLocation.Disabled {
		return client.GeoIP{State: client.GeoIPDisabled}
	}
	if view.live == nil {
		return client.GeoIP{State: client.GeoIPIdle}
	}
	ctx, cancel := context.WithTimeout(s.ctx, statusTimeout)
	defer cancel()
	told, err := view.live.client.GeoIP(ctx)
	if err != nil {
		return client.GeoIP{State: client.GeoIPIdle}
	}
	told.Error = view.names.Error(restore(view.live.files, told.Error))
	return told
}
