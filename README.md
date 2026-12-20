# Jump Way

A cross-platform proxy GUI client

[![Build Darwin](https://github.com/wzshiming/jumpway/actions/workflows/build_darwin.yml/badge.svg)](https://github.com/wzshiming/jumpway/actions/workflows/build_darwin.yml)
[![Build Windows](https://github.com/wzshiming/jumpway/actions/workflows/build_windows.yml/badge.svg)](https://github.com/wzshiming/jumpway/actions/workflows/build_windows.yml)
[![Build Linux](https://github.com/wzshiming/jumpway/actions/workflows/build_linux.yml/badge.svg)](https://github.com/wzshiming/jumpway/actions/workflows/build_linux.yml)

## Feature

- System tray, with i18n
- Web UI to configure the proxies, in step with the tray: the language (`language: zh`), launching at startup and the system proxy, TUN and TPROXY switches show and change the same state in both
- Multi-level proxy ([Bridge](https://github.com/wzshiming/bridge)), each hop a [Permute Proxy](https://github.com/wzshiming/permuteproxy) URI
- Nodes: proxy servers by name that a hop names in place of a URL, so rules that go through one server share it; each node holds proxy URLs and the names of other nodes, which balance the hop that names it; the hosts of an OpenSSH client config can be loaded as nodes too, by their Host (`nodes: [{name: hk, entries: [socks5://hk:1080]}, {name: overseas, entries: [hk, jp]}]`, `ssh_config: {enabled: true}`, `forward: {way: [{lb: [overseas]}]}`); the web UI edits them on the Nodes page under the rules
- Several rules at once, each on its own port, with port forwarding and remote entry over SSH
- Multiple proxy protocols on one port ([Any Proxy](https://github.com/wzshiming/anyproxy)): SSH, HTTP, SOCKS4, SOCKS5, Shadowsocks
- System proxy, TUN and TPROXY entries on macOS, Linux and Windows
- A privileged service that opens the TUN and TPROXY entries without the administrator prompt, and runs only while they are open: systemd, launchd or JumpWay starts it on demand, and no process of it is left once JumpWay quits
- Compatibility options that let TUN and TPROXY coexist with another VPN, such as Tailscale (`compatibility: {tailscale: true}`)
- Fake IP for TUN and TPROXY: the DNS queries they capture get an address of a fake range at once, and its connections go through the way by domain, which the far end resolves and the rules match (`fake_ip: {enabled: true}`)
- One list of DNS by name, each over UDP, TCP or TLS, asked through the way of the rule that uses it, another rule's or from this machine, with hosts of its own, `*.example.com` patterns included, and the hosts file of the system if asked, answered before its servers; one of them may be switched to the default; TUN and TPROXY answer the queries they capture by the DNS each chooses, the default one unless another, and a rule that chooses one resolves the domain of every connection it carries by it and dials the addresses in its place, so that no domain reaches its proxies (`dns: {groups: [{name: main, default: true, servers: [1.1.1.1], hosts: {nas.lan: 192.168.1.2}}, {name: remote, servers: [tls://dns.google]}]}`, `tun: {dns: remote}`, and `forward: {dns: remote}` in a rule)
- Rule routing: the forward way of a proxy rule forks after its hops (`forward.routes`), and the first route that matches a connection, from its listener or from the TUN or TPROXY entry, decides how it goes on: out right there, on through hops of its own (`way`), which fork again (`routes`), from this machine or nowhere (`action: direct`, `reject`), or as another proxy rule forwards its own connections, through its way and its routes from this machine, so that branches ending in the same hops share them (`rule: office`). A route matches by domain, address, country or ASN of the address, a list kept from a file or a URL (`lists`) as plain domains and networks (an entry after `!` excepted) or in the format of Adblock Plus filters or AutoProxy rules (`format: abp`, `autoproxy`), a hosts file (`hosts`), a Clash rule provider (`clash`), a sing-box rule set source (`singbox`) or V2Ray's geosite.dat and geoip.dat (`geosite`, `geoip`, with `options: {code: cn}`), downloaded directly or through a rule (`download_rule`, or `download_direct: true` to download directly whatever the defaults), the protocol sniffed, port, network or client address, put together by `not`, `and` and `or` to any depth (`match: {network: tcp, not: {geoip: cn}, or: [{list: work}, {domain: "*.example.com", port: 443}]}`) (`forward: {way: [{lb: [socks5://gate:1080]}], routes: [{match: {geoip: [cn, private]}, action: direct}, {match: {list: ads}, action: reject}, {match: {list: gfw}, way: [{lb: [socks5://jp:1080]}], routes: [{match: {protocol: quic}, action: reject}]}]}`); a rule selects the lists it matches by, a list points at no rule and holds entries written by hand (`entries`) besides its file or URL; the web UI edits the lists under Settings, with how many entries each holds and a way to download one again, and the fork under the exit chain in the rule editor, where countries, lists, protocols and networks are chosen rather than typed
- Defaults that the items of the config leaving a field empty take, edited under Settings: the rule the lists, the hosts files of the DNS and the IP location databases download through, and how often the lists and the hosts files are downloaded again (`defaults: {download_rule: office, update_interval: 12h}`)
- System proxy settings, edited under Settings: which proxies of the system point at the rule, SOCKS among them, whether the no_proxy list bypasses them, and the settings of the system put back when it is turned off (`system_proxy: {protocols: [http, https, socks], bypass: true}`)
- Copy the proxy command to the clipboard, for Shell, Cmd and PowerShell by default, or the commands of your own, in which `{address}`, `{host}` and `{port}` stand for the rule's (`system_proxy: {copy_commands: [{name: curl, command: "curl -x http://{address}"}]}`)
- Traffic statistics per rule, with Prometheus metrics at `/metrics`
- IP location of peers and targets ([IP Location](https://github.com/wzshiming/iplocation)), its databases downloaded directly or through a rule as the lists are
- Headless mode (`tray: false`) and OS service (`jumpway install`, `jumpway start`)

## License

Licensed under the MIT License. See [LICENSE](https://github.com/wzshiming/jumpway/blob/master/LICENSE) for the full license text.
