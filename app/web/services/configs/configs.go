package configs

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"gopkg.in/yaml.v3"
)

// ConfigsService
// #path:"/configs/"#
type ConfigsService struct {
	store   *config.Store
	runtime api.Runtime
	mu      sync.Mutex
}

// NewConfigsService Create a new ConfigsService
func NewConfigsService(store *config.Store, runtime api.Runtime) *ConfigsService {
	return &ConfigsService{store: store, runtime: runtime}
}

// SavedPrefix starts every error whose config was written but whose reload failed; the UI keys on it.
const SavedPrefix = "saved, but "

// reload applies the saved config and marks reload failures as such.
func (s *ConfigsService) reload() error {
	if err := s.runtime.Reload(); err != nil {
		return fmt.Errorf("%s%w", SavedPrefix, err)
	}
	return nil
}

// modify applies fn to the stored config, then validates, saves and reloads.
func (s *ConfigsService) modify(fn func(conf *config.Config) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	conf, err := s.store.Load()
	if err != nil {
		return err
	}
	if err := fn(conf); err != nil {
		return err
	}
	if err := config.Validate(conf); err != nil {
		return err
	}
	if err := s.store.Save(conf); err != nil {
		return err
	}
	return s.reload()
}

// Update the Config
// #route:"PUT /"#
func (s *ConfigsService) Update(conf *config.Config) (err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := config.Validate(conf); err != nil {
		return err
	}
	if err := s.store.Save(conf); err != nil {
		return err
	}
	return s.reload()
}

// Get the Config
// #route:"GET /"#
func (s *ConfigsService) Get() (conf *config.Config, err error) {
	return s.store.Load()
}

// GetWebUI returns the web UI listen address
// #route:"GET /web-ui"#
func (s *ConfigsService) GetWebUI() (address *config.Address, err error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	return &conf.WebUI, nil
}

// UpdateWebUI changes the web UI listen address
// #route:"PUT /web-ui"#
func (s *ConfigsService) UpdateWebUI(address *config.Address) (err error) {
	if address == nil {
		return errors.New("web_ui is nil")
	}
	return s.modify(func(conf *config.Config) error {
		conf.WebUI = *address
		return nil
	})
}

// ListRules lists the rules
// #route:"GET /rules"#
func (s *ConfigsService) ListRules() (rules []config.Rule, err error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	if conf.Rules == nil {
		return []config.Rule{}, nil
	}
	return conf.Rules, nil
}

// CreateRule adds a rule
// #route:"POST /rules"#
func (s *ConfigsService) CreateRule(r *config.Rule) (err error) {
	if r == nil || strings.TrimSpace(r.Name) == "" {
		return errors.New("rule name is empty")
	}
	return s.modify(func(conf *config.Config) error {
		for _, candidate := range conf.Rules {
			if candidate.Name == r.Name {
				return fmt.Errorf("rule %q already exists", r.Name)
			}
		}
		conf.Rules = append(conf.Rules, *r)
		return nil
	})
}

// GetRule returns one rule
// #route:"GET /rules/{name}"#
func (s *ConfigsService) GetRule(name string /* #name:"name"# */) (rule *config.Rule, err error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	for index := range conf.Rules {
		if conf.Rules[index].Name == name {
			return &conf.Rules[index], nil
		}
	}
	return nil, fmt.Errorf("rule %q not found", name)
}

// UpdateRule replaces one rule (renames it when the body name differs)
// #route:"PUT /rules/{name}"#
func (s *ConfigsService) UpdateRule(name string /* #name:"name"# */, r *config.Rule) (err error) {
	if r == nil {
		return errors.New("rule is nil")
	}
	return s.modify(func(conf *config.Config) error {
		index := slices.IndexFunc(conf.Rules, func(candidate config.Rule) bool {
			return candidate.Name == name
		})
		if index == -1 {
			return fmt.Errorf("rule %q not found", name)
		}
		replacement := *r
		if replacement.Name == "" {
			replacement.Name = name
		}
		if replacement.Name != name {
			for _, candidate := range conf.Rules {
				if candidate.Name == replacement.Name {
					return fmt.Errorf("rule %q already exists", replacement.Name)
				}
			}
		}
		conf.Rules[index] = replacement
		return nil
	})
}

// DeleteRule removes one rule
// #route:"DELETE /rules/{name}"#
func (s *ConfigsService) DeleteRule(name string /* #name:"name"# */) (err error) {
	return s.modify(func(conf *config.Config) error {
		index := slices.IndexFunc(conf.Rules, func(candidate config.Rule) bool {
			return candidate.Name == name
		})
		if index == -1 {
			return fmt.Errorf("rule %q not found", name)
		}
		conf.Rules = slices.Delete(conf.Rules, index, index+1)
		return nil
	})
}

// GetNoProxy returns the bypass lists
// #route:"GET /no-proxy"#
func (s *ConfigsService) GetNoProxy() (noProxy *config.NoProxy, err error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	return &conf.NoProxy, nil
}

// UpdateNoProxy replaces the bypass lists
// #route:"PUT /no-proxy"#
func (s *ConfigsService) UpdateNoProxy(noProxy *config.NoProxy) (err error) {
	if noProxy == nil {
		return errors.New("no-proxy is nil")
	}
	return s.modify(func(conf *config.Config) error {
		conf.NoProxy = *noProxy
		return nil
	})
}

// GetIPLocation returns the IP location databases and update interval
// #route:"GET /ip-location"#
func (s *ConfigsService) GetIPLocation() (ipLocation *config.IPLocation, err error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	return &conf.IPLocation, nil
}

// UpdateIPLocation replaces the IP location databases and update interval
// #route:"PUT /ip-location"#
func (s *ConfigsService) UpdateIPLocation(ipLocation *config.IPLocation) (err error) {
	if ipLocation == nil {
		return errors.New("ip-location is nil")
	}
	return s.modify(func(conf *config.Config) error {
		conf.IPLocation = *ipLocation
		return nil
	})
}

// GetUDP returns how the TUN and TPROXY entries and the SOCKS5 listeners carry UDP
// #route:"GET /udp"#
func (s *ConfigsService) GetUDP() (udp *config.UDP, err error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	return &conf.UDP, nil
}

// UpdateUDP replaces how the TUN and TPROXY entries and the SOCKS5 listeners carry UDP
// #route:"PUT /udp"#
func (s *ConfigsService) UpdateUDP(udp *config.UDP) (err error) {
	if udp == nil {
		return errors.New("udp is nil")
	}
	return s.modify(func(conf *config.Config) error {
		conf.UDP = *udp
		return nil
	})
}

// GetDefaults returns the values the absent fields of the global options stand for on this machine
// #route:"GET /defaults"#
func (s *ConfigsService) GetDefaults() (defaults *api.Defaults, err error) {
	d := s.runtime.Defaults()
	return &d, nil
}

// GetTUN returns the settings of the virtual network interface the TUN entry opens
// #route:"GET /tun"#
func (s *ConfigsService) GetTUN() (tun *config.TUN, err error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	return &conf.TUN, nil
}

// UpdateTUN replaces the settings of the virtual network interface the TUN entry opens
// #route:"PUT /tun"#
func (s *ConfigsService) UpdateTUN(tun *config.TUN) (err error) {
	if tun == nil {
		return errors.New("tun is nil")
	}
	return s.modify(func(conf *config.Config) error {
		conf.TUN = *tun
		return nil
	})
}

// ExplainTUN returns the routes the TUN settings generate and the rules JumpWay then decides their flows by, without saving the settings or opening anything
// #route:"POST /tun/explain"#
func (s *ConfigsService) ExplainTUN(tun *config.TUN) (explanation *api.TUNExplanation, err error) {
	if tun == nil {
		return nil, errors.New("tun is nil")
	}
	if err := config.Validate(&config.Config{TUN: *tun}); err != nil {
		return nil, err
	}
	e, err := s.runtime.ExplainTUN(*tun)
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// GetTPROXY returns the settings of the transparent proxy capture the TPROXY entry installs
// #route:"GET /tproxy"#
func (s *ConfigsService) GetTPROXY() (tproxy *config.TPROXY, err error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	return &conf.TPROXY, nil
}

// UpdateTPROXY replaces the settings of the transparent proxy capture the TPROXY entry installs
// #route:"PUT /tproxy"#
func (s *ConfigsService) UpdateTPROXY(tproxy *config.TPROXY) (err error) {
	if tproxy == nil {
		return errors.New("tproxy is nil")
	}
	return s.modify(func(conf *config.Config) error {
		conf.TPROXY = *tproxy
		return nil
	})
}

// ExplainTPROXY returns what the TPROXY settings install in the packet filter and the rules JumpWay then decides the captured flows by, without saving the settings or installing anything
// #route:"POST /tproxy/explain"#
func (s *ConfigsService) ExplainTPROXY(tproxy *config.TPROXY) (explanation *api.TPROXYExplanation, err error) {
	if tproxy == nil {
		return nil, errors.New("tproxy is nil")
	}
	if err := config.Validate(&config.Config{TPROXY: *tproxy}); err != nil {
		return nil, err
	}
	e, err := s.runtime.ExplainTPROXY(*tproxy)
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// GetRoute returns where the proxy rules send what they dial, by its destination
// #route:"GET /route"#
func (s *ConfigsService) GetRoute() (route *config.Route, err error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	return &conf.Route, nil
}

// UpdateRoute replaces where the proxy rules send what they dial, by its destination
// #route:"PUT /route"#
func (s *ConfigsService) UpdateRoute(route *config.Route) (err error) {
	if route == nil {
		return errors.New("route is nil")
	}
	return s.modify(func(conf *config.Config) error {
		conf.Route = *route
		return nil
	})
}

// DecideRoute returns where the routes of a proxy rule, or the global ones, send a destination, without dialing it or saving anything
// #route:"POST /route/decide"#
func (s *ConfigsService) DecideRoute(query *api.RouteQuery) (decision *api.RouteDecision, err error) {
	if query == nil {
		return nil, errors.New("query is nil")
	}
	d, err := s.runtime.DecideRoute(*query)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// GetCapture returns the capture entry, TUN or TPROXY, that captures this machine's traffic, and the rule that carries it
// #route:"GET /capture"#
func (s *ConfigsService) GetCapture() (capture *config.Capture, err error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	return &conf.Capture, nil
}

// UpdateCapture selects the capture entry, TUN or TPROXY, and the rule that carries it; an empty mode turns both off
// #route:"PUT /capture"#
func (s *ConfigsService) UpdateCapture(capture *config.Capture) (err error) {
	if capture == nil {
		return errors.New("capture is nil")
	}
	return s.modify(func(conf *config.Config) error {
		conf.Capture = *capture
		return nil
	})
}

// GetDNS returns how the TUN and TPROXY entries serve DNS
// #route:"GET /dns"#
func (s *ConfigsService) GetDNS() (dns *config.DNS, err error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	return &conf.DNS, nil
}

// UpdateDNS replaces how the TUN and TPROXY entries serve DNS
// #route:"PUT /dns"#
func (s *ConfigsService) UpdateDNS(dns *config.DNS) (err error) {
	if dns == nil {
		return errors.New("dns is nil")
	}
	return s.modify(func(conf *config.Config) error {
		conf.DNS = *dns
		return nil
	})
}

// GetIP returns the IP families the TUN and TPROXY entries use
// #route:"GET /ip"#
func (s *ConfigsService) GetIP() (ip *config.IP, err error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	return &conf.IP, nil
}

// UpdateIP replaces the IP families the TUN and TPROXY entries use
// #route:"PUT /ip"#
func (s *ConfigsService) UpdateIP(ip *config.IP) (err error) {
	if ip == nil {
		return errors.New("ip is nil")
	}
	return s.modify(func(conf *config.Config) error {
		conf.IP = *ip
		return nil
	})
}

// RawConfig carries config.yaml verbatim.
type RawConfig struct {
	YAML string `json:"yaml"`
}

// GetRaw the config.yaml text
// #route:"GET /raw"#
func (s *ConfigsService) GetRaw() (raw *RawConfig, err error) {
	data, err := s.store.LoadRaw()
	if err != nil {
		return nil, err
	}
	return &RawConfig{YAML: string(data)}, nil
}

// UpdateRaw replaces config.yaml with the given text
// #route:"PUT /raw"#
func (s *ConfigsService) UpdateRaw(raw *RawConfig) (err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if raw == nil || strings.TrimSpace(raw.YAML) == "" {
		return errors.New("config is empty")
	}
	data := []byte(raw.YAML)
	var conf config.Config
	if err := yaml.Unmarshal(data, &conf); err != nil {
		return err
	}
	if err := config.Validate(&conf); err != nil {
		return err
	}
	if err := s.store.SaveRaw(data); err != nil {
		return err
	}
	return s.reload()
}

// Status of the running proxy
// #route:"GET /status"#
func (s *ConfigsService) Status() (status *api.Status, err error) {
	st := s.runtime.Status()
	return &st, nil
}
