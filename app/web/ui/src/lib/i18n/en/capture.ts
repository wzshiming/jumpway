// TUN and TPROXY capture: UDP, DNS, IP, TUN and TPROXY settings and the generated rules.
export const capture = {
	tun: 'TUN',
	tproxy: 'TPROXY',
	udp: 'UDP',
	dns: 'DNS',
	ip: 'IP',
	udpMode: 'UDP mode',
	'udpMode.proxy': 'Through the exit chain',
	'udpMode.direct': 'Direct',
	'udpMode.block': 'Block',
	udpModeHelp:
		'Through the exit chain: sent via the exit chain of the rule carrying it. Direct: sent from this machine, bypassing the TUN and TPROXY capture. Block: dropped, and UDP ASSOCIATE is refused. Default: TUN and TPROXY UDP goes through the exit chain, while the SOCKS5 listener relays UDP ASSOCIATE from its own socket, not through the exit chain. Captured DNS queries (port 53) follow the DNS settings instead.',
	udpNat: 'UDP NAT',
	'udpNat.auto': 'Automatic',
	'udpNat.fullCone': 'Full cone',
	'udpNat.symmetric': 'Symmetric',
	udpNatHelp:
		'Full cone: one socket for all destinations, accepting replies from any source. Symmetric: one connection per destination. Automatic: full cone, unless the rule sends some destinations directly.',
	udpIdle: 'UDP idle timeout (s)',
	udpIdleHelp: 'Seconds without datagrams before a UDP session closes.',
	dnsServers: 'DNS servers',
	dnsServersPlaceholder: 'Server the query was sent to, over TCP',
	dnsServersHelp:
		'JumpWay answers the DNS queries the TUN or TPROXY entry captures, asking these servers instead of the one each query was sent to, one per line, in order: the next is tried when one fails. udp://IP[:port] for DNS over UDP (an IP) and tcp://host[:port] for DNS over TCP, both on port 53 by default, and tls://host[:port] for DNS over TLS, on port 853 by default (add ?sni=name to verify the certificate for a name other than the host). A plain IP[:port], such as 8.8.8.8, is DNS over UDP too. Empty asks the server each query was sent to, over TCP.',
	dnsVia: 'Ask through',
	dnsViaHelp:
		"Which way the queries to the DNS servers take. A proxy rule's way carries them even when the rule is stopped, and its traffic counts towards it; queries over UDP follow the UDP mode. Servers on the local network the capture rules let through are always asked directly.",
	dnsViaCapture: 'The rule carrying the capture',
	dnsViaDirect: 'Direct (from this machine)',
	dnsIdle: 'DNS timeout (s)',
	dnsIdleHelp:
		'Seconds a query waits for its answer, and a DNS session for queries, before it ends.',
	dnsFakeIP: 'Fake IP',
	'dnsFakeIP.off': 'Off (real addresses)',
	'dnsFakeIP.on': 'On',
	dnsFakeIPHelp:
		'Answers the A and AAAA queries the TUN or TPROXY entry captures at once with an address of the fake ranges, one per domain, instead of asking the servers. A connection to that address goes through the way to the domain itself, which the far end resolves, and the rules decide it by that domain: a rule naming only IPs or CIDRs matches none of these connections. A connection the rules let through goes directly to an address the DNS servers give. Domains of the list below, names of a single label, no_proxy domains and the hosts of the proxies get real addresses. Only the queries the entry captures get fake ones: a TUN captures those to the servers it routes, such as public ones, not those to a LAN server its rules let through.',
	dnsFakeRanges: 'Fake address ranges',
	dnsFakeRangesHelp:
		'The networks the fake addresses are taken from, one per line and at most one per IP family: /30 or wider for IPv4, /126 or wider for IPv6, outside the subnets of the TUN addresses. Once every address is taken, the one unused the longest is given to the next domain. Default: 198.19.0.0/16 and fd00:6a77:7761:1::/64.',
	dnsFakeFilter: 'Domains with real addresses',
	dnsFakeFilterHelp:
		'Domains answered with their real addresses, one per line, written as in the rules: example.com for the domain alone, *.example.com for those under it. Default: LAN suffixes such as *.lan, *.local and *.home.arpa, connectivity checks, NTP and *.ts.net.',
	dnsHosts: 'Hosts',
	dnsHostsPlaceholder: 'nas.lan 192.168.1.2',
	dnsHostsHelp:
		'Domains answered at once with addresses of their own, as a hosts file does, before fake IP and the servers: one domain per line with its IPv4 and IPv6 addresses, such as nas.lan 192.168.1.2 fd00::2; a line of a hosts file, 192.168.1.2 nas.lan, works too. *.example.com answers the domains under example.com. A domain gets no address of a family it lists none of. Changes apply without restarting the TUN or TPROXY entry.',
	dnsSystemHosts: 'System hosts file',
	'dnsSystemHosts.off': 'Off',
	'dnsSystemHosts.on': 'On',
	dnsSystemHostsHelp:
		"Also answers the queries by this machine's hosts file, after the hosts above: /etc/hosts, or C:\\Windows\\System32\\drivers\\etc\\hosts on Windows. Edits to the file apply within seconds.",
	dnsSystemHostsFile: '{path}: {count} domains',
	dnsSystemHostsFileUnread: 'The hosts file of this machine',
	dnsSystemHostsReread: 'Read again',
	dnsSystemHostsUnreadable: 'Cannot read the file, so it answers nothing: {error}',
	dnsSystemHostsFirst: 'The first {count} shown.',
	ipFamily: 'IP families',
	'ipFamily.both': 'IPv4 and IPv6',
	'ipFamily.ipv4': 'IPv4 only (disable IPv6)',
	'ipFamily.ipv6': 'IPv6 only (disable IPv4)',
	ipFamilyHelp:
		'The family apps should connect over, as when the proxy or network has no IPv6: captured connections to the other family are refused at once, so apps fall back instead of waiting, and DNS answers lose its addresses. DNS queries (port 53) are never refused. The DNS servers and the TUN addresses must keep an address of the family used.',
	udpScope:
		"For the UDP the TUN and TPROXY entries capture, whichever rule carries them, and, once a mode is set, every rule's SOCKS5 UDP ASSOCIATE.",
	dnsScope: 'For the DNS queries the TUN and TPROXY entries capture, whichever rule carries them.',
	tunScope:
		"For the virtual network interface the TUN entry opens. Fields left at this machine's defaults are not saved.",
	tunName: 'Interface name',
	tunNameHelp:
		'Name of the virtual interface: jumpway0 and up on Linux, JumpWay on Windows by default. Linux appends a number unless the name holds %d. macOS ignores it and picks a utunN.',
	tunAddresses: 'Interface addresses',
	tunAddressesHelp:
		"The interface's own addresses with their prefix length, one per line and at most one per IP family. Default: 198.18.0.1/30 and fd00:6a77:7761::1/64.",
	tunMTU: 'MTU',
	tunMTUHelp: 'MTU of the interface, from 1280 to 65535. Default: 1500.',
	tunStrictRoutes: 'Route priority',
	'tunStrictRoutes.off': 'Keep LAN and VPN routes',
	'tunStrictRoutes.on': 'Take every route (strict)',
	tunStrictRoutesHelp:
		"Linux only. By default a route narrower than a default one, such as the LAN's or a VPN's, keeps its destinations out of the TUN. Strict takes every destination the rules route all the same.",
	tunStack: 'Network stack',
	'tunStack.gvisor': 'gVisor (all in userspace)',
	'tunStack.mixed': "Mixed (system's TCP)",
	tunStackHelp:
		"What terminates the captured traffic. gVisor handles TCP, UDP and ICMP in JumpWay's own userspace network stack. Mixed hands TCP to this machine's own TCP, with its congestion control, buffers and offloads, often faster for bulk transfers, and keeps UDP and ICMP in gVisor; it needs an interface address whose subnet holds another address, as /30 or wider. Default: gVisor.",
	'fuse.off': 'Off',
	'fuse.block': 'Block traffic',
	tunFuseHelp:
		"What the TUN does while it is on but not up \u2014 starting, restarting after a change of these settings, or failed until it is back. Block traffic: TPROXY's packet filter blocks what the TUN would capture instead of letting it out directly; JumpWay's own connections still go out. Needs the administrator privileges of TPROXY. Default: off.",
	tunRules: 'Rules',
	tunRulesHelp:
		'One rule per line, written as the TPROXY rules, such as pass->@office or reject:quic; the first that matches decides and unmatched traffic passes. The TUN routes the destinations a rule may capture or reject, less those an earlier rule passes whatever the traffic, such as pass->@reserved, and JumpWay decides the rest of each flow by the rules. Default: pass reserved, overlay networks such as Tailscale among them, local and no_proxy, as TPROXY does, capture all other TCP and UDP. The options turned on under Compatibility put their rules first: tailscale passes its overlay networks 100.64.0.0/10 and fd7a:115c:a1e0::/48, the set @tailscale, whatever these rules say.',
	tunSets: 'Sets',
	tunSetsHelp:
		'Named sets of IPs and CIDRs for the rules, one per line as name = IPs and CIDRs separated by commas. reserved, local and no_proxy are taken.',
	tunExplain: 'Generated routes',
	tunExplainHelp:
		'What these settings, unsaved edits included, route into the TUN, generated from the rules, and the rules JumpWay still decides the routed flows by. Nothing is applied.',
	tunExplainProcessNone: 'None: every flow the routes take goes through the rule.',
	tproxyExplain: 'Generated system rules',
	tproxyExplainHelp:
		'What these settings, unsaved edits included, install in the packet filter of the chosen backend, which may be that of another system, and the rules JumpWay still decides the captured flows by. Nothing is installed. Ports from 65001 stand for those the system picks.',
	tproxyExplainProcessNone: 'None: every flow the packet filter captures goes through the rule.',
	explainRun: 'Explain',
	explainAgain: 'Explain again',
	explainStale: 'The settings changed since; explain again to see them.',
	explainRoutes: '{count} routes',
	explainNone: 'None.',
	explainProcess: 'Decided by JumpWay',
	explainFamilyRefused:
		'Before any rule, JumpWay refuses every captured {refused} connection and UDP flow at once, all but DNS (port 53), as the IP settings keep {kept} alone; DNS answers lose the {refused} addresses.',
	explainProcessHint:
		'Matched in order by netflow rule in JumpWay; the first that matches a flow decides.',
	explainColumnRule: 'Rule',
	explainColumnAction: 'Action',
	explainColumnMatch: 'Matches',
	'explainAction.capture': 'Through the way',
	'explainAction.pass': 'Direct',
	'explainAction.reject': 'Reject',
	explainAnyNetwork: 'TCP and UDP',
	explainPorts: 'Ports {list}',
	explainTo: 'To {list}',
	explainFrom: 'From {list}',
	explainSourcePorts: 'Source ports {list}',
	explainSniffs: 'Reads the first bytes for the protocol or the domain before deciding',
	explainOtherwise: 'Anything else',
	explainOtherwiseMatch: 'No rule matches',
	explainSets: 'Sets',
	explainBackend: 'Backend: {backend}',
	explainSockets: 'Sockets',
	explainTCPListener: 'tcp listener on port {port}',
	explainUDPSocket: 'udp socket on port {port}',
	explainUDPPortSocket: 'udp socket of the datagrams to port {target} on port {port}',
	'explainAction.redirect': 'To JumpWay :{port}',
	explainNarrow: '{count} narrower networks are passed by JumpWay, not the packet filter',
	explainRules: 'Rules',
	explainRulesHelp:
		"Each rule in order, as the two steps read it. The packet filter matches first, for every family listed above unless a rule says otherwise: it redirects traffic to JumpWay or lets it pass, and JumpWay's own traffic always passes before it. JumpWay then matches the flows redirected to it, the first rule that matches deciding. A rule by protocol or domain is JumpWay's alone. A pass rule is installed with its wide networks only, IPv4 up to /16 and IPv6 up to /48, so the packet filter stays short; JumpWay passes the narrower ones, such as single no_proxy addresses.",
	explainColumnFilter: 'Packet filter',
	explainColumnJumpWay: 'JumpWay',
	explainNotInFilter: 'Not in the filter',
	explainSystemSniffs:
		'Matched here by address and port alone; JumpWay then checks the protocol or domain',
	explainFamilies: 'Families: {list}',
	explainFamilyOnly: '{family} only',
	explainNoNetworks: 'none',
	explainMoreNetworks: '… {count} more',
	explainCommands: 'Commands the backend runs',
	explainShared: 'same for every family',
	tproxyScope:
		"For the packet filter capture the TPROXY entry installs. Fields left at this machine's defaults are not saved.",
	tproxyBackend: 'Backend',
	'tproxyBackend.pf': 'pf (macOS)',
	'tproxyBackend.iptables': 'iptables (Linux)',
	'tproxyBackend.nftables': 'nftables (Linux)',
	'tproxyBackend.windivert': 'WinDivert (Windows)',
	tproxyBackendHelp: 'Packet filter that redirects the traffic. Default: the one of this system.',
	tproxyFuseHelp:
		"What TPROXY does while it is on but not up \u2014 starting, restarting after a change of these settings, or failed until it is back. Block traffic: the packet filter blocks what it would capture instead of letting it out directly; JumpWay's own connections still go out. Default: off.",
	tproxyRules: 'Rules',
	tproxyRulesHelp:
		'One rule per line, as [name=][pass:|capture:|reject:][tcp|udp|protocol][->destinations][<-sources], such as udp->53 or pass:tls->*.example.com; the first that matches decides and unmatched traffic passes. Protocols are tls, http, http2, ssh, socks4, socks5, quic and unknown. Destinations and sources are IPs, CIDRs, ports such as 443 or 8000..8999, domains, and sets after @: @reserved, @local, @no_proxy (the IP and CIDR entries of No proxy) and those below. Default: capture DNS to every server, pass reserved, local and no_proxy, capture all other TCP and UDP. The options turned on under Compatibility add their sets, such as @tailscale, the overlay networks 100.64.0.0/10 and fd7a:115c:a1e0::/48 of the option tailscale.',
	tproxySets: 'Sets',
	tproxySetsHelp:
		'Named sets of IPs and CIDRs for the rules, one per line as name = IPs and CIDRs separated by commas. reserved, local and no_proxy are taken.'
};
