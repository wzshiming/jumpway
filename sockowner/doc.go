// Package sockowner identifies the processes that own local TCP and UDP sockets.
//
// Owners lists the owners of the sockets visible to the caller, keyed by local
// address, and Owner finds one socket's owner in that list. Lookup finds the
// owners of given sockets alone, which on Linux costs far less than listing
// every owner: the kernel lists only the sockets on their ports, and it stops
// once it has found them. What is visible
// depends on the platform: Linux reads /proc and macOS runs lsof, which show
// other users' sockets only to root; Windows reads the IP helper tables, which
// give every socket's PID. Other platforms report ErrUnsupported.
package sockowner
