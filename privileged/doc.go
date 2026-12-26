// Package privileged holds all that JumpWay does with administrator privileges: the subcommands that run with them
// (Dispatch), and the OS service that runs the runtime with them (Service).
//
// While a rule carries the transparent proxy, whose captures need the privileges, the runtime is the privileged service:
// it carries all the traffic itself, and what its configuration names by a path, or has it run, it does as the user, see
// package asuser.
//
// The service runs the jumpway executable where it is installed, without a copy, for one user: whoever can write to that
// executable can have the service run anything with administrator privileges. It runs only while JumpWay needs it:
// systemd and launchd listen on its socket and start it when JumpWay connects, and on Windows JumpWay starts it, as the
// user it was installed for may. It ends once the transparent proxy is off, and no process of it is left. When it fails
// instead, the service manager starts it again, and it goes on with what it was told, whether JumpWay runs or not. Linux
// without systemd runs it from boot.
//
// JumpWay installs the service by itself, behind the administrator prompt, the first time it needs it, and again when it
// moved to another place, or an earlier version installed it otherwise; `jumpway privileged-service remove` removes it.
package privileged
