package config

import (
	"fmt"
	"slices"
	"strings"

	"github.com/wzshiming/jumpway/route"
)

// validateLists checks the lists of the config: their names and their sources.
func validateLists(prefix string, lists []List) error {
	names := make(map[string]struct{}, len(lists))
	for i, list := range lists {
		field := fmt.Sprintf("%s[%d]", prefix, i)
		if err := route.CheckListName(list.Name); err != nil {
			return fmt.Errorf("%s.name: %w", field, err)
		}
		if _, ok := names[list.Name]; ok {
			return fmt.Errorf("%s.name: duplicate list name %q", field, list.Name)
		}
		names[list.Name] = struct{}{}
		if _, err := list.List(""); err != nil {
			return fmt.Errorf("%s: %w", field, err)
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
	if err := c.validateFork(prefix, rule.Forward.Routes); err != nil {
		return err
	}
	if loop := c.routedLoop(rule.Name, nil); loop != nil {
		return fmt.Errorf("%s hand connections round a loop of rules: %s", prefix, strings.Join(loop, " → "))
	}
	return nil
}

// routedLoop returns the rules from name whose routes hand connections, rule to rule, back to one of them, see
// Route.Rule; nil when none do. path are the rules that lead to name.
func (c *Config) routedLoop(name string, path []string) []string {
	if slices.Contains(path, name) {
		return append(path, name)
	}
	rule, ok := c.RuleNamed(name)
	if !ok {
		return nil
	}
	path = append(path, name)
	for _, next := range rule.Forward.RoutedRules() {
		if loop := c.routedLoop(next, slices.Clone(path)); loop != nil {
			return loop
		}
	}
	return nil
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
		if r.Rule != "" {
			if r.Action != "" || len(r.Way) != 0 || len(r.Routes) != 0 {
				return fmt.Errorf("%s.rule %q ends the path: it takes no way, no routes and no action", field, r.Rule)
			}
			if err := c.validateProxyRule(field+".rule", r.Rule); err != nil {
				return err
			}
		}
		if err := c.validateWay(field+".way", r.Way); err != nil {
			return err
		}
		var missing string
		r.Match.Expr().Walk(func(expr route.Expr) {
			for _, name := range expr.Kinds[route.KindList] {
				if _, ok := c.ListNamed(name); !ok && missing == "" && route.CheckListName(name) == nil {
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
