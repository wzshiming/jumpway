package geo

import (
	"sync"

	"github.com/wzshiming/bored"
)

// databases are the names of the country and of the autonomous system databases the runtime takes, sorted.
var databases = sync.OnceValues(func() (country, asn []string) { return bored.CountrySources(), bored.ASNSources() })
