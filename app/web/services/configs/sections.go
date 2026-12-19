package configs

import (
	"errors"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
)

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

// DownloadRuleSelection is the default download rule of the config, see config.Config.DownloadRule.
type DownloadRuleSelection struct {
	// Rule names the proxy rule whose forward way downloads the IP location databases, the URL sources of the lists
	// and the URL hosts files of the DNS that name no download_rule of their own and are not download_direct; empty
	// downloads them directly.
	Rule string `json:"rule"`
}

// GetDownloadRule returns the default download rule, the proxy rule the IP location databases, the URL sources of the lists and the URL hosts files of the DNS download through when they choose none of their own; empty, they download directly
// #route:"GET /download-rule"#
func (s *ConfigsService) GetDownloadRule() (downloadRule *DownloadRuleSelection, err error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	return &DownloadRuleSelection{Rule: conf.DownloadRule}, nil
}

// UpdateDownloadRule replaces the default download rule, the proxy rule the IP location databases, the URL sources of the lists and the URL hosts files of the DNS download through when they choose none of their own; an empty rule has them download directly
// #route:"PUT /download-rule"#
func (s *ConfigsService) UpdateDownloadRule(downloadRule *DownloadRuleSelection) (err error) {
	if downloadRule == nil {
		return errors.New("download rule selection is nil")
	}
	return s.modify(func(conf *config.Config) error {
		conf.DownloadRule = downloadRule.Rule
		return nil
	})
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

// GetDNS returns the DNS by name, one of which may be the default, by which the TUN and TPROXY entries serve DNS
// #route:"GET /dns"#
func (s *ConfigsService) GetDNS() (dns *config.DNS, err error) {
	return getSection(s, func(conf *config.Config) *config.DNS { return &conf.DNS })
}

// UpdateDNS replaces the DNS (the rules that name a DNS it renames follow it)
// #route:"PUT /dns"#
func (s *ConfigsService) UpdateDNS(dns *config.DNSChange) (err error) {
	if dns == nil {
		return errors.New("dns is nil")
	}
	return s.modify(func(conf *config.Config) error {
		dns.Apply(conf)
		return nil
	})
}

// GetFakeIP returns the fake addresses the TUN and TPROXY entries answer the A and AAAA queries they capture with
// #route:"GET /fake-ip"#
func (s *ConfigsService) GetFakeIP() (fakeIP *config.FakeIP, err error) {
	return getSection(s, func(conf *config.Config) *config.FakeIP { return &conf.FakeIP })
}

// UpdateFakeIP replaces the fake addresses the TUN and TPROXY entries answer the A and AAAA queries they capture with
// #route:"PUT /fake-ip"#
func (s *ConfigsService) UpdateFakeIP(fakeIP *config.FakeIP) (err error) {
	return setSection(s, "fake_ip", fakeIP, func(conf *config.Config) *config.FakeIP { return &conf.FakeIP })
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

// GetDefaults returns the values the absent fields of the global options stand for on this machine
// #route:"GET /defaults"#
func (s *ConfigsService) GetDefaults() (defaults *api.Defaults, err error) {
	d := s.runtime.Defaults()
	return &d, nil
}
