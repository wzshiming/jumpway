package configs

import (
	"errors"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/lists"
	"github.com/wzshiming/jumpway/route"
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
	// DefaultFormat is the format of a list that names none.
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
	// Sniffs tells that the kind may need what the client sends first, which the TUN and TPROXY entries read for it.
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
		DefaultFormat:         lists.FormatText,
		DefaultUpdateInterval: lists.DefaultInterval.String(),
		MinUpdateInterval:     lists.MinInterval.String(),
		CacheDir:              config.ListCacheDir(s.store.Dir()),
	}
	for _, name := range route.Kinds() {
		if kind, ok := route.KindOf(name); ok {
			routing.Kinds = append(routing.Kinds, RouteKind{Name: kind.Name, Values: kind.Values, Sniffs: kind.Sniffs})
		}
	}
	for _, name := range lists.Formats() {
		if format, ok := lists.FormatOf(name); ok {
			routing.Formats = append(routing.Formats, ListFormat{Name: format.Name, Options: format.Options})
		}
	}
	return routing, nil
}

// ListLists returns the lists the routes of the forward ways match by name, by name
// #route:"GET /lists"#
func (s *ConfigsService) ListLists() (all map[string]config.List, err error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	if conf.Lists == nil {
		return map[string]config.List{}, nil
	}
	return conf.Lists, nil
}

// UpdateLists replaces the lists, by name; a list a route still matches by cannot be left out
// #route:"PUT /lists"#
func (s *ConfigsService) UpdateLists(all *map[string]config.List) (err error) {
	if all == nil || *all == nil {
		return errors.New("lists is nil")
	}
	return s.modify(func(conf *config.Config) error {
		conf.Lists = *all
		if len(conf.Lists) == 0 {
			conf.Lists = nil
		}
		return nil
	})
}

// ListListStatus tells the state of each list as it runs, sorted by name: how many entries it holds, when its file or its URL was last read, why that failed, and whether its URL is being downloaded
// #route:"GET /lists/status"#
func (s *ConfigsService) ListListStatus() (statuses []lists.Status, err error) {
	statuses = s.runtime.Lists()
	if statuses == nil {
		statuses = []lists.Status{}
	}
	return statuses, nil
}

// RefreshList reads the file of a list again, or has its URL downloaded again without waiting for it; the status tells when it is done
// #route:"POST /lists/{name}/refresh"#
func (s *ConfigsService) RefreshList(name string /* #name:"name"# */) (err error) {
	return s.runtime.RefreshList(name)
}
