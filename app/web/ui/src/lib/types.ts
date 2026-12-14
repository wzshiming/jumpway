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

// How the TUN and TPROXY entries serve the DNS queries they capture, for every rule.
// Every field is optional and absent when unset; all but mode apply to tcp mode only.
export interface DNS {
	mode?: 'tcp' | 'udp';
	server?: string;
	// Whole seconds; absent or 0 means 10.
	idle?: number;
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
	// 1280 to 65535; absent or 0 means 1500.
	mtu?: number;
	// IPs and CIDRs routed into the TUN; absent means every destination.
	routes?: Nullable<string[]>;
	// IPs and CIDRs of routes left to the existing routes; absent means the blocks no route reaches.
	exclude?: Nullable<string[]>;
	// IPs and CIDRs routed into the TUN though exclude or no_proxy holds them; absent means NAT64.
	include?: Nullable<string[]>;
	// Linux: take the routes even where a narrower route of the main table would keep them.
	strict_routes?: boolean;
}

// The packet filter capture the TPROXY entry installs; every field is optional and absent when unset.
export interface TPROXY {
	backend?: 'pf' | 'iptables' | 'nftables' | 'windivert';
	// Rules in the order they apply, as [NAME=][pass:|capture:|reject:][tcp|udp|PROTOCOL][->DESTS][<-SOURCES]; absent means the defaults.
	rules?: Nullable<string[]>;
	// Named sets of IPs and CIDRs the rules match by name.
	sets?: Nullable<Record<string, Nullable<string[]>>>;
}

// What the absent fields of the global options stand for on the machine JumpWay runs on; a field
// whose absence means something no value says, as udp.mode or udp.nat, is absent here as well.
export interface Defaults {
	udp: UDP;
	dns: DNS;
	ip: IP;
	tun: TUN;
	tproxy: TPROXY;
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
	// The tun interface name while it runs.
	tun?: string;
	// The packet filter backend while the TPROXY entry runs through the rule.
	tproxy?: string;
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
	network?: Network;
	client?: string;
	process?: Process;
	target: string;
	host?: string;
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
