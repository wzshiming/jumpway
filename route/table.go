package route

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sort"
	"sync"
)

// Result is what a Condition, a route or a Table tells of a Request.
type Result uint8

const (
	// No is the Request it does not match.
	No Result = iota
	// Yes is the Request it matches.
	Yes
	// Sniff is the Request that was not sniffed, which it matches or not by what sniffing finds.
	Sniff
)

// Condition is the values of one kind a route matches a connection by.
type Condition interface {
	// Match tells whether r is one of them, asking env for what r does not hold. It answers Sniff only for an r that
	// is not Sniffed.
	Match(ctx context.Context, env *Env, r *Request) Result
}

// ConditionFunc is a func as a Condition.
type ConditionFunc func(ctx context.Context, env *Env, r *Request) Result

func (f ConditionFunc) Match(ctx context.Context, env *Env, r *Request) Result { return f(ctx, env, r) }

// Any is the Condition that matches what one of conditions does: Yes with the first that does, or else Sniff when one
// may once the Request is sniffed. Without conditions it matches nothing.
func Any(conditions ...Condition) Condition {
	return ConditionFunc(func(ctx context.Context, env *Env, r *Request) Result {
		result := No
		for _, condition := range conditions {
			switch condition.Match(ctx, env, r) {
			case Yes:
				return Yes
			case Sniff:
				result = Sniff
			}
		}
		return result
	})
}

// Kind is a kind of condition, which the routes name by Name.
type Kind struct {
	// Name is the key of the kind in the match of a route, made of lower-case letters, digits and "_".
	Name string
	// Compile checks the values a route lists for the kind, at least one, and returns the Condition that matches any of them.
	Compile func(values []string) (Condition, error)
	// Values are the values a kind is chosen from, as the protocols or the countries; nil for a kind whose values are
	// written, as the domains. They are what the interfaces offer to choose among: Compile is what refuses a value.
	Values []string
	// Sniffs tells that a Condition of the kind may answer Sniff, see Table.Sniffs.
	Sniffs bool
	// Cost orders the conditions of a route: those of a lower one are asked first, so that a condition that reads the
	// Request alone can spare one that asks the Env.
	Cost int
}

// The costs of the kinds, see Kind.Cost.
const (
	// CostRequest is that of a kind that reads the Request alone.
	CostRequest = 0
	// CostList is that of a kind that looks into the lists.
	CostList = 10
	// CostAddress is that of a kind that needs the addresses of the destination, which a domain is resolved for.
	CostAddress = 20
	// CostLocation is that of a kind that needs to locate those addresses.
	CostLocation = 30
)

var (
	kindsMu sync.RWMutex
	kinds   = map[string]Kind{}
)

// Register makes k a kind the routes can name. It panics on a kind without a name or a Compile, and on a name taken.
func Register(k Kind) {
	if k.Name == "" || k.Compile == nil {
		panic("route: Register of a kind without a name or a Compile")
	}
	kindsMu.Lock()
	defer kindsMu.Unlock()
	if _, ok := kinds[k.Name]; ok {
		panic(fmt.Sprintf("route: Register of the kind %q twice", k.Name))
	}
	kinds[k.Name] = k
}

// Kinds are the names of the kinds registered, sorted.
func Kinds() []string {
	kindsMu.RLock()
	defer kindsMu.RUnlock()
	return slices.Sorted(maps.Keys(kinds))
}

// KindOf returns the kind registered as name.
func KindOf(name string) (Kind, bool) { return kindOf(name) }

// kindOf returns the kind of a name.
func kindOf(name string) (Kind, bool) {
	kindsMu.RLock()
	defer kindsMu.RUnlock()
	k, ok := kinds[name]
	return k, ok
}

// Match is the conditions of a route as it is written: the values of each kind it names. A route without any matches
// every connection.
type Match map[string][]string

// route is a compiled Match: its conditions in the order they are asked.
type route struct {
	conditions []Condition
	sniffs     bool
}

// Table is the routes of a rule, compiled. It is only read once made, and may match many requests at once.
type Table struct {
	routes []route
	sniffs bool
}

// Compile returns the Table of matches, in their order. It fails on a kind that is not registered, on a kind without
// values and on values its kind refuses; the error names the index of the route and the kind.
func Compile(matches []Match) (*Table, error) {
	t := &Table{routes: make([]route, len(matches))}
	for i, match := range matches {
		compiled, err := compile(match)
		if err != nil {
			return nil, fmt.Errorf("[%d].match.%w", i, err)
		}
		t.routes[i] = compiled
		t.sniffs = t.sniffs || compiled.sniffs
	}
	return t, nil
}

// compile returns the route of match; its error starts with the kind at fault.
func compile(match Match) (route, error) {
	type condition struct {
		Kind
		Condition
	}
	conditions := make([]condition, 0, len(match))
	for _, name := range slices.Sorted(maps.Keys(match)) {
		kind, ok := kindOf(name)
		if !ok {
			return route{}, fmt.Errorf("%s is not a kind of condition, which are %v", name, Kinds())
		}
		values := match[name]
		if len(values) == 0 {
			return route{}, fmt.Errorf("%s has no values", name)
		}
		c, err := kind.Compile(values)
		if err != nil {
			return route{}, fmt.Errorf("%s: %w", name, err)
		}
		conditions = append(conditions, condition{kind, c})
	}
	sort.SliceStable(conditions, func(i, j int) bool { return conditions[i].Cost < conditions[j].Cost })
	var compiled route
	for _, c := range conditions {
		compiled.conditions = append(compiled.conditions, c.Condition)
		compiled.sniffs = compiled.sniffs || c.Sniffs
	}
	return compiled, nil
}

// Check reports why match is not the conditions of a route, as Compile does.
func Check(match Match) error {
	_, err := compile(match)
	return err
}

// Len is the number of routes of t.
func (t *Table) Len() int {
	if t == nil {
		return 0
	}
	return len(t.routes)
}

// Sniffs reports whether a route of t matches by what sniffing tells of a connection, its protocol or its domain: a
// Table that does not never answers Sniff.
func (t *Table) Sniffs() bool { return t != nil && t.sniffs }

// Match returns the index of the first route of t that matches r, with Yes. Without one it returns -1, with No, or
// with Sniff when the first route that may match r depends on what sniffing finds, which r, not Sniffed, does not
// hold yet. env answers what the conditions ask; a nil t has no routes.
func (t *Table) Match(ctx context.Context, env *Env, r *Request) (int, Result) {
	if t == nil {
		return -1, No
	}
	for i := range t.routes {
		switch t.routes[i].match(ctx, env, r) {
		case Yes:
			return i, Yes
		case Sniff:
			return -1, Sniff
		}
	}
	return -1, No
}

// match tells whether every condition of rt matches r: No as soon as one does not, without asking the ones after it,
// else Sniff if one depends on sniffing.
func (rt *route) match(ctx context.Context, env *Env, r *Request) Result {
	result := Yes
	for _, c := range rt.conditions {
		switch c.Match(ctx, env, r) {
		case No:
			return No
		case Sniff:
			if !r.Sniffed {
				result = Sniff
				continue
			}
			return No
		}
	}
	return result
}
