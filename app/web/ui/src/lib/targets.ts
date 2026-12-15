import { sumStats } from './hosts';
import { fuzzyMatch } from './search';
import {
	list,
	type Network,
	type Nullable,
	type ObservedTarget,
	type RuleStats,
	type Stats
} from './types';

// One rule and exit (proxy URL, or empty for direct) a target address was reached through.
export interface TargetUse {
	rule: string;
	via: string;
}

// What scans of the system's sockets saw of local processes connecting to a target without JumpWay.
export interface ObservedUse {
	processes: string[];
	// Distinct sockets seen, and those open in the latest scan.
	connections: number;
	open: number;
	lastSeen: string;
}

export interface TargetEndpoint {
	// network + '\n' + address: one entry per transport of an address.
	key: string;
	network?: Network;
	address: string;
	uses: TargetUse[];
	stats: Stats;
	observed?: ObservedUse;
}

export interface TargetHostAggregate {
	host: string;
	rules: string[];
	stats: Stats;
	endpoints: TargetEndpoint[];
	// The observed uses of the host's endpoints, summed.
	observed?: ObservedUse;
}

// '' lists every host; 'rules' those a rule connected to; 'direct' those reached without JumpWay.
export type TargetFilter = '' | 'rules' | 'direct';

export const TARGET_FILTERS: readonly TargetFilter[] = ['', 'rules', 'direct'];

// The host of a target address: "host:port", "[v6]:port", or a bare host.
export function targetHostname(address: string): string {
	const bracketed = /^\[([^\]]*)\](?::\d*)?$/.exec(address);
	if (bracketed) return bracketed[1] || address;
	const colon = address.lastIndexOf(':');
	// A bare IPv6 address has more than one colon and no port.
	if (colon > 0 && address.indexOf(':') === colon) return address.slice(0, colon);
	return address;
}

interface EndpointBucket {
	key: string;
	network?: Network;
	address: string;
	uses: TargetUse[];
	samples: Partial<Stats>[];
	observed?: ObservedUse;
}

interface HostBucket {
	host: string;
	rules: Set<string>;
	endpoints: Map<string, EndpointBucket>;
}

// Sums observed uses: their processes merged and sorted, the newest last seen.
function mergeObserved(uses: readonly ObservedUse[]): ObservedUse | undefined {
	if (uses.length === 0) return undefined;
	const processes = new Set<string>();
	let connections = 0;
	let open = 0;
	let lastSeen = '';
	for (const use of uses) {
		for (const name of use.processes) processes.add(name);
		connections += use.connections;
		open += use.open;
		if (!lastSeen || Date.parse(use.lastSeen) > Date.parse(lastSeen)) lastSeen = use.lastSeen;
	}
	return { processes: Array.from(processes).sort(), connections, open, lastSeen };
}

// Groups every rule's targets, and the targets observed reached without JumpWay, by host: the name a
// DNS reply answered with, else the address's host.
export function aggregateTargetHosts(
	rules: Nullable<RuleStats[]>,
	observed: Nullable<ObservedTarget[]> = null
): TargetHostAggregate[] {
	const hosts = new Map<string, HostBucket>();
	const bucket = (hostname: string, network: Network | undefined, address: string) => {
		let host = hosts.get(hostname);
		if (!host) {
			host = { host: hostname, rules: new Set(), endpoints: new Map() };
			hosts.set(hostname, host);
		}
		const key = (network ?? '') + '\n' + address;
		let endpoint = host.endpoints.get(key);
		if (!endpoint) {
			endpoint = { key, network, address, uses: [], samples: [] };
			host.endpoints.set(key, endpoint);
		}
		return { host, endpoint };
	};
	for (const rule of list(rules)) {
		for (const target of list(rule.targets)) {
			const { host, endpoint } = bucket(
				target.host || targetHostname(target.address),
				target.network,
				target.address
			);
			host.rules.add(rule.name);
			endpoint.samples.push(target.stats || {});
			const via = target.via || '';
			if (!endpoint.uses.some((use) => use.rule === rule.name && use.via === via)) {
				endpoint.uses.push({ rule: rule.name, via });
			}
		}
	}
	for (const target of list(observed)) {
		const { endpoint } = bucket(
			target.host || targetHostname(target.address),
			target.network,
			target.address
		);
		endpoint.observed = mergeObserved([
			...(endpoint.observed ? [endpoint.observed] : []),
			{
				processes: list(target.processes),
				connections: target.connections,
				open: target.open,
				lastSeen: target.last_seen
			}
		]);
	}
	const totalBytes = (value: { stats: Stats }) => value.stats.up + value.stats.down;
	return Array.from(hosts.values(), (host) => {
		const buckets = Array.from(host.endpoints.values());
		const observedUses = buckets.flatMap((endpoint) =>
			endpoint.observed ? [endpoint.observed] : []
		);
		const lastSeen = (endpoint: TargetEndpoint) =>
			Date.parse(endpoint.observed?.lastSeen ?? '') || 0;
		return {
			host: host.host,
			rules: Array.from(host.rules),
			stats: sumStats(buckets.flatMap((endpoint) => endpoint.samples)),
			endpoints: buckets
				.map((endpoint): TargetEndpoint => ({
					key: endpoint.key,
					network: endpoint.network,
					address: endpoint.address,
					uses: endpoint.uses,
					stats: sumStats(endpoint.samples),
					...(endpoint.observed ? { observed: endpoint.observed } : {})
				}))
				.sort(
					(left, right) => totalBytes(right) - totalBytes(left) || lastSeen(right) - lastSeen(left)
				),
			...(observedUses.length ? { observed: mergeObserved(observedUses) } : {})
		};
	}).sort(
		(left, right) => totalBytes(right) - totalBytes(left) || left.host.localeCompare(right.host)
	);
}

export function filterTargetHosts(
	hosts: readonly TargetHostAggregate[],
	query: string,
	language: string,
	filter: TargetFilter = ''
): TargetHostAggregate[] {
	return hosts.filter(
		(host) =>
			(filter === '' ||
				(filter === 'rules' && host.rules.length > 0) ||
				(filter === 'direct' && host.observed !== undefined)) &&
			fuzzyMatch(
				query,
				[
					host.host,
					...host.endpoints.map((endpoint) => endpoint.address),
					...host.rules,
					...(host.observed?.processes ?? [])
				],
				language
			)
	);
}
