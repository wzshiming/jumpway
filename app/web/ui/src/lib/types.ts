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

// How UDP is carried through a rule's way, for every rule: once mode is set, the SOCKS5 listeners'
// associations. Every field is optional and absent when unset; an absent field keeps the built-in behaviour.
export interface UDP {
	mode?: 'proxy' | 'direct' | 'block';
	nat?: 'full-cone' | 'symmetric';
	// Whole seconds; absent or 0 means 60.
	idle?: number;
}

// What the absent fields of the global options stand for on the machine JumpWay runs on; a field
// whose absence means something no value says, as udp.mode or udp.nat, is absent here as well.
export interface Defaults {
	udp: UDP;
}

// port 0 or absent means proxy mode: clients pick their own target; virtual is always a forward.
export interface Forward {
	host?: string;
	port?: number;
	virtual?: string;
	way?: Nullable<WayNode[]>;
}

export interface Rule {
	name: string;
	disabled?: boolean;
	listen: Listen;
	forward: Forward;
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
}

export interface Status {
	address: string;
	running: boolean;
	error?: string;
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
	via: string;
	path: Nullable<PathHop[]>;
	started: string;
	stats: Stats;
}

export interface RuleStats {
	name: string;
	stats: Stats;
	listen: Nullable<Hop[]>;
	forward: Nullable<Hop[]>;
	targets: Nullable<Target[]>;
	connections: Nullable<Connection[]>;
	targets_evicted: number;
}

export interface Snapshot {
	since: string;
	rules: Nullable<RuleStats[]>;
}

export const list = <T>(value: Nullable<T[]>): T[] => (Array.isArray(value) ? value : []);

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
	// The proxy rule whose forward way downloads the databases; unset downloads them directly.
	download_rule?: string;
}
