package geoip

// Info is what is known of a public address.
type Info struct {
	// Country is the ISO 3166-1 alpha-2 code, empty when unknown.
	Country string `json:"country,omitempty"`
	// ASN is the number of the autonomous system, 0 when unknown.
	ASN uint32 `json:"asn,omitempty"`
	// Org is the autonomous system's organization.
	Org string `json:"org,omitempty"`
}

// Status says whether Lookup has an answer.
type Status string

const (
	// StatusFound means Info holds the answer; its fields are empty when the
	// databases have no record of the address.
	StatusFound Status = "found"
	// StatusPending means the address is being looked up, and the databases may still be downloading.
	StatusPending Status = "pending"
	// StatusLocal means the address is not public; ScopeOf says what it is.
	StatusLocal Status = "local"
	// StatusFailed means the databases could not be loaded; the lookup is retried later.
	StatusFailed Status = "failed"
	// StatusDisabled means IP location is turned off.
	StatusDisabled Status = "disabled"
)

// State is how far the databases of the configuration in use are.
type State string

const (
	// StateDisabled means IP location is turned off.
	StateDisabled State = "disabled"
	// StateIdle means no address has been looked up yet, so nothing is downloaded.
	StateIdle State = "idle"
	// StateLoading means the databases are being downloaded or read for the first time.
	StateLoading State = "loading"
	// StateReady means the last lookup read the databases.
	StateReady State = "ready"
	// StateFailed means the last lookup could not read a database; Error says why.
	StateFailed State = "failed"
)

// DatabaseStatus is the state of the databases in use.
type DatabaseStatus struct {
	State State `json:"state"`
	// Error is why the last lookup failed, for StateFailed.
	Error string `json:"error,omitempty"`
}
