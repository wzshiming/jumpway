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
    - [x] TUN entry: route this machine's traffic through a rule via a virtual network interface (macOS, Linux and Windows, see [TUN entry](#tun-entry))
    - [x] TPROXY entry: route this machine's traffic through a rule via the system packet filter (macOS, Linux and Windows, see [TPROXY entry](#tproxy-entry))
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
    - [x] Several rules at once, each on its own port
    - [x] Remote entry: bind the port on another machine over SSH (bridge bind)
    - [x] Port forwarding to a fixed target
    - [x] Proxy authentication (username/password)
- [x] Traffic statistics per rule, hop, proxy URL and target
    - [x] Live bandwidth, totals, connections, latency and parent hop in the Web UI
    - [x] Prometheus exposition at `/metrics`
- [x] Support multiple proxy protocols on a port [Any Proxy](https://github.com/wzshiming/anyproxy)
- [x] Proxy protocol
    - [x] [SSH Proxy](https://github.com/wzshiming/sshproxy)
    - [x] [Http Proxy](https://github.com/wzshiming/httpproxy)
    - [x] [Socks4](https://github.com/wzshiming/socks4)
    - [x] [Socks5](https://github.com/wzshiming/socks5)
    - [x] [Shadow Socks](https://github.com/wzshiming/shadowsocks)

## TUN entry

Like the System Proxy, the TUN entry is chosen at runtime from the tray (macOS, Linux and Windows): this machine's traffic enters a TUN virtual network interface and TCP connections go to their destination through the selected rule's way.
The TUN implementation lives in [github.com/wzshiming/tun](https://github.com/wzshiming/tun).

- Select: the tray's TUN submenu, next to System Proxy, has an Off entry and one entry per enabled rule; rules with a remote listen (`listen.way`) or a virtual listen (`listen.virtual`) are not offered. The submenu appears on macOS, Linux and Windows. Turning the TUN entry on or off (Off to a rule or back) restarts every enabled rule, because their bypass routing changes; switching from one rule to another restarts only those two rules, and the previous rule's device closes. Like the System Proxy choice, the TUN entry is Off when JumpWay starts and is not saved to the configuration.
- Authorization: unless JumpWay runs as root (elevated on Windows), opening the TUN asks for administrator authorization (an `osascript` prompt on macOS, polkit's `pkexec` on Linux, a UAC prompt on Windows through [github.com/wzshiming/elevate](https://github.com/wzshiming/elevate)). On macOS and Linux it is used only to run `jumpway tun-helper` as root, which creates and configures the interface, hands it to JumpWay and exits; nothing is installed. On Windows the UAC prompt runs `jumpway tun-helper`, which creates a Wintun adapter and relays packets to JumpWay over a loopback connection while the TUN is open; an elevated JumpWay opens the adapter directly. So the prompt appears every time the TUN entry is opened, not only the first.
- Capture: by default JumpWay routes all IPv4 and IPv6 destinations into the TUN except the IP and CIDR entries of `no_proxy` (`list`, the variables named in `from_env` such as `NO_PROXY`, and `from_file`), the blocks no route reaches: loopback, link-local and multicast, though the NAT64 prefixes within `::/8` stay routed, and the blocks of overlay networks such as Tailscale, the shared address space `100.64.0.0/10` and `fd7a:115c:a1e0::/48`, whose own interfaces route them, so that JumpWay's connections to such hops and to MagicDNS at 100.100.100.100 leave through them (see Device options to change any of these). A route of the main table narrower than a default one, such as the LAN's or a VPN's, keeps its destinations out of the TUN unless `strict_routes` is set on Linux. JumpWay's own connections, including those to the rule's hops, escape the TUN by binding the physical interface (see Limits). Host and domain entries of `no_proxy` cannot become routes and do not apply to TUN traffic. The interface and its routes disappear when you choose Off, select another rule, or JumpWay exits.
- TCP timeouts: JumpWay uses the defaults of github.com/wzshiming/tun and has no option to change them:
    - A captured TCP connection that the rule has not connected to its destination within 30 seconds is refused: the client gets a reset.
    - Once one side of a TCP connection has finished sending, the connection is closed when the other direction has carried no data for 60 seconds; data restarts the clock.
    - TCP keepalive runs towards the client: probes start after 60 seconds of idleness and repeat every 15 seconds, and after 9 unanswered probes, about 195 seconds in all, the connection is closed.
    - A connection open in both directions is not closed for being idle while its client still answers the probes.
- UDP and DNS options: the top-level `udp` sets how the TUN and TPROXY entries treat the UDP they capture, whichever rule carries them, and how every proxy rule's listener serves SOCKS5 UDP (see SOCKS5 UDP on a rule's listener below); the top-level `dns` sets how the two entries treat the DNS queries they capture; the top-level `ip` sets the IP families JumpWay leaves out, for the two entries and the DNS answers alike. The Settings page of the Web UI edits all three, like the `tun` and `tproxy` options below: it fills every unset field with this machine's default (from `GET /apis/configs/defaults`), marks a field that differs from it with a Reset button that puts the default back, and saves only the fields that differ, so the others stay unset in `config.yaml`; per-rule settings may come later. Every field is optional, an absent one keeps the behaviour the next items describe, and changing one restarts the rule that carries the TUN or TPROXY entry, keeping the entry on it; a `udp` change also restarts every proxy rule, while a `dns` or `ip` change leaves the other rules running.
    ```yaml
    udp:
      mode: proxy         # proxy (default), direct or block
      nat: symmetric      # full-cone or symmetric; absent chooses as described below
      idle: 60            # seconds, 60 when absent or 0
    dns:
      mode: tcp           # tcp (default) or udp
      server: 1.1.1.1:53  # tcp mode only
      idle: 10            # seconds, 10 when absent or 0; tcp mode only
    ip:
      disable_ipv6: true  # leave IPv6 out (or disable_ipv4, never both)
    rules:
      - name: default
        listen: {port: 1087}
        forward:
          way: [{lb: [socks5://proxy:1080]}]
    ```
- DNS: JumpWay does not change the system DNS. With `dns.mode` absent or `tcp`, DNS queries over UDP or TCP to port 53 of a captured address are answered by JumpWay, which asks them as DNS over TCP to port 53 of the same address through the way of the rule carrying the entry (directly for a rule without one), which therefore needs only TCP, whatever `udp.mode` says; with `dns.server` set, every such TCP connection goes through the way to that host:port instead, and the replies still come back from the address queried. A DNS session ends after `dns.idle` seconds (10 by default) without queries or replies. So set the system DNS to a public resolver for remote resolution, or set `dns.server`. Through the TUN, a resolver the TUN does not take, such as a router on the LAN or one in a `no_proxy` network, is still queried directly; the TPROXY entry captures the queries to every server by default and relays those to a server its rules pass, such as the router, over TCP directly instead of through the way (see TPROXY entry). With `dns.mode: udp`, port 53 gets no special handling and is treated as Other UDP below, so `udp.mode: block` drops it and `udp.mode: direct` sends it from this machine.
- IP families: `ip.disable_ipv6: true` leaves IPv6 out, so that applications connect over IPv4 alone, as when the way or the network has no IPv6; `ip.disable_ipv4: true` does the same to IPv4, and the two cannot both be set. The TUN and TPROXY entries refuse their captured connections and datagrams to addresses of the disabled family at once, a TCP connection with a reset, rather than dial them through the way, whatever `dns.mode` says: an application that got such an address, as a literal, from a cache or from a DNS reply, falls back to the other family instead of waiting, which matters most under TPROXY, where the packet filter completes the connection before the way is dialed. DNS queries to port 53 are never refused. With `dns.mode` absent or `tcp`, the relayed DNS queries, over UDP and TCP alike, are also answered without addresses of that family: AAAA (or A) queries get an empty answer at once, and those records and the `ipv6hint` (or `ipv4hint`) of SVCB and HTTPS records are taken out of other replies. A DNSSEC-validating client finds such a reply bogus.
    - With `dns.mode` absent or `tcp`, answers to the queries relayed over TCP are cached, and a repeated query is answered from the cache without asking the DNS server: an answer that returns records is kept for the smallest TTL among its records, at most one hour, and a "no such name" or "no such record" answer for as long as its SOA record says, at most 60 seconds. An answer past its lifetime still answers, with TTLs of 0, for up to 24 hours while the DNS server is asked for a new one or does not answer. The cache holds at most 4096 answers and is emptied when the TUN closes or its rule restarts; JumpWay has no option to change it. Queries with `dns.mode: udp` and those a client sends over TCP are not cached.
    - With `dns.mode` absent or `tcp`, an attempt to connect to the DNS server that has not succeeded within `dns.idle` seconds is abandoned and the queries waiting for it are dropped, and a query that a broken connection to the DNS server left unanswered is sent once more on a new connection.
- Other UDP: with `udp.mode` absent or `proxy`, a rule with a way sends each session (a client address and port) of other UDP to a captured address through the way, by default as one association relayed full cone, which sends its datagrams to every destination and returns replies from any source, when the way's last hop offers UDP that can address every destination, today a SOCKS5 last hop's UDP ASSOCIATE (`socks5://` or `socks5h://`). Its control connection goes through the earlier hops like TCP, while the datagrams go straight from this machine to the proxy's UDP relay, even when the SOCKS5 hop sits behind other hops; the socket to that relay escapes the TUN the way JumpWay's other connections do, bound to the physical interface when the relay is an address the TUN captures. A last hop that cannot carry UDP, such as an HTTP proxy, drops the datagrams without an ICMP error, so applications fall back to TCP only after their own timeout; a rule forwarding to a fixed or virtual target refuses UDP, dropping the datagrams the same way. A rule with a way that sends some destinations directly, through the `NO_PROXY` or `ONLY_PROXY` environment variables or a `no_proxy` entry of `*` or IP:port, instead dials each destination separately by default so that each follows those lists like TCP. A rule without a way sends each session directly over the physical interface from one socket, full cone by default, and those lists do not change that. `udp.mode: direct` sends a rule's UDP the same way from this machine whatever its way or target, so the way's proxies receive none of it, and `udp.mode: block` drops it without opening a socket, all but the DNS queries that `dns.mode` relays over TCP (see DNS). `udp.nat: full-cone` keeps one association or socket for the session without consulting those lists for each destination: only the session's first destination follows them, and when the connection it gets is tied to that single destination, as a direct one is, the session still uses one connection per destination; `udp.nat: symmetric` uses one per destination: through a SOCKS5 way an association each, and from this machine a connected socket each that escapes the TUN like JumpWay's direct TCP connections. A session ends after `udp.idle` seconds (60 by default) without datagrams, and a destination's own association or socket that has gone as long without datagrams to or from it is closed at the session's next datagram. Ping to a captured address gets no reply.
- VPN tunnels: a UDP session that sends a WireGuard message or a disco message of Tailscale, which finds the paths of its WireGuard tunnels, leaves from this machine out of the capture from that datagram on, whatever `udp.mode` says and whatever the rule's way: the transport of a VPN running on this machine, such as Tailscale's to its peers, is never sent through a way that may itself go over that VPN. Its datagrams do not show in the rule's statistics.
- SOCKS5 UDP on a rule's listener: the `udp` options also apply to the UDP ASSOCIATE requests every proxy rule's SOCKS5 listener serves, whether or not a TUN is selected. With `udp.mode` absent nothing changes: the listener's SOCKS5 server relays each association from its own plain socket, not through the rule's way, and while a TUN is selected that socket's datagrams to captured addresses enter the TUN like any other program's. With `udp.mode: proxy` the association's datagrams go through the rule's way as Other UDP describes (from this machine for a rule without a way); with `direct` they leave from this machine without the way, escaping a selected TUN like the rule's other direct connections; with `block` the ASSOCIATE request is refused. `udp.nat` chooses between one association or socket for all of an association's destinations and one per destination as above, and with `udp.idle` a destination's own association or socket that has gone as long without datagrams is closed at the association's next datagram; the association itself lasts as long as the client's control connection.
- Device options: the top-level `tun` sets the device the TUN entry opens and what it captures, and the Settings page of the Web UI edits it. Every field is optional and an absent one keeps the default; changing one reopens the TUN on the rule that carries it. The TUN takes `routes` less `exclude` and the IP and CIDR entries of `no_proxy`, plus `include`, of the families of `addresses`. A list replaces its default as a whole, so to add to the defaults, copy them; the YAML below spells out the defaults.
    ```yaml
    tun:
      name: jumpway                 # Linux appends a number (jumpway0) unless it holds %d; Windows names its adapter JumpWay by default; macOS ignores it
      addresses:                    # the device's own addresses, at most one per family
        - 198.18.0.1/30
        - fd00:6a77:7761::1/64
      mtu: 1500                     # 1280 to 65535, 1500 when absent or 0
      routes: [0.0.0.0/0, ::/0]     # IPs and CIDRs routed into the TUN: every destination
      exclude:                      # IPs and CIDRs of routes left to the existing routes: the blocks no route reaches,
        [127.0.0.0/8, 169.254.0.0/16, 224.0.0.0/3, ::/8, fe80::/10, ff00::/8,  # and the shared address space and
         100.64.0.0/10, fd7a:115c:a1e0::/48]                                  # Tailscale's IPv6 block (overlay networks)
      include: [64:ff9b::/96, 64:ff9b:1::/48]  # routed all the same though exclude or no_proxy holds them: NAT64
      strict_routes: false          # Linux: true takes routes even where a narrower route (LAN, VPN) would keep them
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

- Select: the tray's TPROXY submenu, next to TUN, offers Off and the same rules as the TUN submenu, and restarts rules the same way. Only one of the two runs at a time: selecting a rule in one turns the other Off. Like the TUN entry, it is Off when JumpWay starts and is not saved to the configuration.
- Authorization: like the TUN entry, unless JumpWay runs as root (elevated on Windows), selecting it asks for administrator authorization with the same prompt, which runs `jumpway tproxy-elevated` as root through [github.com/wzshiming/tproxy/elevated](https://github.com/wzshiming/tproxy). That process changes the packet filter rules and holds the capture while the entry is on. It sends each captured flow to JumpWay over loopback, so the rule, the global `udp` and `dns` options and the rule's statistics run in JumpWay. JumpWay's own sockets are opened through it in turn. Both loopback connections need a secret that only that process and JumpWay know. An elevated JumpWay runs the capture itself, through the same loopback relay. The prompt appears every time the entry is selected. If it is denied, the rule shows as stopped with a TPROXY error.
- Capture: macOS uses `pf` (rules in the `tproxy` anchor), Linux `iptables` (`ip6tables` for IPv6, `ipset` when installed) or `nftables`, and Windows WinDivert, embedded in JumpWay; on Windows the firewall has to let JumpWay accept incoming connections. By default the DNS queries to every server are captured, over UDP and TCP, then every TCP connection and UDP datagram of this machine except those to the address blocks the IANA reserves, private networks such as 10.0.0.0/8 and 192.168.0.0/16 among them, to the machine itself, to the IP and CIDR entries of `no_proxy`, and to the UDP ports 67, 68, 137, 138, 1900, 5353 and 41641 (DHCP, NetBIOS, SSDP, mDNS and Tailscale's WireGuard). A captured DNS query to a server the TCP rules let through, such as a router on the LAN or Tailscale's MagicDNS at 100.100.100.100, is relayed over TCP directly rather than through the way; with the global `dns.server` set, such a query goes to that server and on to the one it was sent to when that server answers NXDOMAIN or fails, so that names only the LAN or the VPN knows still resolve. On Linux, UDP beyond a single port needs the `nf_conntrack_netlink` module; without it only TCP and the UDP of single ports, such as DNS, are captured, and a warning is logged.
- Rules and flows: the global `udp` and `dns` options apply as for the TUN entry, and the Web UI shows the backend in a TPROXY row of the rule's card. JumpWay's own connections stay out of the redirection, opened by the elevated process: Linux marks their sockets, macOS marks them and binds them to ports 40000 to 44999, and Windows binds them to such ports. As with the TUN entry, `cmd:` and `nc:` hops run commands whose connections are captured like any other program's.
- Options: the top-level `tproxy` sets the capture, and the Settings page of the Web UI edits it. Every field is optional and an absent one keeps the default; changing one reinstalls the capture on the rule that carries it. `rules` are in the rule syntax of github.com/wzshiming/tproxy, `[NAME=][pass:|capture:|reject:][tcp|udp|PROTOCOL][->DESTS][<-SOURCES]`: the first rule that matches a connection or datagram decides whether it is captured (the default action), passed or rejected, and traffic no rule matches passes. PROTOCOL is one of `tls`, `http`, `http2`, `ssh`, `socks4`, `socks5`, `quic` or `unknown`, told from what the client sends first. DESTS and SOURCES are lists of IPs, CIDRs, ports and port ranges (`443`, `8000..8999`), networks with their port (`10.0.0.0/8:443`, `[2001:db8::1]:53`), domains (`example.com`, `*.example.com`, destinations only) and sets after `@`: `@reserved`, the blocks the IANA reserves; `@local`, the machine's own addresses (destinations only); `@no_proxy`, the IP and CIDR entries of `no_proxy`, which drops out of the rules while there are none; and those of `sets`. The rules replace the defaults as a whole; the YAML below spells out the defaults and adds a set.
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
- Stopping: choosing Off, selecting another rule or the TUN entry, or quitting JumpWay removes the packet filter rules. The elevated process also removes them when JumpWay is killed, because it sees its connection to JumpWay close. If that process or an elevated JumpWay is killed itself, the rules stay and break the captured connections until the TPROXY entry is selected again, which replaces them, or until they are removed by hand.

## License

Licensed under the MIT License. See [LICENSE](https://github.com/wzshiming/jumpway/blob/master/LICENSE) for the full license text.
