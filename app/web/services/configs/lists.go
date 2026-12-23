package configs

import (
	"context"
	"errors"
	"time"

	"github.com/wzshiming/bored/client"
	boredconfig "github.com/wzshiming/bored/config"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/lists"
	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/config"
)

// Routing is what the routes of the rules and the lists of the config can be made of, for the interfaces to offer it:
// what package route and package lists have registered, so that one more kind or format shows without a change here.
type Routing struct {
	// Kinds are the kinds of condition a route matches by, sorted by name.
	Kinds []RouteKind `json:"kinds"`
	// Actions are the actions that end the path of a route instead of a way of its own.
	Actions []string `json:"actions"`
	// Formats are the formats of the file or the URL of a list, sorted by name.
	Formats []ListFormat `json:"formats"`
	// DefaultFormat is the format of a source that names none, auto: the one its content tells.
	DefaultFormat string `json:"default_format"`
	// DefaultUpdateInterval is how often the URL of a list is downloaded again unless the list says, as a Go duration.
	DefaultUpdateInterval string `json:"default_update_interval"`
	// MinUpdateInterval is the shortest interval a list may say.
	MinUpdateInterval string `json:"min_update_interval"`
	// CacheDir is where the lists are downloaded.
	CacheDir string `json:"cache_dir,omitempty"`
}

// RouteKind is a kind of condition of a route.
type RouteKind struct {
	// Name is the key of the kind in the match of a route.
	Name string `json:"name"`
	// Values are the values a kind is chosen from, as the protocols or the countries; a kind without them takes what
	// is written, as the domains.
	Values []string `json:"values,omitempty"`
	// Sniffs tells that the kind may need what the client sends first, which every entry of a rule reads for it.
	Sniffs bool `json:"sniffs,omitempty"`
}

// ListFormat is a format of lists.
type ListFormat struct {
	// Name is what a list names the format by.
	Name string `json:"name"`
	// Options are the names of the options the format takes.
	Options []string `json:"options,omitempty"`
}

// GetRouting tells what the routes of the rules and the lists can be made of: the kinds of condition, the actions and the formats of lists
// #route:"GET /routing"#
func (s *ConfigsService) GetRouting() (routing *Routing, err error) {
	routing = &Routing{
		Kinds:                 []RouteKind{},
		Actions:               []string{config.RouteDirect, config.RouteReject},
		Formats:               []ListFormat{},
		DefaultFormat:         lists.FormatAuto,
		DefaultUpdateInterval: time.Duration(boredconfig.Default().Download.Interval).String(),
		MinUpdateInterval:     config.MinUpdateInterval.String(),
		CacheDir:              config.ListCacheDir(s.store.Dir()),
	}
	for _, kind := range config.Kinds {
		routing.Kinds = append(routing.Kinds, RouteKind(kind))
	}
	for _, name := range lists.Formats() {
		if format, ok := lists.FormatOf(name); ok {
			routing.Formats = append(routing.Formats, ListFormat{Name: format.Name, Options: format.Options})
		}
	}
	return routing, nil
}

// ListLists returns the lists the routes of the forward ways match by name, in their order
// #route:"GET /lists"#
func (s *ConfigsService) ListLists() (all []config.List, err error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	if conf.Lists == nil {
		return []config.List{}, nil
	}
	return conf.Lists, nil
}

// UpdateLists replaces the lists, each with its name; a list a route still matches by cannot be left out
// #route:"PUT /lists"#
func (s *ConfigsService) UpdateLists(all *[]config.List /* #in:"body"# */) (err error) {
	if all == nil || *all == nil {
		return errors.New("lists is nil")
	}
	return s.modify(func(conf *settings.Settings) error {
		conf.Lists = *all
		if len(conf.Lists) == 0 {
			conf.Lists = nil
		}
		return nil
	})
}

// ListListStatus tells the state of each list as it runs, sorted by name: how many entries it holds, when its file or its URL was last read, why that failed, and whether its URL is being downloaded
// #route:"GET /lists/status"#
func (s *ConfigsService) ListListStatus() (statuses []client.List, err error) {
	statuses = s.control.Lists()
	if statuses == nil {
		statuses = []client.List{}
	}
	return statuses, nil
}

// RefreshList reads the file of a list again, or has its URL downloaded again without waiting for it; the status tells when it is done
// #route:"POST /lists/{name}/refresh"#
func (s *ConfigsService) RefreshList(name string /* #name:"name"# */) (err error) {
	return s.control.RefreshList(name)
}

// RouteTraceRequest is a connection to trace along routes.
type RouteTraceRequest struct {
	// Routes are the routes of a forward way, saved or not.
	Routes []config.Route `json:"routes"`
	// Address is the destination: a domain or an address, with or without a port.
	Address string `json:"address"`
	// Network is tcp or udp; empty means tcp, udp for protocol quic.
	Network string `json:"network,omitempty"`
	// Protocol is the protocol the connection is matched by, as though sniffing told it: one of the values of the kind
	// protocol; empty for none, which a route of a protocol does not match.
	Protocol string `json:"protocol,omitempty"`
}

// TraceRoute tells the path a connection to an address would take along the routes given, saved or not, by the lists and the databases as they run, without dialling anything
// #route:"POST /routes/trace"#
func (s *ConfigsService) TraceRoute(request *RouteTraceRequest) (trace *api.RouteTrace, err error) {
	if request == nil {
		return nil, errors.New("request is nil")
	}
	traced, err := s.control.TraceRoute(context.Background(), request.Routes, request.Network, request.Address, request.Protocol)
	if err != nil {
		return nil, err
	}
	return &traced, nil
}
