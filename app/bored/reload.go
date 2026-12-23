package bored

// Another program tells a running runtime to read its configuration file again: it writes the file, then signals the
// process. The signal is SIGHUP, and on Windows, which has none, a named event.

// askReload asks for a reload on signals; one that waits already answers for the next too.
func askReload(signals chan<- struct{}) {
	select {
	case signals <- struct{}{}:
	default:
	}
}
