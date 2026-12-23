package config

import (
	"slices"
	"testing"
)

// The table of the kinds is sorted by name, and so are the countries, each once.
func TestKinds(t *testing.T) {
	names := make([]string, len(Kinds))
	for i, kind := range Kinds {
		names[i] = kind.Name
	}
	for name, list := range map[string][]string{"kinds": names, "countries": Countries} {
		if !slices.IsSorted(list) || len(slices.Compact(slices.Clone(list))) != len(list) || len(list) == 0 {
			t.Errorf("%s = %v, want them sorted, each once", name, list)
		}
	}
}
