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
	// ExplainTUN tells how a TUN of the settings would split its traffic, see TUNExplanation.
	ExplainTUN(settings config.TUN) (TUNExplanation, error)
	// ExplainTPROXY tells how a TPROXY capture of the settings would split its traffic, see TPROXYExplanation.
	ExplainTPROXY(settings config.TPROXY) (TPROXYExplanation, error)
}

// TUNExplanation is how a TUN splits its traffic between the system and JumpWay: the routes its rules generate,
// which take the traffic into the TUN by its destination alone, and the rules JumpWay still decides those flows by.
type TUNExplanation struct {
	// Routes are the destinations routed into the TUN, merged.
	Routes []string `json:"routes"`
	// Process are the rules JumpWay decides the flows of the routes by, in order.
	Process ProcessRules `json:"process"`
}

// ProcessRules are the rules JumpWay matches the flows by in its own process, with github.com/wzshiming/netflow/rule, in
// order: the first that matches decides, and a flow none matches is let through.
type ProcessRules struct {
	Rules []ProcessRule `json:"rules"`
	// Sets are the sets the rules name, in the order they first name them, with their networks.
	Sets []ProcessSet `json:"sets"`
}

// ProcessRule is one rule JumpWay matches flows by, as it reads it.
type ProcessRule struct {
	// Rule is the rule as it is written.
	Rule string `json:"rule"`
	// Action is capture (through the rule's way), pass (directly) or reject.
	Action string `json:"action"`
	// Name, of a capture rule, names the flows it captures.
	Name string `json:"name,omitempty"`
	// Network is tcp or udp; empty matches both.
	Network string `json:"network,omitempty"`
	// Protocol is the protocol the flow is told to be from what its client sends first; empty matches every one.
	Protocol string `json:"protocol,omitempty"`
	// Ports are the destination ports and ranges; empty matches every port.
	Ports []string `json:"ports,omitempty"`
	// Destinations are the networks, domains and sets, after @, of the destinations; empty matches every one.
	Destinations []string `json:"destinations,omitempty"`
	// SourcePorts are the source ports and ranges; empty matches every port.
	SourcePorts []string `json:"source_ports,omitempty"`
	// Sources are the networks and sets, after @, of the sources; empty matches every one.
	Sources []string `json:"sources,omitempty"`
	// Sniffs tells that the flow is read first, for its protocol or its domain, before the rule can decide.
	Sniffs bool `json:"sniffs,omitempty"`
}

// ProcessSet is a set the rules name and its networks.
type ProcessSet struct {
	Name     string   `json:"name"`
	Networks []string `json:"networks"`
}

// TPROXYExplanation is how a TPROXY capture splits its traffic between the packet filter and JumpWay, for both IP families
// together: what differs between them is told by the families of each socket and rule, and by the sets, whose networks are
// split by family.
type TPROXYExplanation struct {
	// Backend is the packet filter that installs the rules.
	Backend string `json:"backend"`
	// Sockets are those the packet filter redirects the traffic to; a socket has the same port in every family.
	Sockets []TPROXYSocket `json:"sockets"`
	// Rules are the rules the packet filter installs, in order: the first that matches the traffic of its network decides,
	// and the traffic none matches is let through. The traffic of JumpWay itself is let through before them.
	Rules []TPROXYRule `json:"rules"`
	// Sets are the sets the rules name, in the order they first name them, with their networks by family.
	Sets []TPROXYSet `json:"sets"`
	// Process are the rules JumpWay decides the captured flows by: one entry for every family when they are the same in
	// each, or one for each family.
	Process []TPROXYProcess `json:"process"`
	// Families are the families whose traffic a rule captures or rejects, IPv4 first, with the commands the backend runs.
	Families []TPROXYFamily `json:"families"`
}

// TPROXYSocket is the listener, or a socket of UDP, the captured traffic is redirected to.
type TPROXYSocket struct {
	// Network is tcp or udp.
	Network string `json:"network"`
	// Target is the destination port of the datagrams of a socket of one port; 0 for every port.
	Target uint16 `json:"target,omitempty"`
	// Port is the socket's port; those the system picks are shown as placeholders from 65001 on.
	Port int `json:"port"`
	// Families are the families the socket is opened for.
	Families []string `json:"families"`
}

// TPROXYRule is a rule the packet filter installs.
type TPROXYRule struct {
	// Rule is the TPROXY rule it is installed for, as JumpWay reads it. The packet filter matches a rule that sniffs by its
	// addresses and ports alone, and JumpWay then matches its protocol and domains, see TPROXYExplanation.Process.
	Rule ProcessRule `json:"rule"`
	// Networks are tcp, udp or both, which the rule does alike.
	Networks []string `json:"networks"`
	// Action is capture, which redirects the traffic to the socket of Port, pass or reject.
	Action string `json:"action"`
	// Port is the port of the socket of a capture rule.
	Port int `json:"port,omitempty"`
	// Families are the families the rule is installed for: a family whose addresses the rule has none of, or whose
	// traffic an earlier rule decides all of, has none.
	Families []string `json:"families"`
}

// TPROXYSet is a set the rules name and its networks, by family.
type TPROXYSet struct {
	Name string   `json:"name"`
	IPv4 []string `json:"ipv4"`
	IPv6 []string `json:"ipv6"`
}

// TPROXYProcess are the rules JumpWay decides the captured flows of Families by.
type TPROXYProcess struct {
	Families []string     `json:"families"`
	Rules    ProcessRules `json:"rules"`
}

// TPROXYFamily is what the backend runs for the traffic of one family.
type TPROXYFamily struct {
	// Family is IPv4 or IPv6.
	Family string `json:"family"`
	// System is what the backend installs, in order.
	System []TPROXYPart `json:"system"`
}

// TPROXYPart is one piece of what the backend installs: Text, which Command takes.
type TPROXYPart struct {
	Command string `json:"command"`
	Text    string `json:"text"`
	// Shared tells that every family runs this same part.
	Shared bool `json:"shared,omitempty"`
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

// ExplainTUN returns the routes the TUN settings generate and the rules JumpWay then decides their flows by, without saving the settings or opening anything
// #route:"POST /tun/explain"#
func (s *ConfigsService) ExplainTUN(tun *config.TUN) (explanation *TUNExplanation, err error) {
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
func (s *ConfigsService) ExplainTPROXY(tproxy *config.TPROXY) (explanation *TPROXYExplanation, err error) {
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
