package configs

import (
	"errors"

	"github.com/wzshiming/jumpway/app/captureshare"
	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/config"
	"github.com/wzshiming/jumpway/settings/plugin"
)

// CaptureShare is a share of the traffic between the entries of the transparent proxy, TUN and TPROXY, and its
// definition: the mode that runs its entries and the rules each of them takes, every rule with the parts of the
// traffic it decides first, as the share writes them out.
type CaptureShare struct {
	// Assign is the entry that takes each part of the traffic; null for rules of one's own that no share writes out.
	Assign *captureshare.Assign `json:"assign"`
	// Mode runs the entries, tun, tproxy or auto.
	Mode string `json:"mode"`
	// Defaults tells that the entries take the default rules of the mode, no rules of their own.
	Defaults bool `json:"defaults"`
	// TUN and TPROXY are the rules of the entries the mode runs, none for the other.
	TUN    []captureshare.RuleRole `json:"tun"`
	TPROXY []captureshare.RuleRole `json:"tproxy"`
}

// GetCaptureShare returns the share of the traffic of the transparent proxy as the config holds it: its mode and the rules its entries take, of their own or the defaults, each with the parts of the traffic it decides, and the share these rules write out, null when they are of one's own
// #route:"GET /capture/share"#
func (s *ConfigsService) GetCaptureShare() (share *CaptureShare, err error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	plugins := conf.EnabledPlugins()
	capture := conf.Capture
	mode := capture.Mode
	if mode == "" {
		mode = config.CaptureTUN
	}
	share = &CaptureShare{Mode: mode, Defaults: len(conf.TUN.Rules) == 0 && len(conf.TPROXY.Rules) == 0, TUN: []captureshare.RuleRole{}, TPROXY: []captureshare.RuleRole{}}
	if a, ok := captureshare.MatchAssign(&conf.Config, plugins); ok {
		share.Assign = &a
	}
	if capture.Uses(config.CaptureTUN) {
		share.TUN = captureshare.DescribeRules(conf.TUN.WithDefaults(mode, plugins).Rules, plugins)
	}
	if capture.Uses(config.CaptureTPROXY) {
		share.TPROXY = captureshare.DescribeRules(conf.TPROXY.WithDefaults(mode, conf.IP, plugins).Rules, plugins)
	}
	return share, nil
}

// PreviewCaptureShare returns the definition of a share of the traffic, as UpdateCaptureShare would write it out, without saving it
// #route:"POST /capture/share/preview"#
func (s *ConfigsService) PreviewCaptureShare(assign *captureshare.Assign) (share *CaptureShare, err error) {
	if assign == nil || !assign.Valid() {
		return nil, errors.New("assign names tun or tproxy for each part, and the dns may be empty")
	}
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	return composeShare(*assign, conf.IP, conf.EnabledPlugins()), nil
}

// UpdateCaptureShare writes a share of the traffic out into the config: the mode that runs its entries, and the rules of each of them, which the TUN and TPROXY sections then hold as rules of their own, or none for the defaults of the mode; the rules of an entry the mode does not run are left as they are, as is the rule that carries the transparent proxy
// #route:"PUT /capture/share"#
func (s *ConfigsService) UpdateCaptureShare(assign *captureshare.Assign) (err error) {
	if assign == nil || !assign.Valid() {
		return errors.New("assign names tun or tproxy for each part, and the dns may be empty")
	}
	return s.modify(func(conf *settings.Settings) error {
		mode, tun, tproxy, defaults := captureshare.ComposeRules(*assign, conf.IP, conf.EnabledPlugins())
		conf.Capture.Mode = mode
		if mode == config.CaptureTUN {
			conf.Capture.Mode = ""
		}
		if defaults {
			tun, tproxy = nil, nil
		}
		if assign.Uses(config.CaptureTUN) {
			conf.TUN.Rules = tun
		}
		if assign.Uses(config.CaptureTPROXY) {
			conf.TPROXY.Rules = tproxy
		}
		return nil
	})
}

// composeShare is the definition of a, written out with plugins.
func composeShare(a captureshare.Assign, ip config.IP, plugins []plugin.Plugin) *CaptureShare {
	mode, tun, tproxy, defaults := captureshare.ComposeRules(a, ip, plugins)
	return &CaptureShare{Assign: &a, Mode: mode, Defaults: defaults, TUN: orEmpty(captureshare.DescribeRules(tun, plugins)), TPROXY: orEmpty(captureshare.DescribeRules(tproxy, plugins))}
}

func orEmpty[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}
