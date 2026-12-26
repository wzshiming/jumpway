//go:build !linux && !darwin && !windows

package api

// TUNSupported and TPROXYSupported tell that the runtime captures on this platform by the entry.
const TUNSupported, TPROXYSupported = false, false
