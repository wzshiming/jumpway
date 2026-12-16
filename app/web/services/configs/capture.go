package configs

import (
	"errors"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
)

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
	return explain("tun", tun, func(tun config.TUN) *config.Config { return &config.Config{TUN: tun} }, s.runtime.ExplainTUN)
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
	return explain("tproxy", tproxy, func(tproxy config.TPROXY) *config.Config { return &config.Config{TPROXY: tproxy} }, s.runtime.ExplainTPROXY)
}

// explain validates draft as the only section of a config, then has run explain it; name is the section in the error for a nil draft.
func explain[S, E any](name string, draft *S, wrap func(section S) *config.Config, run func(section S) (E, error)) (*E, error) {
	if draft == nil {
		return nil, errors.New(name + " is nil")
	}
	if err := config.Validate(wrap(*draft)); err != nil {
		return nil, err
	}
	e, err := run(*draft)
	if err != nil {
		return nil, err
	}
	return &e, nil
}
