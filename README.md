# Jump Way

A cross-platform proxy GUI client

[![Build Darwin](https://github.com/wzshiming/jumpway/actions/workflows/build_darwin.yml/badge.svg)](https://github.com/wzshiming/jumpway/actions/workflows/build_darwin.yml)
[![Build Windows](https://github.com/wzshiming/jumpway/actions/workflows/build_windows.yml/badge.svg)](https://github.com/wzshiming/jumpway/actions/workflows/build_windows.yml)
[![Build Linux](https://github.com/wzshiming/jumpway/actions/workflows/build_linux.yml/badge.svg)](https://github.com/wzshiming/jumpway/actions/workflows/build_linux.yml)

## Feature

- System tray, with i18n
- Web UI to configure the proxies, in step with the tray: the language (`language: zh`) and the system proxy, TUN and TPROXY switches show and change the same state in both
- Multi-level proxy ([Bridge](https://github.com/wzshiming/bridge)), each hop a [Permute Proxy](https://github.com/wzshiming/permuteproxy) URI
- Several rules at once, each on its own port, with port forwarding and remote entry over SSH
- Multiple proxy protocols on one port ([Any Proxy](https://github.com/wzshiming/anyproxy)): SSH, HTTP, SOCKS4, SOCKS5, Shadowsocks
- System proxy, TUN and TPROXY entries on macOS, Linux and Windows
- Fuse for TUN and TPROXY, each in its own settings: what the entry does while it is on but not up — starting, restarting after a config change, or failed until it is back; with `block` (`tun: {fuse: {block: true}}`, `tproxy: {fuse: {block: true}}`) the packet filter blocks what it would capture instead of letting it leave directly, letting JumpWay's own connections out
- Compatibility options that let TUN and TPROXY coexist with another VPN, such as Tailscale (`compatibility: {tailscale: true}`)
- Fake IP for TUN and TPROXY: the DNS queries they capture get an address of a fake range at once, and its connections go through the way by domain, which the far end resolves and the rules match (`dns: {fake_ip: {enabled: true}}`)
- Hosts for TUN and TPROXY: the DNS queries they capture of the domains it maps, `*.example.com` patterns included, are answered at once with its addresses, as a hosts file does, and the hosts file of the system can answer as well (`dns: {hosts: {nas.lan: 192.168.1.2}, system_hosts: true}`)
- Copy the proxy command to the clipboard for Shell, Cmd and PowerShell
- Traffic statistics per rule, with Prometheus metrics at `/metrics`
- IP location of peers and targets ([IP Location](https://github.com/wzshiming/iplocation))
- Headless mode (`tray: false`) and OS service (`jumpway install`, `jumpway start`)

## License

Licensed under the MIT License. See [LICENSE](https://github.com/wzshiming/jumpway/blob/master/LICENSE) for the full license text.
