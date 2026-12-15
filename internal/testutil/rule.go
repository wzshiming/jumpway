package testutil

import (
	"testing"

	"github.com/wzshiming/netflow/rule"
)

// Rules parses each of texts as a rule, failing the test on the first that does not parse.
func Rules(t testing.TB, texts ...string) []rule.Rule {
	t.Helper()
	rules := make([]rule.Rule, len(texts))
	for i, text := range texts {
		r, err := rule.Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		rules[i] = r
	}
	return rules
}
