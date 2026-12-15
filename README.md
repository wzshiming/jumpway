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

## SOCKS5 UDP

The top-level `udp` sets how the SOCKS5 listener of every proxy rule serves UDP ASSOCIATE requests. The Settings page of the Web UI edits it and saves only the fields that differ from this machine's defaults. Every field is optional, an absent one keeps the behaviour the next items describe, and changing one restarts every proxy rule.

```yaml
udp:
  mode: proxy         # proxy, direct or block; absent leaves the listener's own relay
  nat: symmetric      # full-cone or symmetric; absent chooses as described below
  idle: 60            # seconds, 60 when absent or 0
```

- With `udp.mode` absent nothing changes: the listener's SOCKS5 server relays each association from its own plain socket, not through the rule's way.
- With `udp.mode: proxy` the association's datagrams go through the rule's way (from this machine for a rule without a way), by default as one association relayed full cone, which sends its datagrams to every destination and returns replies from any source, when the way's last hop offers UDP that can address every destination, today a SOCKS5 last hop's UDP ASSOCIATE (`socks5://` or `socks5h://`). Its control connection goes through the earlier hops like TCP, while the datagrams go straight from this machine to the proxy's UDP relay, even when the SOCKS5 hop sits behind other hops. A last hop that cannot carry UDP, such as an HTTP proxy, drops the datagrams. A rule with a way that sends some destinations directly, through the `NO_PROXY` or `ONLY_PROXY` environment variables or `no_proxy`, instead dials each destination separately by default so that each follows those lists like TCP.
- With `udp.mode: direct` the datagrams leave from this machine without the way, and with `block` the ASSOCIATE request is refused.
- `udp.nat: full-cone` keeps one association or socket for all of an association's destinations without consulting those lists for each destination: only the first destination follows them, and when the connection it gets is tied to that single destination, as a direct one is, the association still uses one connection per destination; `udp.nat: symmetric` uses one per destination: through a SOCKS5 way an association each, and from this machine a connected socket each. A destination's own association or socket that has gone `udp.idle` seconds without datagrams is closed at the association's next datagram; the association itself lasts as long as the client's control connection.

## License

Licensed under the MIT License. See [LICENSE](https://github.com/wzshiming/jumpway/blob/master/LICENSE) for the full license text.
