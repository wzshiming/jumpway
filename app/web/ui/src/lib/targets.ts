import { sumStats } from './hosts';
import { fuzzyMatch } from './search';
import { list, type Network, type Nullable, type RuleStats, type Stats } from './types';

// One rule and exit (proxy URL, or empty for direct) a target address was reached through.
export interface TargetUse {
	rule: string;
	via: string;
}

export interface TargetEndpoint {
	// network + '\n' + address: one entry per transport of an address.
	key: string;
	network?: Network;
	address: string;
	uses: TargetUse[];
	stats: Stats;
}

export interface TargetHostAggregate {
	host: string;
	rules: string[];
	stats: Stats;
	endpoints: TargetEndpoint[];
}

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
}

// Groups every rule's targets by host: the name a DNS reply answered with, else the address's host.
export function aggregateTargetHosts(rules: Nullable<RuleStats[]>): TargetHostAggregate[] {
	const hosts = new Map<
		string,
		{ host: string; rules: Set<string>; endpoints: Map<string, EndpointBucket> }
	>();
	for (const rule of list(rules)) {
		for (const target of list(rule.targets)) {
			const hostname = target.host || targetHostname(target.address);
			let host = hosts.get(hostname);
			if (!host) {
				host = { host: hostname, rules: new Set(), endpoints: new Map() };
				hosts.set(hostname, host);
			}
			const key = (target.network ?? '') + '\n' + target.address;
			let endpoint = host.endpoints.get(key);
			if (!endpoint) {
				endpoint = {
					key,
					network: target.network,
					address: target.address,
					uses: [],
					samples: []
				};
				host.endpoints.set(key, endpoint);
			}
			host.rules.add(rule.name);
			endpoint.samples.push(target.stats || {});
			const via = target.via || '';
			if (!endpoint.uses.some((use) => use.rule === rule.name && use.via === via)) {
				endpoint.uses.push({ rule: rule.name, via });
			}
		}
	}
	const totalBytes = (value: { stats: Stats }) => value.stats.up + value.stats.down;
	return Array.from(hosts.values(), (host) => {
		const buckets = Array.from(host.endpoints.values());
		return {
			host: host.host,
			rules: Array.from(host.rules),
			stats: sumStats(buckets.flatMap((endpoint) => endpoint.samples)),
			endpoints: buckets
				.map((endpoint) => ({
					key: endpoint.key,
					network: endpoint.network,
					address: endpoint.address,
					uses: endpoint.uses,
					stats: sumStats(endpoint.samples)
				}))
				.sort((left, right) => totalBytes(right) - totalBytes(left))
		};
	}).sort(
		(left, right) => totalBytes(right) - totalBytes(left) || left.host.localeCompare(right.host)
	);
}

export function filterTargetHosts(
	hosts: readonly TargetHostAggregate[],
	query: string,
	language: string
): TargetHostAggregate[] {
	return hosts.filter((host) =>
		fuzzyMatch(
			query,
			[host.host, ...host.endpoints.map((endpoint) => endpoint.address), ...host.rules],
			language
		)
	);
}
