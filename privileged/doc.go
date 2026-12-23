// Package privileged holds all that JumpWay does with administrator privileges: the subcommands that run with them
// (Dispatch), and how JumpWay gets them for those subcommands (Launcher).
//
// The TUN and TPROXY entries of the transparent proxy open through one helper, the jumpway executable run as
// `capture-helper` with the privileges, which runs the helpers of packages tun/elevated and tproxy/elevated in itself
// and keeps JumpWay's own sockets off the TUN as well as out of the packet filter while both run. Launcher starts it,
// without the prompt when it can:
//
//   - through the privileged service, which Install installs and which then starts it for the user who installed it,
//     across restarts of JumpWay, for the processes of that user that run the same build of jumpway;
//     the service runs the jumpway executable where it is installed, without a copy, and starts the helpers from it
//     through package github.com/wzshiming/elevate/broker: whoever can write to that executable can have the service
//     run anything with administrator privileges.
//     It runs only while JumpWay needs it: systemd and launchd listen on its socket and start it when JumpWay connects,
//     and on Windows JumpWay starts it, as the user it was installed for may; it stops itself once no helper ran for a
//     while, so that no process of it is left once JumpWay quits. Linux without systemd runs it from boot;
//   - otherwise through the privileged session, the jumpway executable run as `privileged-session` behind the prompt the
//     first time JumpWay needs the privileges, which starts it over its connection to JumpWay until JumpWay quits:
//     turning the transparent proxy on and off, or changing what it captures with, asks once per run of JumpWay.
//
// JumpWay installs the service by itself, through the session, the first time the session starts a helper, and installs
// it again when it runs another build, as after an update; `jumpway privileged-service remove` removes it.
package privileged
