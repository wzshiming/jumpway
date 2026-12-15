// Package geoip tells where an IP address is: its country and the autonomous
// system announcing it. The databases come from github.com/wzshiming/iplocation;
// they are downloaded on first use into the configured cache directory and
// refreshed in the background.
//
// Lookup never blocks, so the web UI can annotate addresses while the databases
// download. LookupHost and LookupNames likewise resolve host names and name
// addresses in the background, when Settings allow it.
//
// Resolve, Country and ResolveHost block until they have the answer, and
// ErrLocal, ErrDisabled and ErrNamesDisabled are their errors. Nothing calls
// them yet: they are the API for geographic routing, which needs the answer
// before it acts.
package geoip
