package geo

import (
	"maps"
	"slices"
	"sync"

	"github.com/wzshiming/bored"
	boredconfig "github.com/wzshiming/bored/config"
	"github.com/wzshiming/iplocation/source"
)

// databases are the names of the country and of the autonomous system databases the runtime takes, sorted.
var databases = sync.OnceValues(func() (country, asn []string) {
	for _, name := range slices.Sorted(maps.Keys(source.Sources)) {
		if bored.Validate(&boredconfig.Config{GeoIP: boredconfig.GeoIP{Country: name}}) == nil {
			country = append(country, name)
		}
		if bored.Validate(&boredconfig.Config{GeoIP: boredconfig.GeoIP{ASN: name}}) == nil {
			asn = append(asn, name)
		}
	}
	return country, asn
})
