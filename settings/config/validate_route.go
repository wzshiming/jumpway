package config

import (
	"fmt"
)

// validateRoutes checks the routes of the forward way of the rule at index i: only a proxy rule has them.
func (c *Config) validateRoutes(i int, rule Rule) error {
	if len(rule.Forward.Routes) == 0 {
		return nil
	}
	prefix := ruleField(i, "forward.routes")
	if !rule.Forward.IsProxy() {
		return fmt.Errorf("%s is only used by proxy rules", prefix)
	}
	if err := c.validateFork(prefix, rule.Forward.Routes); err != nil {
		return err
	}
	return nil
}

// validateFork checks that the rules the routes hand connections to are proxy rules.
func (c *Config) validateFork(prefix string, routes []Route) error {
	for index, r := range routes {
		field := fmt.Sprintf("%s[%d]", prefix, index)
		if err := c.validateProxyRule(field+".rule", r.Rule); err != nil {
			return err
		}
		if err := c.validateFork(field+".routes", r.Routes); err != nil {
			return err
		}
	}
	return nil
}
