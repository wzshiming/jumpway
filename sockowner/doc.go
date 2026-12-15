// Package sockowner identifies the processes that own local TCP and UDP sockets.
//
// Owners lists the owners of the sockets the caller may inspect, and Owner
// finds one socket's owner in that list. Linux reads /proc, macOS runs lsof and
// Windows reads the IP helper tables; other platforms report ErrUnsupported.
package sockowner
