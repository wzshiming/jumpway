package configs

import (
	"errors"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/appapi"
	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/config"
)

// getSection loads the config and returns the section pick selects.
func getSection[T any](s *ConfigsService, pick func(conf *settings.Settings) *T) (*T, error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	return pick(conf), nil
}

// setSection replaces the section pick selects with v; name is the section in the error for a nil v.
func setSection[T any](s *ConfigsService, name string, v *T, pick func(conf *settings.Settings) *T) error {
	if v == nil {
		return errors.New(name + " is nil")
	}
	return s.modify(func(conf *settings.Settings) error {
		*pick(conf) = *v
		return nil
	})
}

// GetWebUI returns the web UI listen address
// #route:"GET /web-ui"#
func (s *ConfigsService) GetWebUI() (address *config.Address, err error) {
	return getSection(s, func(conf *settings.Settings) *config.Address { return &conf.WebUI })
}

// UpdateWebUI changes the web UI listen address
// #route:"PUT /web-ui"#
func (s *ConfigsService) UpdateWebUI(address *config.Address) (err error) {
	return setSection(s, "web_ui", address, func(conf *settings.Settings) *config.Address { return &conf.WebUI })
}

// GetNoProxy returns the bypass lists
// #route:"GET /no-proxy"#
func (s *ConfigsService) GetNoProxy() (noProxy *config.NoProxy, err error) {
	return getSection(s, func(conf *settings.Settings) *config.NoProxy { return &conf.NoProxy })
}

// UpdateNoProxy replaces the bypass lists
// #route:"PUT /no-proxy"#
func (s *ConfigsService) UpdateNoProxy(noProxy *config.NoProxy) (err error) {
	return setSection(s, "no-proxy", noProxy, func(conf *settings.Settings) *config.NoProxy { return &conf.NoProxy })
}

// GetSystemProxy returns how the system proxy is set to a rule, and what Copy Proxy Command of the tray copies
// #route:"GET /system-proxy"#
func (s *ConfigsService) GetSystemProxy() (systemProxy *settings.SystemProxy, err error) {
	return getSection(s, func(conf *settings.Settings) *settings.SystemProxy { return &conf.SystemProxy })
}

// UpdateSystemProxy replaces how the system proxy is set to a rule, and what Copy Proxy Command of the tray copies
// #route:"PUT /system-proxy"#
func (s *ConfigsService) UpdateSystemProxy(systemProxy *settings.SystemProxy) (err error) {
	return setSection(s, "system_proxy", systemProxy, func(conf *settings.Settings) *settings.SystemProxy { return &conf.SystemProxy })
}

// CopyCommandsRequest is the settings, saved or not, to expand the copy commands of, and the rule to expand them for.
type CopyCommandsRequest struct {
	// Rule names a local HTTP proxy rule; empty takes the rule the system proxy is on, else the first such rule.
	Rule string `json:"rule,omitempty"`
	// SystemProxy are the settings whose copy commands and PAC are expanded.
	SystemProxy settings.SystemProxy `json:"system_proxy"`
}

// CopyCommands returns the copy commands of the settings, saved or not, as Copy Proxy Command of the tray would copy them for a local HTTP proxy rule, with its address and the no_proxy list as it runs
// #route:"POST /system-proxy/copy-commands"#
func (s *ConfigsService) CopyCommands(request *CopyCommandsRequest) (commands *appapi.CopyCommands, err error) {
	if request == nil {
		return nil, errors.New("request is nil")
	}
	expanded := s.control.CopyCommands(request.SystemProxy, request.Rule)
	return &expanded, nil
}

// GetIPLocation returns the IP location databases and update interval
// #route:"GET /ip-location"#
func (s *ConfigsService) GetIPLocation() (ipLocation *config.IPLocation, err error) {
	return getSection(s, func(conf *settings.Settings) *config.IPLocation { return &conf.IPLocation })
}

// UpdateIPLocation replaces the IP location databases and update interval
// #route:"PUT /ip-location"#
func (s *ConfigsService) UpdateIPLocation(ipLocation *config.IPLocation) (err error) {
	return setSection(s, "ip-location", ipLocation, func(conf *settings.Settings) *config.IPLocation { return &conf.IPLocation })
}

// GetDefaultSettings returns the defaults of the config, what the items that leave a field empty take for it: the rule the IP location databases, the URL sources of the lists and the URL hosts files of the DNS download through, and how often those sources and hosts files are downloaded again
// #route:"GET /default-settings"#
func (s *ConfigsService) GetDefaultSettings() (defaults *config.Defaults, err error) {
	return getSection(s, func(conf *settings.Settings) *config.Defaults { return &conf.Defaults })
}

// UpdateDefaultSettings replaces the defaults of the config, what the items that leave a field empty take for it: the rule the IP location databases, the URL sources of the lists and the URL hosts files of the DNS download through, and how often those sources and hosts files are downloaded again
// #route:"PUT /default-settings"#
func (s *ConfigsService) UpdateDefaultSettings(defaults *config.Defaults) (err error) {
	return setSection(s, "defaults", defaults, func(conf *settings.Settings) *config.Defaults { return &conf.Defaults })
}

// GetUDP returns how the TUN and TPROXY entries and the SOCKS5 listeners carry UDP
// #route:"GET /udp"#
func (s *ConfigsService) GetUDP() (udp *config.UDP, err error) {
	return getSection(s, func(conf *settings.Settings) *config.UDP { return &conf.UDP })
}

// UpdateUDP replaces how the TUN and TPROXY entries and the SOCKS5 listeners carry UDP
// #route:"PUT /udp"#
func (s *ConfigsService) UpdateUDP(udp *config.UDP) (err error) {
	return setSection(s, "udp", udp, func(conf *settings.Settings) *config.UDP { return &conf.UDP })
}

// GetDNS returns the DNS by name, one of which may be the default, by which the TUN and TPROXY entries serve DNS
// #route:"GET /dns"#
func (s *ConfigsService) GetDNS() (dns *config.DNS, err error) {
	return getSection(s, func(conf *settings.Settings) *config.DNS { return &conf.DNS })
}

// UpdateDNS replaces the DNS (the rules that name a DNS it renames follow it)
// #route:"PUT /dns"#
func (s *ConfigsService) UpdateDNS(dns *settings.DNSChange) (err error) {
	if dns == nil {
		return errors.New("dns is nil")
	}
	return s.modify(func(conf *settings.Settings) error {
		dns.Apply(conf)
		return nil
	})
}

// GetFakeIP returns the fake addresses the TUN and TPROXY entries answer the A and AAAA queries they capture with
// #route:"GET /fake-ip"#
func (s *ConfigsService) GetFakeIP() (fakeIP *config.FakeIP, err error) {
	return getSection(s, func(conf *settings.Settings) *config.FakeIP { return &conf.FakeIP })
}

// UpdateFakeIP replaces the fake addresses the TUN and TPROXY entries answer the A and AAAA queries they capture with
// #route:"PUT /fake-ip"#
func (s *ConfigsService) UpdateFakeIP(fakeIP *config.FakeIP) (err error) {
	return setSection(s, "fake_ip", fakeIP, func(conf *settings.Settings) *config.FakeIP { return &conf.FakeIP })
}

// GetIP returns the IP families the TUN and TPROXY entries use
// #route:"GET /ip"#
func (s *ConfigsService) GetIP() (ip *config.IP, err error) {
	return getSection(s, func(conf *settings.Settings) *config.IP { return &conf.IP })
}

// UpdateIP replaces the IP families the TUN and TPROXY entries use
// #route:"PUT /ip"#
func (s *ConfigsService) UpdateIP(ip *config.IP) (err error) {
	return setSection(s, "ip", ip, func(conf *settings.Settings) *config.IP { return &conf.IP })
}

// GetDefaults returns the values the absent fields of the global options stand for on this machine
// #route:"GET /defaults"#
func (s *ConfigsService) GetDefaults() (defaults *api.Defaults, err error) {
	d := s.control.Defaults()
	return &d, nil
}
