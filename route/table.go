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

// All is the Condition that matches what every one of conditions does: No as soon as one does not, without asking
// the ones after it, or else Sniff when one may not once the Request is sniffed. Without conditions it matches
// everything.
func All(conditions ...Condition) Condition {
	return ConditionFunc(func(ctx context.Context, env *Env, r *Request) Result {
		result := Yes
		for _, condition := range conditions {
			switch condition.Match(ctx, env, r) {
			case No:
				return No
			case Sniff:
				result = Sniff
			}
		}
		return result
	})
}

// Not is the Condition that matches what condition does not; what condition tells once the Request is sniffed, it
// tells then too.
func Not(condition Condition) Condition {
	return ConditionFunc(func(ctx context.Context, env *Env, r *Request) Result {
		switch condition.Match(ctx, env, r) {
		case Yes:
			return No
		case No:
			return Yes
		}
		return Sniff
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
	// CostProcess is that of a kind that needs the process of the client, which the sockets of this machine are
	// searched for.
	CostProcess = 40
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
	if k.Name == OpNot || k.Name == OpAnd || k.Name == OpOr {
		panic(fmt.Sprintf("route: Register of a kind as %q, which puts conditions together", k.Name))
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

// Match is the conditions of a route by kind, as it is written: the values of each kind it names. A route without any
// matches every connection.
type Match map[string][]string

// Expr is the conditions of a route with what puts them together: the connection is one of the values of every kind
// of Kinds, is matched by none of Not, by every one of And and, when Or is not empty, by one of Or at least. An Expr
// without any of them matches every connection.
type Expr struct {
	Kinds Match
	Not   []Expr
	And   []Expr
	Or    []Expr
}

// The names that put conditions together where a match is written, which no kind takes.
const (
	OpNot = "not"
	OpAnd = "and"
	OpOr  = "or"
)

// Empty reports whether e has no conditions, and so matches every connection.
func (e Expr) Empty() bool {
	return len(e.Kinds) == 0 && len(e.Not) == 0 && len(e.And) == 0 && len(e.Or) == 0
}

// Walk calls visit with e and every Expr under it.
func (e Expr) Walk(visit func(Expr)) {
	visit(e)
	for _, group := range [][]Expr{e.Not, e.And, e.Or} {
		for _, sub := range group {
			sub.Walk(visit)
		}
	}
}

// term is a compiled condition with what orders it among the others of its Expr.
type term struct {
	Condition
	cost   int
	sniffs bool
}

// route is a compiled Expr.
type route struct {
	condition Condition
	sniffs    bool
}

// Table is the routes of a rule, compiled. It is only read once made, and may match many requests at once.
type Table struct {
	routes []route
	sniffs bool
}

// Compile returns the Table of matches, in their order. It fails on a kind that is not registered, on a kind without
// values and on values its kind refuses; the error names the index of the route and the kind.
func Compile(matches []Match) (*Table, error) {
	exprs := make([]Expr, len(matches))
	for i, match := range matches {
		exprs[i] = Expr{Kinds: match}
	}
	return CompileExprs(exprs)
}

// CompileExprs returns the Table of exprs, in their order. It fails as Compile does, and on an Expr under another
// that has no conditions; the error names the index of the route and the way to what is at fault, as
// [2].match.or[0].not[1].domain.
func CompileExprs(exprs []Expr) (*Table, error) {
	t := &Table{routes: make([]route, len(exprs))}
	for i, expr := range exprs {
		compiled, err := compile(expr)
		if err != nil {
			return nil, fmt.Errorf("[%d].match.%w", i, err)
		}
		t.routes[i] = route{condition: compiled, sniffs: compiled.sniffs}
		t.sniffs = t.sniffs || compiled.sniffs
	}
	return t, nil
}

// compile returns the term of expr; its error starts with what is at fault.
func compile(expr Expr) (term, error) {
	terms := make([]term, 0, len(expr.Kinds)+len(expr.Not)+len(expr.And)+1)
	for _, name := range slices.Sorted(maps.Keys(expr.Kinds)) {
		kind, ok := kindOf(name)
		if !ok {
			return term{}, fmt.Errorf("%s is not a kind of condition, which are %v", name, Kinds())
		}
		values := expr.Kinds[name]
		if len(values) == 0 {
			return term{}, fmt.Errorf("%s has no values", name)
		}
		c, err := kind.Compile(values)
		if err != nil {
			return term{}, fmt.Errorf("%s: %w", name, err)
		}
		terms = append(terms, term{c, kind.Cost, kind.Sniffs})
	}
	for i, sub := range expr.Not {
		c, err := compileSub(OpNot, i, sub)
		if err != nil {
			return term{}, err
		}
		c.Condition = Not(c.Condition)
		terms = append(terms, c)
	}
	for i, sub := range expr.And {
		c, err := compileSub(OpAnd, i, sub)
		if err != nil {
			return term{}, err
		}
		terms = append(terms, c)
	}
	if len(expr.Or) != 0 {
		subs := make([]term, len(expr.Or))
		for i, sub := range expr.Or {
			c, err := compileSub(OpOr, i, sub)
			if err != nil {
				return term{}, err
			}
			subs[i] = c
		}
		terms = append(terms, join(subs, Any))
	}
	return join(terms, All), nil
}

// compileSub compiles the Expr at index of those op puts together, which has conditions.
func compileSub(op string, index int, sub Expr) (term, error) {
	if sub.Empty() {
		return term{}, fmt.Errorf("%s[%d] has no conditions", op, index)
	}
	c, err := compile(sub)
	if err != nil {
		return term{}, fmt.Errorf("%s[%d].%w", op, index, err)
	}
	return c, nil
}

// join puts terms together by with, the cheaper asked first: it costs what the dearest does.
func join(terms []term, with func(...Condition) Condition) term {
	if len(terms) == 1 {
		return terms[0]
	}
	sort.SliceStable(terms, func(i, j int) bool { return terms[i].cost < terms[j].cost })
	joined := term{}
	conditions := make([]Condition, len(terms))
	for i, t := range terms {
		conditions[i] = t.Condition
		joined.cost = max(joined.cost, t.cost)
		joined.sniffs = joined.sniffs || t.sniffs
	}
	joined.Condition = with(conditions...)
	return joined
}

// Check reports why match is not the conditions of a route, as Compile does.
func Check(match Match) error {
	return CheckExpr(Expr{Kinds: match})
}

// CheckExpr reports why expr is not the conditions of a route, as CompileExprs does.
func CheckExpr(expr Expr) error {
	_, err := compile(expr)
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

// match tells whether rt matches r. A route that depends on what sniffing finds does not match an r that was sniffed.
func (rt *route) match(ctx context.Context, env *Env, r *Request) Result {
	result := rt.condition.Match(ctx, env, r)
	if result == Sniff && r.Sniffed {
		return No
	}
	return result
}
