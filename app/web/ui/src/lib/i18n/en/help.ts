// Concept definitions behind the circled question marks.
export const help = {
	'help.now': 'Current rate: bytes per second over the last completed one-second window.',
	'help.nowTrend':
		'Current rate: bytes per second over the last completed one-second window. Where there is room beside the values, a line traces the last minute of samples while the page is open; it starts over after a reset or a pause.',
	'help.peak': 'Peak: the highest one-second rate seen since the statistics were last reset.',
	'help.peakSum':
		'Peak (sum): the peaks of the endpoints added together \u2014 an upper bound, as they need not have happened at the same time.',
	'help.total': 'Total: bytes transferred since JumpWay started or the statistics were last reset.',
	'help.last':
		'Last: when a byte last moved in this direction; hover the value for the exact time. A dash means none yet.',
	'help.connections':
		'Connections: still open / opened in total, counting only connections opened since JumpWay started or the last reset \u2014 one already open at a reset stays listed but is not counted. Behind an SSH hop, transports are counted rather than client connections.',
	'help.latency':
		'Latency: how long the last successful dial took / the average over all successful dials. Connection setup time, not a ping.',
	'help.latencyAggregate':
		'Latency: the last dial of the most recently active endpoint (traffic counts as activity, so not necessarily the newest dial) / the average over every endpoint, weighted by successful dials. Connection setup time, not a ping.',
	'help.failures':
		'Failures: dial attempts that did not connect / all dial attempts since the last reset.',
	'help.targetsEvicted':
		'Targets: a rule remembers at most 1000 targets. When more appear, idle targets with the oldest activity are dropped first; their traffic stays in the rule totals.',
	'help.upload': 'Upload \u2014 from the client towards the target.',
	'help.download': 'Download \u2014 from the target back to the client.',
	'help.page.stats':
		'One item per rule with the counters of its listener. Expand a rule for its chain: each hop and proxy URL with its own counters, and the targets.',
	'help.page.hosts':
		'Every proxy host named by a listen or exit hop, added up over all its URLs and rules. Summed peaks are an upper bound; the average latency is weighted by successful dials.',
	'help.page.targets':
		"Every target host reached through any rule, added up over all its addresses and rules. A name learned from a DNS reply through the TUN groups the addresses it answered with. Each rule remembers at most 1000 targets, so older idle ones may be missing. Addresses local processes reached without JumpWay are added, marked direct, from scans of this machine's sockets. Summed peaks are an upper bound; the average latency is weighted by successful dials.",
	'help.observedDirect':
		"Direct: local processes were seen connected to this address without JumpWay \u2014 not captured by the TUN or TPROXY, excluded by its rules, or with neither on. Found by scanning this machine's sockets while this page or the Processes page is open, so connections opened and closed between scans are missed and no traffic is counted. Sockets seen: distinct connections seen; Open now: those open in the latest scan. An address can carry rule labels and Direct together: some connections went through a rule and others bypassed JumpWay. A connection the TUN or TPROXY captured is never counted as direct, even while its rule is still dialing. Cleared with the statistics.",
	'help.targetAddresses':
		'Addresses: the distinct addresses of this host, as host:port with TCP or UDP, across all rules and exits.',
	'help.page.connections':
		'Connections open right now, one per client connection or UDP session, marked TCP or UDP, with the rule it uses and the route it took; at most 200 are listed.',
	'help.kpi.rules':
		'Rules whose listener is running right now, out of all configured rules; the rest are retrying (listen keeps failing, still trying), stopped, disabled, or of unknown state while the status has not loaded.',
	'help.kpi.active':
		'Connections across all rules opened since JumpWay started or the last reset and still open, and how many were opened in total since then.',
	'help.kpi.rate':
		'Bytes per second across all rules over the last completed second: \u2191 upload from clients towards targets, \u2193 download back. Where there is room beside the values, a line traces the last minute of samples while the page is open; it starts over after a reset or a pause.',
	'help.kpi.total':
		'Bytes transferred across all rules since JumpWay started or the statistics were last reset: \u2191 upload, \u2193 download.',
	'help.state':
		'State: whether the rule\u2019s listener is running. Retrying: it could not be started yet; the count is the consecutive failed attempts.',
	'help.mode':
		'Mode: a proxy rule serves HTTP, SOCKS4, SOCKS5 and SSH clients that pick their own destination; a port-forward rule pipes every connection to one target.',
	'help.route.entry':
		'Entry: where clients connect. On this machine, on the side of the first listen hop (which binds the port and carries connections back here), or on a virtual channel another rule forwards into.',
	'help.route.listenChain':
		'Listen chain: the proxies that bring connections from the remote entry back to this machine, in the order connections pass through them. Hop 1 binds the port; the last hop is dialed from this machine.',
	'help.route.target':
		'Target: where connections end, reached from the last hop of the exit chain. A port-forward rule pipes every connection to one host:port; a proxy rule takes the host:port each client asks for; a virtual channel hands connections to the rule listening on it.',
	'help.route.exitChain':
		'Exit chain: the proxies connections leave through, in the order they pass through them. The first is dialed from this machine; the last is the exit node that reaches the target. Direct means no proxy.',
	'help.tun':
		"TUN: a virtual network interface that sends this machine's TCP and UDP traffic through the rule's exit chain.",
	'help.tproxy':
		"TPROXY: the system packet filter (pf, iptables or WinDivert, named here) sends this machine's TCP, UDP and DNS through the rule's exit chain.",
	'help.systemProxy':
		"System proxy: points this machine's HTTP and HTTPS proxy settings at a local HTTP proxy rule, for the programs that follow them. It is not saved: JumpWay turns it off when it quits.",
	'help.modes':
		"Proxy modes: send this machine's own traffic through this rule, as the tray's menu does. A pressed mode runs through this rule: press it on another rule to move it there, or press it again to turn it off. Only one of TUN and TPROXY runs at a time. A change here shows in the tray, and the other way round.",
	'help.endpoints':
		'Endpoints: the distinct proxy URLs on this host, as scheme://host:port, across all rules and hops.',
	'help.path':
		'Path: the route this connection took, from this machine through each proxy URL to the target. \u201creused\u201d marks a hop reached over an existing transport.'
};
