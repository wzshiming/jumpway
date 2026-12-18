package config

import (
	"fmt"
	"maps"
	"slices"

	"github.com/wzshiming/jumpway/route"
)

// validateLists checks the lists of the config: their names and their sources.
func (c *Config) validateLists(prefix string) error {
	for _, name := range slices.Sorted(maps.Keys(c.Lists)) {
		if err := route.CheckListName(name); err != nil {
			return fmt.Errorf("%s: %w", prefix, err)
		}
		if _, err := c.Lists[name].Source(""); err != nil {
			return fmt.Errorf("%s.%s: %w", prefix, name, err)
		}
		if err := c.validateProxyRule(prefix+"."+name+".download_rule", c.Lists[name].DownloadRule); err != nil {
			return err
		}
	}
	return nil
}

// validateRoutes checks the routes of the forward way of the rule at index i: only a proxy rule has them.
func (c *Config) validateRoutes(i int, rule Rule) error {
	if len(rule.Forward.Routes) == 0 {
		return nil
	}
	prefix := ruleField(i, "forward.routes")
	if !rule.Forward.IsProxy() {
		return fmt.Errorf("%s is only used by proxy rules", prefix)
	}
	return c.validateFork(prefix, rule.Forward.Routes)
}

// validateFork checks the routes of one fork, and those of the forks after their ways: each goes on through a way of
// its own, which may fork again, or has an action instead, and its conditions are of the kinds of package route, the
// lists they name those of the config.
func (c *Config) validateFork(prefix string, routes []Route) error {
	for index, r := range routes {
		field := fmt.Sprintf("%s[%d]", prefix, index)
		if r.Action != "" {
			if err := checkEnum(field+".action", r.Action, RouteDirect, RouteReject); err != nil {
				return err
			}
			if len(r.Way) != 0 || len(r.Routes) != 0 {
				return fmt.Errorf("%s.action %q ends the path: it takes no way and no routes", field, r.Action)
			}
		}
		if err := validateWay(field+".way", r.Way); err != nil {
			return err
		}
		var missing string
		r.Match.Expr().Walk(func(expr route.Expr) {
			for _, name := range expr.Kinds[route.KindList] {
				if _, ok := c.Lists[name]; !ok && missing == "" && route.CheckListName(name) == nil {
					missing = name
				}
			}
		})
		if missing != "" {
			return fmt.Errorf("%s.match.list %q is not a list of lists", field, missing)
		}
	}
	if _, err := route.CompileExprs(RouteExprs(routes)); err != nil {
		return fmt.Errorf("%s%w", prefix, err)
	}
	for index, r := range routes {
		if err := c.validateFork(fmt.Sprintf("%s[%d].routes", prefix, index), r.Routes); err != nil {
			return err
		}
	}
	return nil
}
