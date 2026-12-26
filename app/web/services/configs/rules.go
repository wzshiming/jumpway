package configs

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/config"
)

// ruleIndex is the index of the rule called name, or -1.
func ruleIndex(conf *settings.Settings, name string) int {
	return slices.IndexFunc(conf.Rules, func(candidate config.Rule) bool {
		return candidate.Name == name
	})
}

// ruleNotFound is the error for a rule name the config lacks.
func ruleNotFound(name string) error {
	return fmt.Errorf("rule %q not found", name)
}

// checkRuleNameFree refuses a rule name the config already holds.
func checkRuleNameFree(conf *settings.Settings, name string) error {
	if ruleIndex(conf, name) != -1 {
		return fmt.Errorf("rule %q already exists", name)
	}
	return nil
}

// checkRuleNameAddressable refuses "." and "..": a URL path resolves them away, so the rule could not be read,
// changed or deleted at /rules/{name} afterwards. Only this API refuses them; a config file that has one still
// loads.
func checkRuleNameAddressable(name string) error {
	if name == "." || name == ".." {
		return fmt.Errorf("rule name %q cannot be used in a URL", name)
	}
	return nil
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
	if err := checkRuleNameAddressable(r.Name); err != nil {
		return err
	}
	return s.modify(func(conf *settings.Settings) error {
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

// UpdateRule replaces one rule (renames it when the body name differs, and the fields that name it with it)
// #route:"PUT /rules/{name}"#
func (s *ConfigsService) UpdateRule(name string /* #name:"name"# */, r *config.Rule) (err error) {
	if r == nil {
		return errors.New("rule is nil")
	}
	return s.modify(func(conf *settings.Settings) error {
		index := ruleIndex(conf, name)
		if index == -1 {
			return ruleNotFound(name)
		}
		replacement := *r
		if replacement.Name == "" {
			replacement.Name = name
		}
		if replacement.Name != name {
			if err := checkRuleNameAddressable(replacement.Name); err != nil {
				return err
			}
			if err := checkRuleNameFree(conf, replacement.Name); err != nil {
				return err
			}
			// What names the rule follows it: the capture would otherwise stop, and the DNS and download rules refuse.
			conf.RenameRuleReferences(name, replacement.Name)
		}
		conf.Rules[index] = replacement
		return nil
	})
}

// DeleteRule removes one rule
// #route:"DELETE /rules/{name}"#
func (s *ConfigsService) DeleteRule(name string /* #name:"name"# */) (err error) {
	return s.modify(func(conf *settings.Settings) error {
		index := ruleIndex(conf, name)
		if index == -1 {
			return ruleNotFound(name)
		}
		conf.Rules = slices.Delete(conf.Rules, index, index+1)
		return nil
	})
}
