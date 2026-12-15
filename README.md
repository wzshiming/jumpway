# Jump Way

A cross-platform proxy GUI client

[![Build Darwin](https://github.com/wzshiming/jumpway/actions/workflows/build_darwin.yml/badge.svg)](https://github.com/wzshiming/jumpway/actions/workflows/build_darwin.yml)
[![Build Windows](https://github.com/wzshiming/jumpway/actions/workflows/build_windows.yml/badge.svg)](https://github.com/wzshiming/jumpway/actions/workflows/build_windows.yml)
[![Build Linux](https://github.com/wzshiming/jumpway/actions/workflows/build_linux.yml/badge.svg)](https://github.com/wzshiming/jumpway/actions/workflows/build_linux.yml)

## Feature

- [x] I18n
- [x] System Tray
    - [x] Status at a glance: the first line of the menu and the icon's tooltip tell how many rules run, the System Proxy, TUN and TPROXY selection, and the error of the last reload
    - [x] Open the Web UI from the menu, or with a left click on the icon (Windows)
    - [x] Rules submenu: a line per rule with its address and state; clicking it copies the address
    - [x] Settings submenu: edit, reload or open the config folder, open the log, and launch at startup
    - [x] System proxy
    - [x] TUN entry: route this machine's traffic through a rule via a virtual network interface (macOS, Linux and Windows, see [TUN entry](#tun-entry))
    - [x] TPROXY entry: route this machine's traffic through a rule via the system packet filter (macOS, Linux and Windows, see [TPROXY entry](#tproxy-entry))
    - [x] Keep the administrator authorization of the TUN and TPROXY entries across restarts (see [Keep the administrator authorization](#keep-the-administrator-authorization))
    - [x] Copy proxy command to clipboard
        - [x] Shell
        - [x] Shell git (`nc`)
        - [x] Cmd
        - [x] Cmd git (Git for Windows bundled `ssh` and `connect.exe`)
        - [x] PowerShell
        - [x] PowerShell git (Git for Windows bundled `ssh` and `connect.exe`)
- [x] Headless: `tray: false` in the config runs the rules, the capture entry its config selects and the Web UI without a tray (see [Headless and service](#headless-and-service))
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
    - [x] Geographic routing: pick a way by the target's country or autonomous system (see [Routing](#routing))
- [x] Routing: send each destination of a proxy rule through its own way, directly, through another way, or refuse it, by IP, CIDR, set, domain, country, autonomous system, port, network and source, on every proxy listener as on the TUN and TPROXY entries (see [Routing](#routing))
- [x] Support multiple proxy protocols on a port [Any Proxy](https://github.com/wzshiming/anyproxy)
- [x] Proxy protocol
    - [x] [SSH Proxy](https://github.com/wzshiming/sshproxy)
    - [x] [Http Proxy](https://github.com/wzshiming/httpproxy)
    - [x] [Socks4](https://github.com/wzshiming/socks4)
    - [x] [Socks5](https://github.com/wzshiming/socks5)
    - [x] [Shadow Socks](https://github.com/wzshiming/shadowsocks)

## Routing

The top-level `route` decides, for every connection and datagram a proxy rule dials, where it goes: through the rule's own forward way, directly from this machine, refused, or through another way, an outbound. It applies to every proxy rule (a rule that forwards to a fixed target dials only that target), whichever way the traffic comes in: its HTTP, SOCKS4, SOCKS5, SSH and Shadowsocks listener, the system proxy pointing at it, and the TUN or TPROXY entry it carries.

```yaml
route:
  rules:                          # the first rule that matches decides; what none matches goes through the rule's own way
    - reject->*.ads.example.com   # refuse a domain and every domain under it
    - reject:udp->443             # refuse QUIC, so that browsers use HTTPS over TCP
    - direct->@reserved           # private networks and loopback, from this machine
    - direct->geo:cn,*.cn         # a country, by the IP location databases, and a domain suffix
    - office->@office,*.corp.example.com
    - jp:tcp->geo:jp,asn:2516     # TCP to Japan, or to the autonomous system 2516
    - us<-192.168.1.50            # everything a client at 192.168.1.50 sends
    - proxy                       # the rest through the rule's own way, which needs no rule as it is the default
  sets:                           # named sets of IPs and CIDRs, as those of tproxy
    office: [10.8.0.0/16]
  outbounds:                      # the ways rules may name besides proxy, direct and reject
    office:
      rule: office-vpn            # the forward way of this proxy rule, which may be disabled
    jp:
      way:                        # a way of its own, written as a forward way
        - lb: [socks5://jp.example.com:1080]
    us:
      way:
        - lb: [ssh://user@us.example.com:22]
  resolve_domains: true           # resolve a domain on this machine for the rules of addresses; true when absent
```

- Rule syntax: `OUTBOUND[:tcp|udp][->DESTINATIONS][<-SOURCES]`. `OUTBOUND` is `proxy` (the rule's own forward way, from this machine for a rule without one), `direct` (from this machine), `reject` (the dial fails, so the client gets the refusal of its protocol) or the name of an outbound. Without `:tcp` or `:udp` the rule matches both. `DESTINATIONS` and `SOURCES` are those of the [TPROXY rules](#tproxy-entry): IPs, CIDRs, ports and port ranges (`443`, `8000..8999`), networks with their port (`10.0.0.0/8:443`, `[2001:db8::1]:53`), domains (`example.com` matches that name alone, `*.example.com` the names under it; destinations only) and sets after `@`: `@reserved`, the blocks the IANA reserves, and those of `sets`. Destinations also take `geo:CC`, the country of ISO 3166-1 code `CC` (`geo:us`), and `asn:N`, the autonomous system `N` (`asn:13335`), where the [IP location](#feature) databases put the destination's address. Ports match the destination together with the rest: `jp:tcp->geo:jp,443` matches TCP to port 443 in Japan. A rule matches neither a protocol nor `@local`, since a proxy dials before its client sends anything.
- Domains and addresses: a destination named by a domain, as an HTTP proxy or a SOCKS5 client resolving remotely sends it, matches the domain rules by its name. A rule of addresses (IPs, CIDRs, sets, `geo:` and `asn:`) resolves the domain on this machine, once per connection and only when such a rule is reached before another decides it, and matches it when any of its addresses matches; the answers are kept for a minute. That query bypasses the proxies and its answer may differ from what the proxy's exit resolves: with `resolve_domains: false`, the rules of addresses never match a domain. A destination named by an IP, as the TUN and TPROXY entries capture it, matches the rules of addresses, and the domain rules match the server name of TLS or the Host of HTTP: while the rule carrying the entry has domain routes, the entry reads them from the first bytes of each TCP connection, which waits up to 300 ms for a protocol whose server speaks first, such as SSH.
- Countries and autonomous systems: a rule of `geo:` or `asn:` needs the IP location databases, which `ip_location.disabled: true` turns off (the config is refused then). A dial waits up to 5 seconds for them to tell where its destination is, as while they download for the first time, and then goes on as if no such rule matched; a private or otherwise reserved address is in no country. The databases download through `ip_location.download_rule`'s way without its routes.
- Outbounds: an outbound is the forward way of a proxy rule (`rule`), even a disabled one, without that rule's routes and `no_proxy`, or a way of its own (`way`), each hop a [Permute Proxy](https://github.com/wzshiming/permuteproxy) URI as in a forward way. Their names are lower-case letters, digits, `-` and `_`, starting with a letter. Like a rule's own way, they follow the `NO_PROXY` and `ONLY_PROXY` environment variables, and retry a failed dial.
- Order with `no_proxy`: `no_proxy` comes first: what it matches goes directly before the routes see it.
- Per rule: `forward.routes` of a proxy rule replaces `route.rules` for that rule alone, with the same sets and outbounds; `routes: [proxy]` sends everything through its own way, as two listeners, a smart one and a global one, may want:
    ```yaml
    rules:
      - name: global
        listen: {port: 1089}
        forward:
          way: [{lb: [socks5://proxy.example.com:1080]}]
          routes: [proxy]
    ```
- Routers behind entries: a rule may listen on an in-process channel (`listen.virtual`) and route, while plain entries forward to it raw (`forward.virtual`), as a router shared by several listeners; several routers, each with its own `forward.routes`, decide independently. The channel carries the entry's client to the router, so the router's `<-SOURCES` routes match the client's address and its statistics show the client and its process, as the entry's do:
    ```yaml
    rules:
      - name: lan-entry               # no routes: a raw forward into the router
        listen: {host: 0.0.0.0, port: 1087}
        forward: {virtual: router}
      - name: local-entry
        listen: {host: 127.0.0.1, port: 1088}
        forward: {virtual: router}
      - name: router                  # serves the proxy protocols the entries' clients speak, and routes
        listen: {virtual: router}
        forward:
          way: [{lb: [socks5://proxy.example.com:1080]}]
          routes:
            - reject<-192.168.1.13     # one device of the LAN is refused
            - direct->@reserved
            - direct<-127.0.0.1       # this machine's own clients go directly
            - proxy
      - name: global-router           # a second router, independent of the first
        listen: {virtual: global}
        forward:
          way: [{lb: [socks5://proxy.example.com:1080]}]
          routes: [proxy]
    ```
    A SOCKS5 client of an entry gets UDP as well: the router answers its UDP ASSOCIATE with the address the client reached the entry at, where the router's relay socket receives its datagrams, which then follow the router's `udp` options and routes like those of any listener (see [SOCKS5 UDP](#socks5-udp)). A router on a channel can also carry the TUN or the TPROXY entry, whose flows go to its routes with their own destination and client: select it in the tray, or with `capture: {mode: tun, rule: router}`.
- UDP: the datagrams of a rule whose routes send anything elsewhere than its own way are dialed per destination by default, a TUN or TPROXY session's and, once `udp.mode` is set, a SOCKS5 association's alike, so that each destination follows the routes, as with `no_proxy` (see [SOCKS5 UDP](#socks5-udp)); `udp.nat: full-cone` keeps one association for a session, which follows the routes of its first destination alone.
- DNS: the queries the TUN and TPROXY entries send through the way of `dns.rule` follow that rule's routes, as its own connections do, not those of the rule carrying the entry; `dns.direct` sends them from this machine.
- Changes: a running proxy rule takes changed routes, sets, outbounds and their ways in place: the connections it carries go on and the next ones follow the new routes; an outbound whose way did not change keeps its connections to its hops, such as an SSH session. A rule restarts only when its routes start or stop sending anything elsewhere than its own way, which its UDP follows, or, for the rule carrying the TUN or TPROXY entry, start or stop matching domains, which the entry then reads; a `no_proxy` change still restarts every proxy rule. The log tells, for each connection a route decides, which route matched, where it went, and the domain, address and country it matched by.
- Web UI: Settings → Routing edits the routes, sets, outbounds and `resolve_domains`, and checks where a destination goes, by the global routes or a proxy rule's, before saving; the editor of a proxy rule edits its own `forward.routes` under Routing.
- Check: `POST /apis/configs/route/decide` with `{"rule": "default", "address": "www.example.com:443"}` tells where the routes of the rule `default` (the global routes without `rule`) send a destination, without dialing it: the route that matched, the outbound and its way, the addresses the domain resolved to and the country. `network` (`tcp` or `udp`), `domain` (the name a captured client asks for an IP address), `source` (`ip:port`) and `route` (unsaved route settings) are optional. `GET` and `PUT /apis/configs/route` read and replace the route settings.

## SOCKS5 UDP

The top-level `udp` sets how the SOCKS5 listener of every proxy rule serves UDP ASSOCIATE requests, and how the [TUN](#tun-entry) and [TPROXY](#tproxy-entry) entries treat the UDP they capture, as their sections describe. The Settings page of the Web UI edits it and saves only the fields that differ from this machine's defaults. Every field is optional, an absent one keeps the behaviour the next items describe, and changing one restarts every proxy rule.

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

## TUN entry

Like the System Proxy, the TUN entry is chosen at runtime from the tray (macOS, Linux and Windows): this machine's traffic enters a TUN virtual network interface and TCP connections go to their destination through the selected rule's way.
The TUN implementation lives in [github.com/wzshiming/tun](https://github.com/wzshiming/tun).

- Select: the tray's TUN submenu, next to System Proxy, has an Off entry and one entry per enabled rule; rules with a remote listen (`listen.way`) are not offered; a rule on an in-process channel (`listen.virtual`) is, as the router of [Routing](#routing) behind its entries. The submenu appears on macOS, Linux and Windows. Turning the TUN entry on or off (Off to a rule or back) restarts every enabled rule, because their bypass routing changes; switching from one rule to another restarts only those two rules, and the previous rule's device closes. The choice is saved to the configuration as `capture: {mode: tun, rule: NAME}` (Off removes it), so JumpWay starts with it; without `capture` the entry is Off. A selected rule that is deleted, disabled, or made remote turns the entry Off, and it stays Off, though `capture` still names the rule, until `capture` changes or the rule is selected again; a `capture` that names a rule that cannot carry the entry yet, as one edited into the file, turns the entry on once the rule can. The Web UI reads and sets it at `/apis/configs/capture`.
- Authorization: unless JumpWay runs as root (elevated on Windows), opening the TUN asks for administrator authorization (an `osascript` prompt on macOS, polkit's `pkexec` on Linux, a UAC prompt on Windows through [github.com/wzshiming/elevate](https://github.com/wzshiming/elevate)). On macOS and Linux it is used only to run `jumpway tun-helper` as root, which creates and configures the interface, hands it to JumpWay and exits; nothing is installed unless you install the privileged service. On Windows the UAC prompt runs `jumpway tun-helper`, which creates a Wintun adapter and relays packets to JumpWay over a loopback connection while the TUN is open; an elevated JumpWay opens the adapter directly. So the prompt appears every time the TUN entry is opened, not only the first, unless the privileged service keeps the authorization (see [Keep the administrator authorization](#keep-the-administrator-authorization)).
- Capture: the TUN entry takes the rules of `tun.rules`, in the syntax of the TPROXY rules (see TPROXY entry), and generates its routes from them: it routes into the TUN every destination a rule may capture or reject, less those an earlier rule lets through whatever the traffic to them is, as `pass->@reserved` does, when they are wide (IPv4 prefixes of at most 16 bits, IPv6 ones of at most 48: a narrower one, such as a single `no_proxy` address, stays routed, since cutting it out would take a route per bit, and JumpWay lets its flows through off the TUN), of the families of `addresses` but the blocks no route reaches (loopback, link-local and multicast; the NAT64 prefixes within `::/8` stay routed). JumpWay then decides each flow the routes take by what else the rules match, its network, ports, sources, protocol and domain: a flow a rule captures goes through the rule's way, one a rule passes, or that no rule matches, leaves directly off the TUN, and one a rule rejects is refused. By default the rules let the blocks of overlay networks such as Tailscale through, the shared address space `100.64.0.0/10` and `fd7a:115c:a1e0::/48`, whose own interfaces route them, so that JumpWay's connections to such hops and to MagicDNS at 100.100.100.100 leave through them, and the IP and CIDR entries of `no_proxy` (`list`, the variables named in `from_env` such as `NO_PROXY`, and `from_file`), and capture every other TCP connection and UDP flow, so the TUN routes every destination but those (see Device options to change them). A route of the main table narrower than a default one, such as the LAN's or a VPN's, keeps its destinations out of the TUN unless `strict_routes` is set on Linux. JumpWay's own connections, including those to the rule's hops, escape the TUN by binding the physical interface (see Limits). Host and domain entries of `no_proxy` cannot become routes and do not apply to TUN traffic. The interface and its routes disappear when you choose Off, select another rule, or JumpWay exits.
- Stack: `tun.stack` chooses what terminates the flows the TUN captures, one of the two stacks of [github.com/wzshiming/tun](https://github.com/wzshiming/tun). `gvisor`, the default, handles TCP, UDP and ICMP in a gVisor netstack inside JumpWay. `mixed` hands each TCP connection to this machine's own TCP, through a listener on the TUN's address, so it gets the system's congestion control, buffers and offloads, often faster for bulk transfers, and keeps UDP and ICMP in gVisor; JumpWay still decides each connection before the system sees its SYN. `mixed` needs an address of the TUN whose subnet holds another address, an IPv4 one of `/30` or wider or an IPv6 one of `/126` or wider, as the defaults are; a family without one stays on gVisor. The Settings page of the Web UI sets it as Network stack.
- TCP timeouts: JumpWay uses the defaults of github.com/wzshiming/tun and has no option to change them:
    - A captured TCP connection that the rule has not connected to its destination within 30 seconds is refused: the client gets a reset.
    - Once one side of a TCP connection has finished sending, the connection is closed when the other direction has carried no data for 60 seconds; data restarts the clock.
    - TCP keepalive runs towards the client: probes start after 60 seconds of idleness and repeat every 15 seconds, and after 9 unanswered probes, about 195 seconds in all, the connection is closed.
    - A connection open in both directions is not closed for being idle while its client still answers the probes.
- UDP and DNS options: the top-level `udp` sets how the TUN and TPROXY entries treat the UDP they capture, whichever rule carries them, and how every proxy rule's listener serves SOCKS5 UDP (see [SOCKS5 UDP](#socks5-udp)); the top-level `dns` sets how the two entries treat the DNS queries they capture; the top-level `ip` sets the IP families JumpWay leaves out, for the two entries and the DNS answers alike. The Settings page of the Web UI edits all three, like the `tun` and `tproxy` options below, and saves only the fields that differ from this machine's defaults. Every field is optional, an absent one keeps the behaviour the next items describe, and changing one restarts the rule that carries the TUN or TPROXY entry, keeping the entry on it; a `udp` change also restarts every proxy rule, while a `dns` or `ip` change leaves the other rules running.
    ```yaml
    udp:
      mode: proxy         # proxy (default), direct or block
      nat: symmetric      # full-cone or symmetric; absent chooses as described below
      idle: 60            # seconds, 60 when absent or 0
    dns:
      servers:            # asked in order, the next when one fails; absent asks the server each query was sent to, over TCP
        - tls://1.1.1.1?sni=cloudflare-dns.com  # DNS over TLS, port 853 by default
        - tls://dns.google
        - tcp://dns.example                     # DNS over TCP, port 53 by default
        - 8.8.8.8:53                            # DNS over UDP, as udp://8.8.8.8; an IP
      rule: office        # the proxy rule whose way carries the queries; absent: the rule carrying the entry
      # direct: true      # or send them from this machine, through no way
      idle: 10            # seconds, 10 when absent or 0
    ip:
      disable_ipv6: true  # leave IPv6 out (or disable_ipv4, never both)
    ```
- DNS: JumpWay does not change the system DNS. DNS queries over UDP or TCP to port 53 of a captured address are answered by JumpWay. Without `dns.servers` it asks each as DNS over TCP to port 53 of the address queried, which therefore needs only TCP, whatever `udp.mode` says. With `dns.servers` set, every such query goes to those servers instead, and the replies still come back from the address queried. Each server is `tls://host[:port]` for DNS over TLS (RFC 7858), port 853 by default, whose certificate is verified against the system's roots for the host, or for the name `?sni=name` gives, as `tls://1.1.1.1?sni=cloudflare-dns.com`; `tcp://host[:port]` for DNS over TCP; or `udp://IP[:port]` or plain `IP:port` for DNS over UDP, port 53 by default. An IPv6 host is written in brackets, and a UDP server is an IP, since a name would have to be resolved on this machine by the very DNS JumpWay serves. A query goes to the first server and on to the next when one cannot be reached, does not answer in time or answers SERVFAIL, the servers sharing the `dns.idle` the query has, and a server that failed is asked after the others for the next 30 seconds. The connections to each server, TLS ones included, are kept open and shared by the queries until no DNS session is left; over UDP, each server gets one socket, and a reply it truncates is asked again over TCP to the same server. A DNS session ends after `dns.idle` seconds (10 by default) without queries or replies. So set the system DNS to a public resolver for remote resolution, or set `dns.servers`, with a `tls://` server to keep the queries private past the way's last hop.
    - Way: the queries go through the way of the rule carrying the entry (directly for a rule without one); `dns.rule` names another proxy rule, whose way carries them instead, even while that rule is disabled, its traffic counted towards it, and `dns.direct: true` sends them from this machine, out of the capture. The two cannot both be set. Queries over UDP take that rule's UDP as `udp.mode` and `udp.nat` say (see Other UDP), so a way whose last hop cannot carry UDP, or `udp.mode: block`, leaves a UDP server unanswered, and the next server is asked; queries over TCP and TLS need only TCP. A change to the way of the `dns.rule` rule restarts the rule carrying the entry.
    - Local servers: through the TUN, a resolver the TUN does not route, such as one in a `no_proxy` network, is still queried directly; the TPROXY entry captures the queries to every server by default, and the TUN entry with rules that capture them before they pass the server, such as `udp->53` before `pass->@reserved`, and both relay those to a server their rules pass, such as a router on the LAN, directly instead of through the way, whatever `dns.rule` says (see TPROXY entry). A server of `dns.servers` that the rules pass is asked directly the same way.
    - Earlier versions: their `dns.server`, a single host:port, still reads as `servers` holding `tcp://` and that server, and cannot be set with `servers`. Their `dns.mode: udp` still has JumpWay leave the queries alone: port 53 gets no special handling and is treated as Other UDP below, so `udp.mode: block` drops it and `udp.mode: direct` sends it from this machine; it takes no other `dns` setting. The Settings page shows that it is set, and saving any DNS setting there replaces it.
- IP families: `ip.disable_ipv6: true` leaves IPv6 out, so that applications connect over IPv4 alone, as when the way or the network has no IPv6; `ip.disable_ipv4: true` does the same to IPv4, and the two cannot both be set. The TUN and TPROXY entries refuse their captured connections and datagrams to addresses of the disabled family at once, a TCP connection with a reset, rather than dial them through the way, whatever the `dns` settings say: an application that got such an address, as a literal, from a cache or from a DNS reply, falls back to the other family instead of waiting, which matters most under TPROXY, where the packet filter completes the connection before the way is dialed. DNS queries to port 53 are never refused. The DNS queries JumpWay answers, over UDP and TCP alike, are also answered without addresses of that family: AAAA (or A) queries get an empty answer at once, and those records and the `ipv6hint` (or `ipv4hint`) of SVCB and HTTPS records are taken out of other replies. With the `dns.mode: udp` of earlier versions, the replies the DNS servers send back, as datagrams from port 53 and as the messages of a TCP connection to port 53, lose those records and hints on their way to the application, which gets an empty answer to an AAAA (or A) query. A DNSSEC-validating client finds such a reply bogus. The other settings have to leave the kept family something to work with, or the configuration is refused: each of `dns.servers` given as an IP is of the kept family; `tun.addresses`, when set, hold an address of the kept family, since the TUN would refuse all it captures otherwise; and `tun.stack: mixed` needs such an address with a subnet that holds another. The previews of the TUN and TPROXY settings on the Settings page say which family is refused.
    - The answers to the queries JumpWay answers are cached, and a repeated query is answered from the cache without asking the DNS server: an answer that returns records is kept for the smallest TTL among its records, at most one hour, and a "no such name" or "no such record" answer for as long as its SOA record says, at most 60 seconds. An answer past its lifetime still answers, with TTLs of 0, for up to 24 hours while the DNS server is asked for a new one or does not answer. The cache holds at most 4096 answers and is emptied when the TUN closes or its rule restarts; JumpWay has no option to change it. Queries with the `dns.mode: udp` of earlier versions and those a client sends over TCP are not cached.
    - An attempt to connect to a DNS server that has not succeeded within `dns.idle` seconds is abandoned and the queries waiting for it are dropped, and a query that a broken connection to the DNS server left unanswered is sent once more on a new connection.
- Other UDP: with `udp.mode` absent or `proxy`, a rule with a way sends each session (a client address and port) of other UDP to a captured address through the way, by default as one association relayed full cone, which sends its datagrams to every destination and returns replies from any source, when the way's last hop offers UDP that can address every destination, today a SOCKS5 last hop's UDP ASSOCIATE (`socks5://` or `socks5h://`). Its control connection goes through the earlier hops like TCP, while the datagrams go straight from this machine to the proxy's UDP relay, even when the SOCKS5 hop sits behind other hops; the socket to that relay escapes the TUN the way JumpWay's other connections do, bound to the physical interface when the relay is an address the TUN captures. A last hop that cannot carry UDP, such as an HTTP proxy, drops the datagrams without an ICMP error, so applications fall back to TCP only after their own timeout; a rule forwarding to a fixed or virtual target refuses UDP, dropping the datagrams the same way. A rule with a way that sends some destinations directly, through the `NO_PROXY` or `ONLY_PROXY` environment variables or a `no_proxy` entry of `*` or IP:port, instead dials each destination separately by default so that each follows those lists like TCP. A rule without a way sends each session directly over the physical interface from one socket, full cone by default, and those lists do not change that. `udp.mode: direct` sends a rule's UDP the same way from this machine whatever its way or target, so the way's proxies receive none of it, and `udp.mode: block` drops it without opening a socket, all but the DNS queries JumpWay answers, unless they go to a UDP server through this rule (see DNS). `udp.nat: full-cone` keeps one association or socket for the session without consulting those lists for each destination: only the session's first destination follows them, and when the connection it gets is tied to that single destination, as a direct one is, the session still uses one connection per destination; `udp.nat: symmetric` uses one per destination: through a SOCKS5 way an association each, and from this machine a connected socket each that escapes the TUN like JumpWay's direct TCP connections. A session ends after `udp.idle` seconds (60 by default) without datagrams, and a destination's own association or socket that has gone as long without datagrams to or from it is closed at the session's next datagram. Ping to a captured address gets no reply.
- VPN tunnels: a UDP session that sends a WireGuard message or a disco message of Tailscale, which finds the paths of its WireGuard tunnels, leaves from this machine out of the capture from that datagram on, whatever `udp.mode` says and whatever the rule's way: the transport of a VPN running on this machine, such as Tailscale's to its peers, is never sent through a way that may itself go over that VPN. Its datagrams do not show in the rule's statistics.
- SOCKS5 UDP on a rule's listener: the `udp` options apply to every proxy rule's SOCKS5 listener whether or not a TUN is selected, as [SOCKS5 UDP](#socks5-udp) describes. While a TUN is selected, with `udp.mode` absent the datagrams the listener's SOCKS5 server relays from its own plain socket to captured addresses enter the TUN like any other program's, and those an association sends from this machine, with `udp.mode: direct` or for a rule without a way, escape it like the rule's other direct connections.
- Device options: the top-level `tun` sets the device the TUN entry opens and what it captures, and the Settings page of the Web UI edits it. Every field is optional and an absent one keeps the default. Changing `rules` or `sets`, or the IP and CIDR entries of `no_proxy`, changes the routes and the rules of the open TUN in place: its flows go on, the other rules keep running and their connections keep escaping the TUN by its new routes. A `no_proxy` change still restarts every proxy rule, which shunts by it, so a TUN carried by a proxy rule reopens with it. Changing `name`, `addresses`, `mtu`, `strict_routes` or `stack` reopens the TUN on the rule that carries it, and so does a change in place that fails (the TUN then opens with the new settings, or shows why it cannot). `rules` and `sets` are written as those of `tproxy`, `@no_proxy` among the sets, and replace the defaults as a whole; the TUN routes what they may capture or reject, as Capture describes. The YAML below spells out the defaults; a rule of ports, a protocol or domains, such as `udp->53`, `reject:quic` or `tcp->*.example.com`, may match any destination, so the TUN routes every destination before it, and JumpWay lets through what the rules do not capture.
    ```yaml
    tun:
      name: jumpway                 # Linux appends a number (jumpway0) unless it holds %d; Windows names its adapter JumpWay by default; macOS ignores it
      addresses:                    # the device's own addresses, at most one per family
        - 198.18.0.1/30
        - fd00:6a77:7761::1/64
      mtu: 1500                     # 1280 to 65535, 1500 when absent or 0
      rules:                        # the first rule that matches decides; what no rule matches passes
        - pass->100.64.0.0/10,fd7a:115c:a1e0::/48,@no_proxy  # overlay networks and no_proxy: not routed
        - tcp                       # every other TCP connection and UDP flow: routed and captured
        - udp
      sets: {}                      # named sets of IPs and CIDRs for the rules, as office: [10.8.0.0/16]
      strict_routes: false          # Linux: true takes routes even where a narrower route (LAN, VPN) would keep them
      stack: gvisor                 # gvisor or mixed, see Stack
    ```
    The Settings page shows, under the form, the routes the rules generate and, in order, the rules JumpWay then matches the routed flows by in its own process with netflow's rule matcher, each with its action, what it matches and whether it reads the first bytes of a flow for its protocol or domain, the sets they name with their networks, and what no rule matches (Explain, `POST /apis/configs/tun/explain` with the settings), for the unsaved edits as well, without applying anything.
    For example, these rules leave the reserved blocks, the LAN and its DNS resolver among them, to the system's routes, refuse QUIC so that browsers fall back to HTTPS over TCP, and send SSH directly on every port:
    ```yaml
    tun:
      rules:
        - pass->@reserved,@no_proxy,100.64.0.0/10,fd7a:115c:a1e0::/48
        - reject:quic
        - pass:ssh
        - tcp
        - udp
    ```
- Status and failures: the Web UI shows a TUN badge on the rule currently carrying the TUN entry. If the prompt is denied or the TUN cannot be opened, the rule shows as stopped with a TUN error; nothing retries on its own until you choose Off, select the rule again in the TUN submenu, or reload the config. IPv6 setup failures next to an IPv4 address are only logged as warnings.
- Limits:
    - While the TUN entry is on, JumpWay's own outgoing connections bypass the TUN by binding to the interface that holds the default route (`IP_UNICAST_IF` on Windows); on Linux this needs kernel 5.7 or later unless JumpWay runs as root. On macOS the helper also adds an interface-scoped default route for the physical default interface when it is missing, so JumpWay's own connections can leave through it while capture routes point at the TUN; that route only steers sockets bound to the interface and remains after the TUN closes.
    - Hops that run a command on this machine (`cmd:` and `nc:` hops) connect from a child process whose sockets are not bound, so the TUN captures them like any other program's; list the addresses those commands connect to, such as that of `jump` in `cmd:ssh -W %h:%p jump`, in `no_proxy` as IPs or CIDRs.
    - `no_proxy` sources fetched over http or https (`from_file` URLs) are not bound either: a reload fetches them before it restarts any rule, so they go through the running TUN and its rule's way; keep them reachable that way or use local files.
    - Linux needs iproute2 (`ip`) and polkit (`/usr/bin/pkexec`).
    - Windows needs Windows 10 or later. The Wintun 0.14.1 DLL (by WireGuard LLC, license in `embedded/LICENSE.txt` of [github.com/wzshiming/wintun](https://github.com/wzshiming/wintun/blob/master/embedded/LICENSE.txt)) is embedded in JumpWay and loaded in memory by github.com/wzshiming/wintun, so nothing is written to disk; Windows installs the Wintun driver the first time the TUN entry is opened.

## TPROXY entry

The TPROXY entry captures the same traffic as the TUN entry without a virtual interface: the system packet filter redirects it to JumpWay, which sends it through the selected rule's way as the TUN entry does.
The implementation lives in [github.com/wzshiming/tproxy](https://github.com/wzshiming/tproxy).

- Select: the tray's TPROXY submenu, next to TUN, offers Off and the same rules as the TUN submenu, and restarts rules the same way. Only one of the two runs at a time: selecting a rule in one turns the other Off. Like the TUN entry, the choice is saved to the configuration, as `capture: {mode: tproxy, rule: NAME}`.
- Authorization: like the TUN entry, unless JumpWay runs as root (elevated on Windows), selecting it asks for administrator authorization with the same prompt, which runs `jumpway tproxy-elevated` as root through [github.com/wzshiming/tproxy/elevated](https://github.com/wzshiming/tproxy). That process changes the packet filter rules and holds the capture while the entry is on. It sends each captured flow to JumpWay over loopback, so the rule, the global `udp` and `dns` options and the rule's statistics run in JumpWay. JumpWay's own sockets are opened through it in turn. Both loopback connections need a secret that only that process and JumpWay know. An elevated JumpWay runs the capture itself, through the same loopback relay. The prompt appears every time the entry is selected, unless the privileged service keeps the authorization (see [Keep the administrator authorization](#keep-the-administrator-authorization)). If it is denied, the rule shows as stopped with a TPROXY error.
- Capture: macOS uses `pf` (rules in the `tproxy` anchor), Linux `iptables` (`ip6tables` for IPv6, `ipset` when installed) or `nftables`, and Windows WinDivert, embedded in JumpWay; on Windows the firewall has to let JumpWay accept incoming connections. By default the DNS queries to every server are captured, over UDP and TCP, then every TCP connection and UDP datagram of this machine except those to the address blocks the IANA reserves, private networks such as 10.0.0.0/8 and 192.168.0.0/16 among them, to the machine itself, to the IP and CIDR entries of `no_proxy`, and to the UDP ports 67, 68, 137, 138, 1900, 5353 and 41641 (DHCP, NetBIOS, SSDP, mDNS and Tailscale's WireGuard). A captured DNS query to a server the TCP rules let through, such as a router on the LAN or Tailscale's MagicDNS at 100.100.100.100, is relayed over TCP directly rather than through the way; with the global `dns.servers` set, such a query goes to those servers and on to the one it was sent to when they answer NXDOMAIN or fail, so that names only the LAN or the VPN knows still resolve. On Linux, UDP beyond a single port needs the `nf_conntrack_netlink` module; without it only TCP and the UDP of single ports, such as DNS, are captured, and a warning is logged.
- Rules and flows: the global `udp` and `dns` options apply as for the TUN entry, and the Web UI shows the backend in a TPROXY row of the rule's card. JumpWay's own connections stay out of the redirection, opened by the elevated process: Linux marks their sockets, macOS marks them and binds them to ports 40000 to 44999, and Windows binds them to such ports. As with the TUN entry, `cmd:` and `nc:` hops run commands whose connections are captured like any other program's.
- Options: the top-level `tproxy` sets the capture, and the Settings page of the Web UI edits it. Every field is optional and an absent one keeps the default. Changing `rules` or `sets`, or the IP and CIDR entries of `no_proxy`, has the elevated process replace the packet filter rules of the running capture, without a new prompt; the flows the new rules still capture go on, and should it fail, the capture keeps its rules and is reinstalled with the new settings. A `no_proxy` change still restarts every proxy rule, so a capture carried by a proxy rule is reinstalled with it, and changing `backend` reinstalls the capture on the rule that carries it. `rules` are in the rule syntax of github.com/wzshiming/tproxy, `[NAME=][pass:|capture:|reject:][tcp|udp|PROTOCOL][->DESTS][<-SOURCES]`: the first rule that matches a connection or datagram decides whether it is captured (the default action), passed or rejected, and traffic no rule matches passes. PROTOCOL is one of `tls`, `http`, `http2`, `ssh`, `socks4`, `socks5`, `quic` or `unknown`, told from what the client sends first. DESTS and SOURCES are lists of IPs, CIDRs, ports and port ranges (`443`, `8000..8999`), networks with their port (`10.0.0.0/8:443`, `[2001:db8::1]:53`), domains (`example.com`, `*.example.com`, destinations only) and sets after `@`: `@reserved`, the blocks the IANA reserves; `@local`, the machine's own addresses (destinations only); `@no_proxy`, the IP and CIDR entries of `no_proxy`, which drops out of the rules while there are none; and those of `sets`. The rules replace the defaults as a whole; the YAML below spells out the defaults and adds a set.
    ```yaml
    tproxy:
      backend: iptables             # pf, iptables, nftables or windivert; the platform's when absent
      rules:
        - udp->53                                     # DNS to every server, the LAN's included
        - tcp->53                                     # and over TCP
        - pass->@reserved,@local,@no_proxy,@office    # the default has no office
        - pass:udp->67..68,137..138,1900,5353,41641   # DHCP, NetBIOS, SSDP, mDNS and Tailscale
        - tcp
        - udp
      sets:                         # named sets of IPs and CIDRs for the rules
        office: [10.8.0.0/16, 192.0.2.10]
    ```
- Explain: under the form, the Settings page shows what the settings, unsaved edits included, install with the chosen backend, which may be that of another system: the sockets the traffic is redirected to, the packet filter rules or the WinDivert filter of each family, and, shown as for the TUN entry, the rules JumpWay then matches the captured flows by in its own process (`POST /apis/configs/tproxy/explain` with the settings). Nothing is installed and no privileges are needed.
- Stopping: choosing Off, selecting another rule or the TUN entry, or quitting JumpWay removes the packet filter rules. The elevated process also removes them when JumpWay is killed, because it sees its connection to JumpWay close. If that process or an elevated JumpWay is killed itself, the rules stay and break the captured connections until the TPROXY entry is selected again, which replaces them, or until they are removed by hand.

## Keep the administrator authorization

The TUN and TPROXY entries ask for administrator authorization each time they open (see their sections). To be asked only once, install the privileged service: tick Keep Administrator Authorization in the tray, or run `jumpway privileged-service install`. Either asks for authorization once, then installs a service that runs with administrator privileges and starts `jumpway tun-helper` and `jumpway tproxy-elevated` for you, so that opening the TUN or TPROXY entry asks for nothing, across restarts of JumpWay and of the machine. Unticking the item, or `jumpway privileged-service remove`, removes the service, behind the prompt again; `jumpway privileged-service status` tells whether it is installed and listening.

- What is installed: a copy of the `jumpway` executable, in a directory of its own that only administrators can write to: `/Library/PrivilegedHelperTools/JumpWayHelper` on macOS, `/usr/local/libexec/jumpway-helper` on Linux and `%ProgramFiles%\JumpWay Helper` on Windows, and a system service named `JumpWayHelper` that runs it as `jumpway privileged-service run`: a launchd daemon on macOS, a system service (systemd where present) on Linux and a Windows service running as LocalSystem. It listens on the Unix socket `/var/run/jumpway-helper.sock` on macOS, `/run/jumpway-helper.sock` on Linux and `%ProgramFiles%\JumpWay Helper\run\helper.sock` on Windows (Windows 10 1803 or later).
- What it does: through [github.com/wzshiming/elevate/broker](https://github.com/wzshiming/elevate), it starts its own copy of `jumpway`, only as `tun-helper` or `tproxy-elevated`, only for the user who installed it, whose user ID (SID on Windows) it checks on each connection, and only for a `jumpway` of the same build as its copy, which it checks by the SHA-256 digest of the executable. It never runs a program it is handed. The helper it starts connects back to JumpWay as one started behind the prompt does.
- Updates: a JumpWay of another build, as after an update, falls back to the prompt and logs a warning until the service is installed again from the new build, which replaces it.
- When the service is not running or refuses, JumpWay asks for authorization as without it.
- On macOS and Linux, stopping or removing the service also stops the helpers it started, which closes the TUN or TPROXY entry they serve; on Windows they keep running until the entry closes.

## Headless and service

With `tray: false` in the config JumpWay runs headless: the enabled rules, the TUN or TPROXY entry that `capture` in the config selects (see [TUN entry](#tun-entry)), and the Web UI on `web_ui`, logging to `~/.jumpway/logs` without desktop alerts, until it is interrupted or its service stops, leaving the system proxy alone. Absent or `true`, it shows the tray. It takes effect at the next start:

```yaml
tray: false
```

`jumpway install` and `jumpway start` install and start an OS service that runs `jumpway`. On macOS it is a login item of the user's session with the user's config, so `tray` chooses whether it shows the tray. On Linux and Windows it is a system service, as root or LocalSystem with that account's home directory for the config, with no desktop to show a tray on, so it runs headless whatever `tray` is. `stop`, `remove` and `status` manage the service. Do not run the tray at the same time as a headless service of the same config, as both would listen on the same ports.

## License

Licensed under the MIT License. See [LICENSE](https://github.com/wzshiming/jumpway/blob/master/LICENSE) for the full license text.
