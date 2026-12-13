package configs

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/wzshiming/jumpway/config"
	"gopkg.in/yaml.v3"
)

// Status is what the web UI shows about the running app: the web UI listener and every enabled rule.
type Status struct {
	Address string       `json:"address"`
	Running bool         `json:"running"`
	Error   string       `json:"error,omitempty"`
	Rules   []RuleStatus `json:"rules"`
}

// RuleStatus is one rule's listener state; Attempt counts consecutive failed listen attempts.
type RuleStatus struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	// Tun is the TUN's interface name while the rule's TUN half is up.
	Tun string `json:"tun,omitempty"`
	// TProxy is the packet filter backend capturing for the rule while its TPROXY half is up.
	TProxy string `json:"tproxy,omitempty"`
	// Target is the fixed destination for port-forward rules; empty for proxy rules.
	Target  string `json:"target,omitempty"`
	Remote  bool   `json:"remote"`
	Running bool   `json:"running"`
	Attempt int    `json:"attempt,omitempty"`
	Error   string `json:"error,omitempty"`
}

// Defaults are the values the absent fields of the global options stand for on this machine.
// A field whose absence means something no value says, as udp.mode or udp.nat, is left out.
type Defaults struct {
	UDP    config.UDP    `json:"udp"`
	DNS    config.DNS    `json:"dns"`
	IP     config.IP     `json:"ip"`
	TUN    config.TUN    `json:"tun"`
	TPROXY config.TPROXY `json:"tproxy"`
}

// Runtime is the running proxy the service reloads and inspects.
type Runtime interface {
	Reload() error
	Status() Status
	Defaults() Defaults
}

// ConfigsService
// #path:"/configs/"#
type ConfigsService struct {
	store   *config.Store
	runtime Runtime
	mu      sync.Mutex
}

// NewConfigsService Create a new ConfigsService
func NewConfigsService(store *config.Store, runtime Runtime) *ConfigsService {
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
func (s *ConfigsService) GetDefaults() (defaults *Defaults, err error) {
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
func (s *ConfigsService) Status() (status *Status, err error) {
	st := s.runtime.Status()
	return &st, nil
}
