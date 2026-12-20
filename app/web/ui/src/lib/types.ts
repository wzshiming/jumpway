// Wire contract of /apis/configs and /apis/stats; Go nil slices arrive as null.

export type Nullable<T> = T | null | undefined;

// Server encodes one URL as a bare string and several as {lb}; "a|b" strings are accepted on input.
export type WayNode = string | string[] | { lb?: Nullable<string[]> };

export interface WayHop {
	lb: string[];
}

export interface Address {
	host: string;
	port: number;
}

// One scheme served on the entry; empty credentials inherit the shared Listen ones, cipher is ss only.
export interface Protocol {
	type: string;
	username?: string;
	password?: string;
	cipher?: string;
}

// virtual names an in-app channel instead of a socket; the server then reports host '' and port 0.
export interface Listen {
	host: string;
	port: number;
	virtual?: string;
	way?: Nullable<WayNode[]>;
	username?: string;
	password?: string;
	cipher?: string;
	protocols?: Nullable<Protocol[]>;
}

// How UDP is carried through a rule's way, for every rule: the UDP the TUN and TPROXY entries
// capture and, once mode is set, the SOCKS5 listeners' associations.
// Every field is optional and absent when unset; an absent field keeps the built-in behaviour.
export interface UDP {
	mode?: 'proxy' | 'direct' | 'block';
	nat?: 'full-cone' | 'symmetric';
	// Whole seconds; absent or 0 means 60.
	idle?: number;
}

// The DNS of JumpWay: a DNS each by name, one of which may be the default, which the TUN and TPROXY entries answer by
// when they name none. Every field is optional and absent when unset.
export interface DNS {
	groups?: DNSGroup[];
}

// The DNS that replaces that of the config, and the old name of each group renamed among its groups, by which the
// rules that name it follow it.
export type DNSChange = DNS & { renamed?: Record<string, string> };

// The hosts file of the system, as the system_hosts of a DNS answers by it: its domains with their addresses, in the
// order of the file, the first of them when there are many.
export interface SystemHosts {
	path: string;
	entries: Nullable<HostsEntry[]>;
	// How many domains the file maps, of which entries may hold fewer.
	total: number;
	// Why the file cannot be read; it then maps no domain.
	error?: string;
}

export interface HostsEntry {
	domain: string;
	addresses: Nullable<string[]>;
}

// The fake addresses the TUN and TPROXY entries answer the A and AAAA queries they capture with, one per domain,
// whose connections go through the way to the domain itself.
export interface FakeIP {
	enabled?: boolean;
	// The networks of the fake addresses, at most one per family; absent means the defaults.
	ranges?: Nullable<string[]>;
	// The domains answered by the servers, as the domains of the rules write them; absent means the defaults.
	filter?: Nullable<string[]>;
}

// The IP families JumpWay leaves out, for every rule: captured connections of a disabled family are
// refused at once and, with DNS over TCP, the answers lose its records. Never both set.
export interface IP {
	disable_ipv4?: boolean;
	disable_ipv6?: boolean;
}

// The device the TUN entry opens; every field is optional and absent when unset, keeping its default.
export interface TUN {
	name?: string;
	// Addresses with their prefix length, at most one per family.
	addresses?: Nullable<string[]>;
	// 1280 to 65535; absent or 0 means 9000.
	mtu?: number;
	// Rules in the order they apply, written as those of TPROXY; the TUN routes the destinations they may capture or
	// reject and decides the flows of the routes by them. Absent means the defaults.
	rules?: Nullable<string[]>;
	// Named sets of IPs and CIDRs the rules match by name.
	sets?: Nullable<Record<string, Nullable<string[]>>>;
	// Linux: take the routes even where a narrower route of the main table would keep them.
	strict_routes?: boolean;
	// What terminates the captured flows: gvisor, a gVisor netstack for all of them, or mixed, the system's TCP
	// with UDP and ICMP in gVisor; absent means gvisor.
	stack?: 'gvisor' | 'mixed';
	// The DNS of DNS.groups the TUN answers the queries it captures by; absent means the default one.
	dns?: string;
}

// The packet filter capture the TPROXY entry installs; every field is optional and absent when unset.
export interface TPROXY {
	backend?: 'pf' | 'iptables' | 'nftables' | 'windivert';
	// Rules in the order they apply, as [NAME=][pass:|capture:|reject:][tcp|udp|PROTOCOL][->DESTS][<-SOURCES]; absent means the defaults.
	rules?: Nullable<string[]>;
	// Named sets of IPs and CIDRs the rules match by name.
	sets?: Nullable<Record<string, Nullable<string[]>>>;
	// The DNS the TPROXY entry answers the queries it captures by, as TUN.dns.
	dns?: string;
}

// How a TUN of some settings splits its traffic: the routes its rules generate, which take traffic into
// the TUN by its destination alone, and the rules JumpWay still decides those flows by, in order.
export interface TUNExplanation {
	routes: string[];
	process: ProcessRules;
}

// The rules JumpWay matches flows by in its own process (netflow's rule), in order: the first that matches
// decides and a flow none matches passes; with the sets they name and their networks.
export interface ProcessRules {
	rules: ProcessRule[];
	sets: { name: string; networks: string[] }[];
}

export interface ProcessRule {
	rule: string;
	action: 'capture' | 'pass' | 'reject';
	name?: string;
	// Absent matches TCP and UDP.
	network?: 'tcp' | 'udp';
	protocol?: string;
	ports?: string[];
	// Networks, domains and sets after @; absent matches every destination.
	destinations?: string[];
	source_ports?: string[];
	sources?: string[];
	// The flow is read first, for its protocol or domain, before the rule decides.
	sniffs?: boolean;
}

// How a TPROXY capture of some settings splits its traffic between the packet filter and JumpWay, for
// both IP families together: what differs between them is told by the families of each socket and rule.
export interface TPROXYExplanation {
	backend: string;
	// The listener and the UDP sockets the packet filter redirects to; target is the one port of a
	// socket's datagrams. A socket has the same port in every family.
	sockets: { network: string; target?: number; port: number; families: string[] }[];
	// The rules the packet filter installs, in order; the traffic of JumpWay itself passes first.
	rules: TPROXYRule[];
	// The sets the rules name, with their networks by family.
	sets: { name: string; ipv4: string[]; ipv6: string[] }[];
	// The rules JumpWay decides the captured flows by: one entry when every family has the same.
	process: { families: string[]; rules: ProcessRules }[];
	// The commands the backend runs for each family; shared marks a part every family runs alike.
	families: TPROXYFamilyExplanation[];
}

export interface TPROXYRule {
	// The TPROXY rule it is installed for; one that sniffs is matched by addresses and ports alone.
	rule: ProcessRule;
	networks: ('tcp' | 'udp')[];
	// capture redirects to the socket of port.
	action: 'capture' | 'pass' | 'reject';
	port?: number;
	families: string[];
	// The destinations of a pass rule too narrow for the packet filter, which JumpWay lets through itself.
	narrow?: string[];
}

export interface TPROXYFamilyExplanation {
	family: string;
	// What the backend installs, in order: text, which command takes.
	system: { command: string; text: string; shared?: boolean }[];
}

// What the absent fields of the global options stand for on the machine JumpWay runs on; a field
// whose absence means something no value says, as udp.mode or udp.nat, is absent here as well.
export interface Defaults {
	udp: UDP;
	ip: IP;
	tun: TUN;
	tproxy: TPROXY;
	fake_ip: FakeIP;
}

// port 0 or absent means proxy mode: clients pick their own target; virtual is always a forward.
export interface Forward {
	host?: string;
	port?: number;
	virtual?: string;
	way?: Nullable<WayNode[]>;
	// Of a proxy rule: the routes that fork the way after its hops.
	routes?: Nullable<Route[]>;
	// The DNS of DNS.groups that resolves the domains the rule dials to the addresses dialled in their place; absent
	// dials them as they are, for the way to resolve. Never set with virtual.
	dns?: string;
}

// What a route matches: the values of each kind it names, every kind by one of its values, and
// beside them matches put together: none of not, every one of and, one of or at least.
export interface Match {
	not?: Match | Match[];
	and?: Match | Match[];
	or?: Match | Match[];
	[kind: string]: string | string[] | Match | Match[] | undefined;
}

// The names that put matches together where a match is written, which no kind takes.
export const MATCH_OPS = ['not', 'and', 'or'] as const;

// A branch of a fork of the forward way: the connections that match, every kind of match by one of its
// values, go on through way, the hops after those before the fork, and then by routes, which fork it
// again; without either they leave where the fork is. action ends the path instead: from this machine
// or with a refusal, and so does rule: on as the proxy rule of that name forwards its own connections.
export interface Route {
	match?: Nullable<Match>;
	way?: Nullable<WayNode[]>;
	routes?: Nullable<Route[]>;
	// direct or reject; a string, as the server may offer more.
	action?: string;
	rule?: string;
}

// The path a connection takes along the routes of a forward way: the index of the route it matches
// at each fork it comes to, with the connection as it was matched and what the routes asked of it.
export interface RouteTrace {
	path: Nullable<number[]>;
	network: string;
	// The protocol it was tried as, as though sniffing told it.
	protocol?: string;
	domain?: string;
	address?: string;
	port: number;
	// What the domain resolved to on the machine of the server, when a route asked.
	addresses?: Nullable<string[]>;
	locations?: Nullable<{ country?: string; asn?: number; private?: boolean }[]>;
	// The rules the path hands the connection to, one after another, each with the path it then
	// takes along the routes of that rule.
	rules?: Nullable<{ rule: string; path: Nullable<number[]> }[]>;
}

// A proxy server by name, or several, that the hops of the ways of the rules name among their URLs
// in place of a URL.
export interface ProxyNode {
	name: string;
	// Its proxy URLs and the names of other nodes, which balance the hop that names it.
	entries: Nullable<string[]>;
}

// Where nodes are loaded from beside those of the config: an OpenSSH client config, each Host of
// which is a node.
export interface SSHConfig {
	enabled?: boolean;
	// Empty means ~/.ssh/config.
	file?: string;
}

// The nodes as the server tells them.
export interface Nodes {
	nodes: Nullable<ProxyNode[]>;
	ssh_config: SSHConfig;
	// The file the SSH config is read from.
	ssh_path?: string;
	// The nodes of the SSH config that no node of the config takes the name of.
	ssh_nodes: Nullable<ProxyNode[]>;
	// Why the SSH config could not be read.
	ssh_error?: string;
	// The rules whose hops name each node, by node name.
	users: Nullable<Record<string, string[]>>;
}

// The nodes as they are written: with the nodes renamed, by their saved name, whose hops follow.
export interface NodesChange {
	nodes: ProxyNode[];
	ssh_config: SSHConfig;
	renamed?: Record<string, string>;
}

// A list the routes match by name: its manual entries and what each of its sources lists.
export interface List {
	// What the routes match it by.
	name: string;
	entries?: Nullable<string[]>;
	sources?: Nullable<ListSource[]>;
}

// A file or a URL of a list, exactly one of the two.
export interface ListSource {
	file?: string;
	url?: string;
	// Empty means the default format, auto: the one the content tells.
	format?: string;
	options?: Nullable<Record<string, string | string[]>>;
	// A Go duration; empty follows the update interval of the defaults, see DefaultSettings.
	update_interval?: string;
	// The proxy rule whose way downloads the URL; absent follows the download rule of the defaults, see
	// DefaultSettings.
	download_rule?: string;
	// Downloads the URL directly whatever the download rule of the defaults; never with download_rule.
	download_direct?: boolean;
}

// The lists in the config's order, each with its name.
export type Lists = List[];

// How a list runs: what it holds, and how the last read of each of its sources went.
export interface ListStatus {
	name: string;
	// Its manual entries and those read of its sources.
	entries: number;
	sources?: Nullable<SourceStatus[]>;
}

// How a source of a list, or a hosts file of a DNS, runs.
export interface SourceStatus {
	entries: number;
	// Entries well written but about what a connection is not matched by, as the rules hiding parts of a page.
	ignored?: number;
	// Entries that could not be read.
	skipped?: number;
	// The format it was read in, which the content told when it names none.
	format?: string;
	// Absent until its file was read or its URL downloaded.
	updated?: string;
	error?: string;
	loading?: boolean;
}

// A hosts file a DNS answers by: a file or a URL, exactly one of the two.
export interface HostsFile {
	file?: string;
	url?: string;
	// As those of a ListSource.
	update_interval?: string;
	download_rule?: string;
	download_direct?: boolean;
}

export interface RouteKind {
	name: string;
	// The only values the kind takes; absent for a kind whose values are typed.
	values?: Nullable<string[]>;
	sniffs?: boolean;
}

export interface ListFormat {
	name: string;
	options?: Nullable<string[]>;
}

// What the routes and the lists can be made of, as the server has them registered.
export interface Routing {
	kinds: Nullable<RouteKind[]>;
	actions: Nullable<string[]>;
	formats: Nullable<ListFormat[]>;
	default_format: string;
	default_update_interval: string;
	min_update_interval: string;
	cache_dir?: string;
}

// A DNS of its own, by name: a group of DNS servers, with the hosts that answer before them.
export interface DNSGroup {
	name: string;
	// The DNS the TUN and TPROXY entries answer by when they name none; one at most is.
	default?: boolean;
	// Asked in turn, the next when one fails: host:port or udp://host[:port] for DNS over UDP to an IP,
	// tcp://host[:port] for DNS over TCP, tls://host[:port][?sni=name] for DNS over TLS. None asks the server each
	// captured query was sent to, over TCP, which no rule can resolve by.
	servers?: Nullable<string[]>;
	// The proxy rule whose way carries the queries; absent means the way of the rule that resolves by the group.
	rule?: string;
	// The queries leave from this machine, through no way. Never set with rule.
	direct?: boolean;
	// Whole seconds; absent or 0 means 10.
	idle?: number;
	// Domains and their addresses, answered before the servers, written as those of DNS.hosts.
	hosts?: Nullable<Record<string, Nullable<string[]>>>;
	// Hosts files, of this machine or downloaded, answer too, after hosts.
	hosts_files?: Nullable<HostsFile[]>;
	// The hosts file of the system answers too, after hosts and hosts_files.
	system_hosts?: boolean;
}

export interface Rule {
	name: string;
	disabled?: boolean;
	listen: Listen;
	forward: Forward;
}

export interface CopyCommand {
	name: string;
	command: string;
}

// How the system proxy is set to a rule, and what Copy Proxy Command of the tray copies, see config.SystemProxy.
export interface SystemProxy {
	protocols?: Nullable<string[]>;
	bypass?: boolean;
	pac?: string;
	auto_detect?: boolean;
	exclusive?: boolean;
	copy_commands?: Nullable<CopyCommand[]>;
}

// The copy commands of Copy Proxy Command as the tray would copy them for a rule, see api.CopyCommands; rule is
// absent when there is no local HTTP proxy rule to expand them for.
export interface CopyCommands {
	rule?: string;
	address?: string;
	commands: Nullable<CopyCommand[]>;
}

export interface NoProxy {
	list: Nullable<string[]>;
	from_env: Nullable<string[]>;
	from_file: Nullable<string[]>;
}

export interface RawConfig {
	yaml: string;
}

export interface RuleStatus {
	name: string;
	address: string;
	target?: string;
	remote: boolean;
	running: boolean;
	attempt?: number;
	error?: string;
	// The tun interface name while it runs.
	tun?: string;
	// The packet filter backend while the TPROXY entry runs through the rule.
	tproxy?: string;
}

// A compatibility option, which lets the TUN and TPROXY entries coexist with another program such
// as a VPN, as GET /configs/compatibility lists it.
export interface CompatibilityOption {
	name: string;
	// Whether it is on in a config that does not name it.
	default: boolean;
	// Whether the config turns it on.
	enabled: boolean;
	// The rules it puts before those of the TUN and the TPROXY entries.
	tun_rules?: Nullable<string[]>;
	tproxy_rules?: Nullable<string[]>;
	// The sets of IPs and CIDRs it adds for the rules to name.
	sets?: Nullable<Record<string, string[]>>;
	// Whether it tells the UDP of VPN tunnels apart, for it to leave the capture.
	tunnel: boolean;
}

// The privileged service, which keeps the administrator authorization of the TUN and TPROXY entries.
export interface PrivilegedStatus {
	// This system has the service.
	supported: boolean;
	// JumpWay has administrator privileges itself, and needs no service.
	elevated: boolean;
	// The saved setting: JumpWay keeps the service installed.
	keep: boolean;
	installed: boolean;
	// The service starts helpers when asked: it answers, or, as it runs only while a helper does, it can be started.
	listening: boolean;
}

// The language the tray and the web UI show: the config's setting, or the system's when it sets none.
export interface StatusLanguage {
	// The language shown, en or zh.
	current: string;
	// What the config sets; absent follows the system.
	setting?: string;
	// The language of the system JumpWay runs on.
	system: string;
}

// Whether JumpWay launches at startup: whether the OS service that launches it, a login item on
// macOS and a system service on Linux and Windows, is installed.
export interface StatusStartup {
	// This system has a service manager to install the service with.
	supported: boolean;
	// The service is installed.
	enabled: boolean;
}

// Which entries of the transparent proxy run, see Capture.
export type CaptureMode = 'tun' | 'tproxy' | 'auto';

// The transparent proxy: the rule that carries it, absent while it is off, and which entries run;
// absent, tun. Each entry captures by its own rules, or the defaults of the mode.
export interface Capture {
	mode?: CaptureMode;
	rule?: string;
}

// The entry of the transparent proxy that takes a part of the traffic.
export type CaptureEntry = 'tun' | 'tproxy';

// A part of the traffic: the TCP and the UDP of each IP family, and the DNS queries of both.
export type CapturePart = 'tcp4' | 'tcp6' | 'udp4' | 'udp6' | 'dns';

// Which entry takes each part; an empty dns follows the entry of its network and family.
export interface CaptureAssign {
	tcp4: CaptureEntry;
	tcp6: CaptureEntry;
	udp4: CaptureEntry;
	udp6: CaptureEntry;
	dns?: CaptureEntry | '';
	// TPROXY runs beside a TUN that takes every part, for what never reaches the TUN.
	backstop?: boolean;
}

// A rule of an entry and the parts of the traffic it is the first to match.
export interface CaptureRuleRole {
	rule: string;
	// fake_ip, the name of a compatibility option, or absent.
	source?: string;
	decides?: { part: CapturePart; action: 'capture' | 'pass' | 'reject' }[];
}

// A share of the traffic and its definition, as GET /apis/configs/capture/share tells it.
export interface CaptureShare {
	// null for rules of one's own that no share writes out.
	assign: CaptureAssign | null;
	mode: CaptureMode;
	// The entries take the default rules of the mode.
	defaults: boolean;
	tun: CaptureRuleRole[];
	tproxy: CaptureRuleRole[];
}

// The proxy modes the tray offers, as PUT /apis/configs/modes/{mode} names them.
export type ModeName = 'system-proxy' | 'transparent-proxy';

export interface Mode {
	// JumpWay offers it here: the headless service leaves the system proxy alone, and the
	// transparent proxy is not on every platform.
	supported: boolean;
	// The rule it runs from; absent while off.
	rule?: string;
	// The rules it can run from, in the order of the config.
	rules: Nullable<string[]>;
}

export interface Modes {
	system_proxy: Mode;
	// Captures the traffic of the machine with the TUN, the TPROXY entry or both, as the capture
	// section's share of the traffic says.
	transparent_proxy: Mode;
}

export interface Status {
	address: string;
	running: boolean;
	error?: string;
	// The system JumpWay runs on, as Go names it: linux, darwin, windows and so on.
	os?: string;
	// Absent from a backend that does not share them with the tray.
	language?: StatusLanguage;
	startup?: StatusStartup;
	modes?: Modes;
	rules: Nullable<RuleStatus[]>;
}

export interface Stats {
	up: number;
	down: number;
	rate_up: number;
	rate_down: number;
	peak_rate_up: number;
	peak_rate_down: number;
	active: number;
	total: number;
	dials: number;
	dial_failures: number;
	latency_ms: number;
	avg_latency_ms: number;
	last_active?: string;
	last_up?: string;
	last_down?: string;
}

export interface URLStats {
	url: string;
	stats: Stats;
}

// Hop 0 is the exit/bind end; the last hop is dialed from this machine.
export interface Hop {
	index: number;
	parent_index: number;
	stats: Stats;
	urls: Nullable<URLStats[]>;
}

// The transport of a target or connection.
export type Network = 'tcp' | 'udp';

export interface Target {
	// Absent from a JumpWay that predates it.
	network?: Network;
	address: string;
	// The name a DNS reply through the TUN answered with the address's IP.
	host?: string;
	via: string;
	stats: Stats;
}

// dialed false: a cached transport was reused and url was inferred or unknown.
export interface PathHop {
	index: number;
	url: string;
	dialed: boolean;
}

export interface Process {
	pid: number;
	name: string;
}

export interface Connection {
	id: number;
	// Absent from a JumpWay that predates it.
	network?: Network;
	client?: string;
	process?: Process;
	target: string;
	host?: string;
	via: string;
	path: Nullable<PathHop[]>;
	// The routes of its rule's forward way it took, see RouteStats.path; absent where it does not fork.
	route?: string;
	started: string;
	stats: Stats;
}

// A rule's own totals: all that /apis/stats/summary answers of it.
export interface RuleSummary {
	name: string;
	stats: Stats;
}

export interface RuleStats extends RuleSummary {
	listen: Nullable<Hop[]>;
	forward: Nullable<Hop[]>;
	targets: Nullable<Target[]>;
	connections: Nullable<Connection[]>;
	targets_evicted: number;
	// Absent from a JumpWay that predates it.
	routes?: Nullable<RouteStats[]>;
}

// The statistics of the connections that took one route of a rule's forward way, wherever they went
// after it, or matched none of the routes of one fork.
export interface RouteStats {
	// What was taken at each fork on the way there, joined by dots: the index of a route, or * for
	// none of them. "2.0" is route 3.1, "2.*" none of the routes after the way of route 3, and "*" none
	// of the routes of the rule's own way.
	path: string;
	stats: Stats;
}

export interface Snapshot {
	since: string;
	rules: Nullable<RuleStats[]>;
}

// The rules' totals of a Snapshot, without their hops, targets and connections.
export interface Summary {
	since: string;
	rules: Nullable<RuleSummary[]>;
}

// GET /apis/processes: local processes with TCP or UDP sockets.
export type SocketRoute = 'proxied' | 'jumpway' | 'direct' | 'local' | 'listen' | 'self';

export interface SocketConnection {
	id: number;
	rule: string;
	target: string;
}

export interface ProcessSocket {
	proto: 'tcp' | 'udp';
	family: 4 | 6;
	state?: string;
	local: string;
	remote?: string;
	route: SocketRoute;
	connection?: SocketConnection;
}

export type ProcessCounts = Record<SocketRoute, number>;

export interface ProcessEntry {
	pid: number;
	name: string;
	exe?: string;
	user?: string;
	self?: boolean;
	counts: ProcessCounts;
	sockets: Nullable<ProcessSocket[]>;
}

export interface ProcessReport {
	processes: Nullable<ProcessEntry[]>;
	unattributed: number;
}

// GET /apis/processes/targets: peers local processes reached without JumpWay, as socket scans saw them.
export interface ObservedTarget {
	network: Network;
	address: string;
	// The name a DNS reply through the TUN or TPROXY answered with the address's IP.
	host?: string;
	processes: Nullable<string[]>;
	// Distinct sockets seen connected to the address.
	connections: number;
	// Sockets connected to it in the latest scan.
	open: number;
	first_seen: string;
	last_seen: string;
}

export interface ObservedReport {
	targets: Nullable<ObservedTarget[]>;
	evicted: number;
}

// POST /apis/geo: where public IP addresses are.
export type GeoStatus = 'found' | 'pending' | 'local' | 'failed' | 'disabled';

export type GeoScope =
	| 'public'
	| 'loopback'
	| 'private'
	| 'link-local'
	| 'shared'
	| 'multicast'
	| 'unspecified'
	| 'broadcast';

export interface GeoLocation {
	status: GeoStatus;
	country?: string;
	asn?: number;
	org?: string;
	scope?: GeoScope;
	// The address described; for a domain name, the one it resolved to on the jumpway machine.
	ip?: string;
	// Every address a domain name resolved to; absent for IP addresses.
	resolved?: string[];
	// The domain names of an IP address: those seen resolving to it on the jumpway machine, latest
	// first, then its reverse DNS names.
	names?: string[];
	// Reverse DNS has not answered yet; ask again shortly.
	names_pending?: boolean;
	// Why the databases could not be read, for status "failed".
	error?: string;
}

// GET /apis/geo/status: how far the databases are.
export interface GeoDatabaseStatus {
	state: 'disabled' | 'idle' | 'loading' | 'ready' | 'failed';
	error?: string;
}

export interface GeoResult {
	locations: Nullable<Record<string, GeoLocation>>;
}

// GET /apis/geo/sources: the databases IP location can use.
export interface GeoSources {
	country: Nullable<string[]>;
	asn: Nullable<string[]>;
	default_country: string;
	default_asn: string;
	min_update_interval: string;
	cache_dir?: string;
}

// GET/PUT /apis/configs/ip-location; empty fields take the defaults.
export interface IPLocation {
	disabled?: boolean;
	country_source?: string;
	asn_source?: string;
	update_interval?: string;
	// Unset means true, as for resolve_proxy_hosts.
	resolve_domains?: boolean;
	resolve_proxy_hosts?: boolean;
	// The proxy rule whose forward way downloads the databases; unset follows the download rule of the defaults, see
	// DefaultSettings.
	download_rule?: string;
	// Downloads the databases directly whatever the download rule of the defaults; never with download_rule.
	download_direct?: boolean;
}

// GET/PUT /apis/configs/default-settings: what the items of the config that leave a field empty take for it. A field
// left empty here is absent, and leaves each item its own default.
export interface DefaultSettings {
	// The proxy rule whose forward way, with its routes, downloads the IP location databases, the URLs of the lists
	// and the hosts files of the DNS that name no rule of their own and are not downloaded directly; absent downloads
	// them directly.
	download_rule?: string;
	// How often the URLs of the lists and the hosts files of the DNS that set no update_interval are downloaded
	// again, as a Go duration of an hour at least; absent means Routing.default_update_interval, a day. The IP
	// location databases keep to their own.
	update_interval?: string;
}

// The way a probe of the diagnostics goes out: through the forward way of a proxy rule, with its routes and DNS, as
// its clients' connections do; through a node alone; or, with neither, directly from this machine.
export interface ProbeVia {
	rule?: string;
	node?: string;
	// As the traffic of another process of this machine goes, not as JumpWay's own, which no capture takes.
	process?: boolean;
}

// GET /apis/diagnostics/vias: the proxy rules, enabled or not, and the nodes a probe can go through.
export interface ProbeVias {
	rules: string[] | null;
	nodes: string[] | null;
}

// POST /apis/diagnostics/latency: how long one request took through a way, in milliseconds from its start; a phase
// that did not come is absent.
export interface Latency {
	via: ProbeVia;
	url: string;
	// When the connection to the host was open through every hop of the way.
	connect?: number;
	// How long the TLS handshake took, for https.
	tls?: number;
	first_byte?: number;
	total: number;
	status?: number;
	error?: string;
}

// POST /apis/diagnostics/ip: the address the sites see the requests through a way come from.
export interface ExitIP {
	via: ProbeVia;
	ip?: string;
	// Where Cloudflare places it, ISO 3166-1 alpha-2.
	country?: string;
	// The Cloudflare data center that answered, by its airport code.
	colo?: string;
	source?: string;
	error?: string;
}

// A DNS server seen resolving a name, by its address and where and whose it is.
export interface DNSServer {
	ip: string;
	geo?: string;
}

// POST /apis/diagnostics/dns: the DNS servers seen resolving names asked for through a way.
export interface DNSLeak {
	via: ProbeVia;
	servers: DNSServer[] | null;
	// The client network EDNS Client Subnet told the servers, when one did.
	client_subnet?: DNSServer;
	error?: string;
}

// POST /apis/diagnostics/bandwidth: what a download or an upload through a way moved and how fast, timed from its
// first byte; limited tells that its time ran out first.
export interface Bandwidth {
	via: ProbeVia;
	direction: 'download' | 'upload';
	// What was downloaded, or uploaded to.
	url?: string;
	bytes: number;
	seconds: number;
	mbps: number;
	limited?: boolean;
	error?: string;
}

// The address one service saw a request through a way come from; region tells where the service is ('global' or the
// code of a country or area), as the routes of a rule commonly send the services of some regions another way.
export interface SourceExit {
	source: string;
	region?: string;
	ip?: string;
	country?: string;
	location?: string;
	// The network of the address, its ISP or its AS.
	org?: string;
	error?: string;
}

// POST /apis/diagnostics/exits: the addresses several services saw the requests through a way come from.
export interface Exits {
	via: ProbeVia;
	sources: SourceExit[] | null;
	error?: string;
}

// POST /apis/diagnostics/ipv6: the IPv6 address the requests through a way come from, when it reaches IPv6.
export interface IPv6Exit {
	via: ProbeVia;
	ip?: string;
	error?: string;
}

// The address a STUN server saw the datagrams through a way come from.
export interface STUNMapping {
	server: string;
	mapped?: string;
	rtt?: number;
	error?: string;
}

// POST /apis/diagnostics/udp: whether UDP passes through a way, and how the way maps it: cone when every server saw
// the same address, symmetric when not; absent when fewer than two answered.
export interface UDPTest {
	via: ProbeVia;
	mappings: STUNMapping[] | null;
	nat?: 'cone' | 'symmetric';
	error?: string;
}
