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

// NewConfigsService returns the service that edits the config in store and has runtime reload it.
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
	return s.saveLocked(conf)
}

// saveLocked validates, saves and reloads conf; s.mu must be held.
func (s *ConfigsService) saveLocked(conf *config.Config) error {
	if err := config.Validate(conf); err != nil {
		return err
	}
	if err := s.store.Save(conf); err != nil {
		return err
	}
	return s.reload()
}

// getSection loads the config and returns the section pick selects.
func getSection[T any](s *ConfigsService, pick func(conf *config.Config) *T) (*T, error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	return pick(conf), nil
}

// setSection replaces the section pick selects with v; name is the section in the error for a nil v.
func setSection[T any](s *ConfigsService, name string, v *T, pick func(conf *config.Config) *T) error {
	if v == nil {
		return errors.New(name + " is nil")
	}
	return s.modify(func(conf *config.Config) error {
		*pick(conf) = *v
		return nil
	})
}

// ruleIndex is the index of the rule called name, or -1.
func ruleIndex(conf *config.Config, name string) int {
	return slices.IndexFunc(conf.Rules, func(candidate config.Rule) bool {
		return candidate.Name == name
	})
}

// ruleNotFound is the error for a rule name the config lacks.
func ruleNotFound(name string) error {
	return fmt.Errorf("rule %q not found", name)
}

// checkRuleNameFree refuses a rule name the config already holds.
func checkRuleNameFree(conf *config.Config, name string) error {
	if ruleIndex(conf, name) != -1 {
		return fmt.Errorf("rule %q already exists", name)
	}
	return nil
}

// Update the Config
// #route:"PUT /"#
func (s *ConfigsService) Update(conf *config.Config) (err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked(conf)
}

// Get the Config
// #route:"GET /"#
func (s *ConfigsService) Get() (conf *config.Config, err error) {
	return s.store.Load()
}

// GetWebUI returns the web UI listen address
// #route:"GET /web-ui"#
func (s *ConfigsService) GetWebUI() (address *config.Address, err error) {
	return getSection(s, func(conf *config.Config) *config.Address { return &conf.WebUI })
}

// UpdateWebUI changes the web UI listen address
// #route:"PUT /web-ui"#
func (s *ConfigsService) UpdateWebUI(address *config.Address) (err error) {
	return setSection(s, "web_ui", address, func(conf *config.Config) *config.Address { return &conf.WebUI })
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
		if err := checkRuleNameFree(conf, r.Name); err != nil {
			return err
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
	index := ruleIndex(conf, name)
	if index == -1 {
		return nil, ruleNotFound(name)
	}
	return &conf.Rules[index], nil
}

// UpdateRule replaces one rule (renames it when the body name differs)
// #route:"PUT /rules/{name}"#
func (s *ConfigsService) UpdateRule(name string /* #name:"name"# */, r *config.Rule) (err error) {
	if r == nil {
		return errors.New("rule is nil")
	}
	return s.modify(func(conf *config.Config) error {
		index := ruleIndex(conf, name)
		if index == -1 {
			return ruleNotFound(name)
		}
		replacement := *r
		if replacement.Name == "" {
			replacement.Name = name
		}
		if replacement.Name != name {
			if err := checkRuleNameFree(conf, replacement.Name); err != nil {
				return err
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
		index := ruleIndex(conf, name)
		if index == -1 {
			return ruleNotFound(name)
		}
		conf.Rules = slices.Delete(conf.Rules, index, index+1)
		return nil
	})
}

// GetNoProxy returns the bypass lists
// #route:"GET /no-proxy"#
func (s *ConfigsService) GetNoProxy() (noProxy *config.NoProxy, err error) {
	return getSection(s, func(conf *config.Config) *config.NoProxy { return &conf.NoProxy })
}

// UpdateNoProxy replaces the bypass lists
// #route:"PUT /no-proxy"#
func (s *ConfigsService) UpdateNoProxy(noProxy *config.NoProxy) (err error) {
	return setSection(s, "no-proxy", noProxy, func(conf *config.Config) *config.NoProxy { return &conf.NoProxy })
}

// GetIPLocation returns the IP location databases and update interval
// #route:"GET /ip-location"#
func (s *ConfigsService) GetIPLocation() (ipLocation *config.IPLocation, err error) {
	return getSection(s, func(conf *config.Config) *config.IPLocation { return &conf.IPLocation })
}

// UpdateIPLocation replaces the IP location databases and update interval
// #route:"PUT /ip-location"#
func (s *ConfigsService) UpdateIPLocation(ipLocation *config.IPLocation) (err error) {
	return setSection(s, "ip-location", ipLocation, func(conf *config.Config) *config.IPLocation { return &conf.IPLocation })
}

// GetUDP returns how the TUN and TPROXY entries and the SOCKS5 listeners carry UDP
// #route:"GET /udp"#
func (s *ConfigsService) GetUDP() (udp *config.UDP, err error) {
	return getSection(s, func(conf *config.Config) *config.UDP { return &conf.UDP })
}

// UpdateUDP replaces how the TUN and TPROXY entries and the SOCKS5 listeners carry UDP
// #route:"PUT /udp"#
func (s *ConfigsService) UpdateUDP(udp *config.UDP) (err error) {
	return setSection(s, "udp", udp, func(conf *config.Config) *config.UDP { return &conf.UDP })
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
	return getSection(s, func(conf *config.Config) *config.TUN { return &conf.TUN })
}

// UpdateTUN replaces the settings of the virtual network interface the TUN entry opens
// #route:"PUT /tun"#
func (s *ConfigsService) UpdateTUN(tun *config.TUN) (err error) {
	return setSection(s, "tun", tun, func(conf *config.Config) *config.TUN { return &conf.TUN })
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
	return getSection(s, func(conf *config.Config) *config.TPROXY { return &conf.TPROXY })
}

// UpdateTPROXY replaces the settings of the transparent proxy capture the TPROXY entry installs
// #route:"PUT /tproxy"#
func (s *ConfigsService) UpdateTPROXY(tproxy *config.TPROXY) (err error) {
	return setSection(s, "tproxy", tproxy, func(conf *config.Config) *config.TPROXY { return &conf.TPROXY })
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

// GetCapture returns the capture entry, TUN or TPROXY, that captures this machine's traffic, and the rule that carries it
// #route:"GET /capture"#
func (s *ConfigsService) GetCapture() (capture *config.Capture, err error) {
	return getSection(s, func(conf *config.Config) *config.Capture { return &conf.Capture })
}

// UpdateCapture selects the capture entry, TUN or TPROXY, and the rule that carries it; an empty mode turns both off
// #route:"PUT /capture"#
func (s *ConfigsService) UpdateCapture(capture *config.Capture) (err error) {
	return setSection(s, "capture", capture, func(conf *config.Config) *config.Capture { return &conf.Capture })
}

// GetDNS returns how the TUN and TPROXY entries serve DNS
// #route:"GET /dns"#
func (s *ConfigsService) GetDNS() (dns *config.DNS, err error) {
	return getSection(s, func(conf *config.Config) *config.DNS { return &conf.DNS })
}

// UpdateDNS replaces how the TUN and TPROXY entries serve DNS
// #route:"PUT /dns"#
func (s *ConfigsService) UpdateDNS(dns *config.DNS) (err error) {
	return setSection(s, "dns", dns, func(conf *config.Config) *config.DNS { return &conf.DNS })
}

// GetIP returns the IP families the TUN and TPROXY entries use
// #route:"GET /ip"#
func (s *ConfigsService) GetIP() (ip *config.IP, err error) {
	return getSection(s, func(conf *config.Config) *config.IP { return &conf.IP })
}

// UpdateIP replaces the IP families the TUN and TPROXY entries use
// #route:"PUT /ip"#
func (s *ConfigsService) UpdateIP(ip *config.IP) (err error) {
	return setSection(s, "ip", ip, func(conf *config.Config) *config.IP { return &conf.IP })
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
