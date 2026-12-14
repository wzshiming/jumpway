# Jump Way

A cross-platform proxy GUI client

[![Build Darwin](https://github.com/wzshiming/jumpway/actions/workflows/build_darwin.yml/badge.svg)](https://github.com/wzshiming/jumpway/actions/workflows/build_darwin.yml)
[![Build Windows](https://github.com/wzshiming/jumpway/actions/workflows/build_windows.yml/badge.svg)](https://github.com/wzshiming/jumpway/actions/workflows/build_windows.yml)
[![Build Linux](https://github.com/wzshiming/jumpway/actions/workflows/build_linux.yml/badge.svg)](https://github.com/wzshiming/jumpway/actions/workflows/build_linux.yml)

## Feature

- [x] I18n
- [x] System Tray
    - [x] Power on
    - [x] System proxy
    - [x] Proxy export line to clipboard
        - [x] Shell
        - [x] Shell git (`nc`)
        - [x] Cmd
        - [x] Cmd git (Git for Windows bundled `ssh` and `connect.exe`)
        - [x] PowerShell
        - [x] PowerShell git (Git for Windows bundled `ssh` and `connect.exe`)
- [x] Configure the proxy with GUI (Web UI, see below)
    - [x] Configure the multi-level proxy
    - [ ] Support to get SSH proxy configuration from `~/.ssh/config`
- [x] Multi-level proxy [Bridge](https://github.com/wzshiming/bridge)
    - [x] Each hop is a [Permute Proxy](https://github.com/wzshiming/permuteproxy) URI: a proxy over layers joined with `+`, outermost first
        - `socks5://`, `socks5h://`, `socks4://`, `socks4a://`, `http://`, `https://` (`http+tls`), `ssh://`, `ss://`
        - layers: `tls`, `quic`, and the compressions `snappy`, `lz4` and `zstd`, such as `socks5+snappy+tls://` or `http+zstd+quic://`
        - over a unix socket: `ssh+unix:///run/proxy.sock`
        - `cmd:ssh -W %h:%p jump`, `nc:ssh jump` and `exec:docker exec -i ctr` (also `exec:kubectl exec -i pod --`)
    - [x] Several rules at once, each on its own port
    - [x] Remote entry: bind the port on another machine over SSH (bridge bind)
    - [x] Port forwarding to a fixed target
    - [x] Proxy authentication (username/password)
- [x] Traffic statistics per rule, hop, proxy URL and target
    - [x] Live bandwidth, totals, connections, latency and parent hop in the Web UI
    - [x] Prometheus exposition at `/metrics`
- [x] IP location of peers, targets and proxy hosts (country and AS) [IP Location](https://github.com/wzshiming/iplocation)
    - [x] Choose the country and AS databases and their update interval in Settings
    - [x] Databases cached in `~/.jumpway/cache/iplocation`
    - [x] Loopback, LAN, link-local, CGNAT, multicast and broadcast addresses tagged as such
    - [x] Domain names show the IP they resolve to, and IPs show their domain names (names seen resolving to them, then reverse DNS), resolved on this machine (on by default; `resolve_domains: false` turns it off, as the DNS queries bypass the proxies)
    - [x] With that off, the proxy servers in the rules are still resolved (`resolve_proxy_hosts: false` turns this off too)
    - [x] The settings page shows whether the databases are downloading, ready, or failed and why
    - [x] Download the databases through a proxy rule's forward way (`ip_location.download_rule`), or directly honoring `HTTP(S)_PROXY`
    - [ ] Geographic routing: pick a way by the target's country
- [x] Support multiple proxy protocols on a port [Any Proxy](https://github.com/wzshiming/anyproxy)
- [x] Proxy protocol
    - [x] [SSH Proxy](https://github.com/wzshiming/sshproxy)
    - [x] [Http Proxy](https://github.com/wzshiming/httpproxy)
    - [x] [Socks4](https://github.com/wzshiming/socks4)
    - [x] [Socks5](https://github.com/wzshiming/socks5)
    - [x] [Shadow Socks](https://github.com/wzshiming/shadowsocks)

## License

Licensed under the MIT License. See [LICENSE](https://github.com/wzshiming/jumpway/blob/master/LICENSE) for the full license text.
