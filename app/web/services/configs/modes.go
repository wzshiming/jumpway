package configs

import (
	"errors"
)

// ModeSelection is the rule a proxy mode runs from.
type ModeSelection struct {
	// Rule names the rule; empty turns the mode off.
	Rule string `json:"rule"`
}

// UpdateMode makes the named rule the one the proxy mode, system-proxy, tun or tproxy, runs from, or turns the mode off for an empty rule, as the tray does: selecting tun or tproxy turns the other off and is saved in the config, the system proxy is not; the status tells the modes
// #route:"PUT /modes/{mode}"#
func (s *ConfigsService) UpdateMode(mode string /* #name:"mode"# */, selection *ModeSelection) (err error) {
	if selection == nil {
		return errors.New("mode selection is nil")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runtime.SelectMode(mode, selection.Rule)
}

// LanguageSelection is the language the tray and the web UI show.
type LanguageSelection struct {
	// Language is en or zh; empty follows the system JumpWay runs on.
	Language string `json:"language"`
}

// UpdateLanguage makes the tray and the web UI show the language, en or zh, or that of the system for an empty one, saving it in the config; the status tells the language
// #route:"PUT /language"#
func (s *ConfigsService) UpdateLanguage(language *LanguageSelection) (err error) {
	if language == nil {
		return errors.New("language selection is nil")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runtime.SelectLanguage(language.Language)
}
