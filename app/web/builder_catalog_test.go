package web

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/wzshiming/permuteproxy"
	_ "github.com/wzshiming/permuteproxy/protocols/all"
)

const (
	builderCatalog = "ui/src/lib/data/proxy_layers.json"
	builderGolden  = "ui/src/lib/data/proxy_chains.golden.json"
)

// builderChains are the schemes the Web UI's URL builder checks, as its own tests read them from builderGolden.
type builderChains struct {
	Valid   []string `json:"valid"`
	Invalid []string `json:"invalid"`
}

// The URL builder lets a proxy be carried over any stack of layers, and checks the stack with the planes its catalog
// declares for each layer. Every stack of up to two layers over every network is validated by permuteproxy here; the
// UI's tests check that the catalog judges each the same way. UPDATE_GOLDEN=1 rewrites the golden file.
func TestURLBuilderCatalogMatchesPermuteproxy(test *testing.T) {
	data, err := os.ReadFile(builderCatalog)
	if err != nil {
		test.Fatal(err)
	}
	var catalog struct {
		Proxies  map[string]json.RawMessage `json:"proxies"`
		Adapters []struct {
			Name string `json:"name"`
		} `json:"adapters"`
		Networks []struct {
			Name    string `json:"name"`
			Address string `json:"address"`
		} `json:"networks"`
	}
	if err := json.Unmarshal(data, &catalog); err != nil {
		test.Fatal(err)
	}
	var adapters []string
	for _, adapter := range catalog.Adapters {
		adapters = append(adapters, adapter.Name)
	}
	stacks := [][]string{nil}
	for _, outer := range adapters {
		stacks = append(stacks, []string{outer})
		for _, inner := range adapters {
			stacks = append(stacks, []string{outer, inner})
		}
	}
	var chains builderChains
	for proxy := range catalog.Proxies {
		for _, stack := range stacks {
			networks := append([]struct {
				Name    string `json:"name"`
				Address string `json:"address"`
			}{{Address: "host"}}, catalog.Networks...)
			for _, network := range networks {
				tokens := append([]string{proxy}, stack...)
				if network.Name != "" {
					tokens = append(tokens, network.Name)
				}
				scheme := strings.Join(tokens, "+")
				uri := scheme + "://proxy.example:1080"
				if network.Address == "path" {
					uri = scheme + ":///run/proxy.sock"
				}
				chain, err := permuteproxy.ParseURI(uri)
				if err == nil {
					err = chain.Validate()
				}
				if err == nil {
					chains.Valid = append(chains.Valid, scheme)
				} else {
					chains.Invalid = append(chains.Invalid, scheme)
				}
			}
		}
	}
	slices.Sort(chains.Valid)
	slices.Sort(chains.Invalid)
	if os.Getenv("UPDATE_GOLDEN") != "" {
		data, err := json.MarshalIndent(chains, "", "\t")
		if err != nil {
			test.Fatal(err)
		}
		if err := os.WriteFile(builderGolden, append(data, '\n'), 0o644); err != nil {
			test.Fatal(err)
		}
	}
	data, err = os.ReadFile(builderGolden)
	if err != nil {
		test.Fatal(err)
	}
	var golden builderChains
	if err := json.Unmarshal(data, &golden); err != nil {
		test.Fatal(err)
	}
	if !slices.Equal(golden.Valid, chains.Valid) || !slices.Equal(golden.Invalid, chains.Invalid) {
		test.Fatalf("%s no longer matches permuteproxy; rerun with UPDATE_GOLDEN=1 and check the catalog in %s", builderGolden, builderCatalog)
	}
}

// Every option the URL builder offers for a layer is one permuteproxy takes from a URL on that layer, and the only
// layer of the chain that may take it.
func TestURLBuilderCatalogOptions(test *testing.T) {
	data, err := os.ReadFile(builderCatalog)
	if err != nil {
		test.Fatal(err)
	}
	type options struct {
		Options []struct {
			Key  string `json:"key"`
			Kind string `json:"kind"`
		} `json:"options"`
	}
	var catalog struct {
		Proxies  map[string]options `json:"proxies"`
		Adapters []struct {
			Name string `json:"name"`
			options
		} `json:"adapters"`
	}
	if err := json.Unmarshal(data, &catalog); err != nil {
		test.Fatal(err)
	}
	check := func(scheme string, layer options) {
		for _, option := range layer.Options {
			value := "x"
			if option.Kind == "bool" {
				value = "true"
			}
			if _, err := permuteproxy.ParseURI(scheme + "://proxy.example:1080?" + option.Key + "=" + value); err != nil {
				test.Errorf("%s does not take %s: %v", scheme, option.Key, err)
			}
		}
		if _, err := permuteproxy.ParseURI(scheme + "://proxy.example:1080?builder_unknown=x"); err == nil {
			test.Errorf("%s takes any option, so the check above proves nothing", scheme)
		}
	}
	for proxy, layer := range catalog.Proxies {
		check(proxy, layer)
	}
	for _, adapter := range catalog.Adapters {
		// socks5 takes no option of its own, so the adapter's are its only takers.
		scheme := "socks5+" + adapter.Name
		check(scheme, adapter.options)
	}
}
