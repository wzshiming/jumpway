package configs

import (
	"errors"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/config"
)

// GetCapture returns the transparent proxy: the rule that carries it, empty while it is off, and its mode, tun, tproxy or auto, which entries run and the default rules they take
// #route:"GET /capture"#
func (s *ConfigsService) GetCapture() (capture *config.Capture, err error) {
	return getSection(s, func(conf *settings.Settings) *config.Capture { return &conf.Capture })
}

// UpdateCapture replaces the transparent proxy: the rule that carries it, an empty one turning it off, and its mode, which entries run and the default rules they take
// #route:"PUT /capture"#
func (s *ConfigsService) UpdateCapture(capture *config.Capture) (err error) {
	return setSection(s, "capture", capture, func(conf *settings.Settings) *config.Capture { return &conf.Capture })
}

// GetTUN returns the settings of the virtual network interface the TUN entry opens
// #route:"GET /tun"#
func (s *ConfigsService) GetTUN() (tun *config.TUN, err error) {
	return getSection(s, func(conf *settings.Settings) *config.TUN { return &conf.TUN })
}

// UpdateTUN replaces the settings of the virtual network interface the TUN entry opens
// #route:"PUT /tun"#
func (s *ConfigsService) UpdateTUN(tun *config.TUN) (err error) {
	return setSection(s, "tun", tun, func(conf *settings.Settings) *config.TUN { return &conf.TUN })
}

// ExplainTUN returns the routes the TUN settings generate and the rules JumpWay then decides their flows by, without saving the settings or opening anything
// #route:"POST /tun/explain"#
func (s *ConfigsService) ExplainTUN(tun *config.TUN) (explanation *api.TUNExplanation, err error) {
	return explain(s, "tun", tun, func(conf *settings.Settings) *config.TUN { return &conf.TUN }, s.control.ExplainTUN)
}

// GetTPROXY returns the settings of the transparent proxy capture the TPROXY entry installs
// #route:"GET /tproxy"#
func (s *ConfigsService) GetTPROXY() (tproxy *config.TPROXY, err error) {
	return getSection(s, func(conf *settings.Settings) *config.TPROXY { return &conf.TPROXY })
}

// UpdateTPROXY replaces the settings of the transparent proxy capture the TPROXY entry installs
// #route:"PUT /tproxy"#
func (s *ConfigsService) UpdateTPROXY(tproxy *config.TPROXY) (err error) {
	return setSection(s, "tproxy", tproxy, func(conf *settings.Settings) *config.TPROXY { return &conf.TPROXY })
}

// ExplainTPROXY returns what the TPROXY settings install in the packet filter and the rules JumpWay then decides the captured flows by, without saving the settings or installing anything
// #route:"POST /tproxy/explain"#
func (s *ConfigsService) ExplainTPROXY(tproxy *config.TPROXY) (explanation *api.TPROXYExplanation, err error) {
	return explain(s, "tproxy", tproxy, func(conf *settings.Settings) *config.TPROXY { return &conf.TPROXY }, s.control.ExplainTPROXY)
}

// explain validates draft in the stored config, in the section pick selects, as saving it would, then has run explain it;
// name is the section in the error for a nil draft. What the draft may name, such as the sets of the compatibility
// options, and what it must agree with, such as the IP families, is in the rest of the config.
func explain[S, E any](s *ConfigsService, name string, draft *S, pick func(conf *settings.Settings) *S, run func(section S) (E, error)) (*E, error) {
	if draft == nil {
		return nil, errors.New(name + " is nil")
	}
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	*pick(conf) = *draft
	if err := s.control.Check(conf); err != nil {
		return nil, err
	}
	e, err := run(*draft)
	if err != nil {
		return nil, err
	}
	return &e, nil
}
