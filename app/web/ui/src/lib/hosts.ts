import { displayURL, text } from './format';
import { t } from './i18n.svelte';
import { fuzzyMatch, type ListSort } from './search';
import { list } from './list';
import type { Nullable, RuleStats, Stats } from './types';

const SUMMED = [
	'up',
	'down',
	'rate_up',
	'rate_down',
	'active',
	'total',
	'dials',
	'dial_failures',
	'peak_rate_up',
	'peak_rate_down'
] as const;

// avg latency is weighted by successful dials. last latency is that of the newest part with a
// successful dial: a failed dial makes a part active without measuring it.
export function sumStats(entries: readonly Partial<Stats>[]): Stats {
	const stats: Stats = {
		up: 0,
		down: 0,
		rate_up: 0,
		rate_down: 0,
		active: 0,
		total: 0,
		dials: 0,
		dial_failures: 0,
		latency_ms: 0,
		avg_latency_ms: 0,
		peak_rate_up: 0,
		peak_rate_down: 0
	};
	let weightedLatency = 0;
	let latestActive = -Infinity;
	let latestMeasured = -Infinity;
	for (const entry of entries) {
		for (const key of SUMMED) stats[key] += Number(entry[key]) || 0;
		for (const key of ['last_up', 'last_down'] as const) {
			const value = entry[key];
			const current = stats[key];
			if (
				Number.isFinite(Date.parse(text(value))) &&
				(!current || Date.parse(text(value)) > Date.parse(current))
			) {
				stats[key] = value;
			}
		}
		weightedLatency +=
			Math.max(0, (entry.dials || 0) - (entry.dial_failures || 0)) * (entry.avg_latency_ms || 0);
		const timestamp = Date.parse(text(entry.last_active));
		if (timestamp > latestActive) {
			latestActive = timestamp;
			stats.last_active = entry.last_active;
		}
		if ((entry.dials || 0) > (entry.dial_failures || 0) && timestamp > latestMeasured) {
			latestMeasured = timestamp;
			stats.latency_ms = entry.latency_ms || 0;
		}
	}
	const successes = stats.dials - stats.dial_failures;
	stats.avg_latency_ms = successes > 0 ? weightedLatency / successes : 0;
	return stats;
}

export interface EndpointUse {
	rule: string;
	way: 'listen' | 'forward';
	index: number;
}

export interface HostEndpoint {
	endpoint: string;
	urls: string[];
	uses: EndpointUse[];
	stats: Stats;
}

export interface HostAggregate {
	host: string;
	rules: string[];
	stats: Stats;
	endpoints: HostEndpoint[];
}

// Endpoints grouped by host, as the hosts and targets pages list them.
export interface HostGroup<B> {
	host: string;
	rules: Set<string>;
	endpoints: Map<string, B>;
}

// The bucket of endpoint `key` in the group of `host`, each made on first use.
export function bucketOf<B>(
	groups: Map<string, HostGroup<B>>,
	host: string,
	key: string,
	create: () => B
): { group: HostGroup<B>; bucket: B } {
	let group = groups.get(host);
	if (!group) {
		group = { host, rules: new Set(), endpoints: new Map() };
		groups.set(host, group);
	}
	let bucket = group.endpoints.get(key);
	if (!bucket) {
		bucket = create();
		group.endpoints.set(key, bucket);
	}
	return { group, bucket };
}

const trafficOf = (stats: Stats) => stats.up + stats.down;

// Most traffic, both ways, first: the order of a host's endpoints.
export const byTraffic = (left: { stats: Stats }, right: { stats: Stats }): number =>
	trafficOf(right.stats) - trafficOf(left.stats);

// The order of hosts: most traffic first, then by name.
export const byTrafficThenHost = (
	left: { host: string; stats: Stats },
	right: { host: string; stats: Stats }
): number => byTraffic(left, right) || left.host.localeCompare(right.host);

interface EndpointBucket {
	endpoint: string;
	urls: Set<string>;
	uses: EndpointUse[];
	samples: Partial<Stats>[];
}

export function aggregateHosts(rules: Nullable<RuleStats[]>): HostAggregate[] {
	const groups = new Map<string, HostGroup<EndpointBucket>>();
	for (const rule of list(rules)) {
		for (const way of ['listen', 'forward'] as const) {
			for (const hop of list(rule[way])) {
				// The URLs of a hop that read the same once their passwords are hidden share one counter,
				// which the server lists in each of their slots: it is counted once.
				const counted = new Set<string>();
				for (const entry of list(hop.urls)) {
					if (counted.has(entry.url)) continue;
					counted.add(entry.url);
					let hostname = entry.url;
					try {
						hostname = new URL(entry.url).hostname || entry.url;
					} catch {
						// cmd:/nc: hops are not URLs; the raw string is the host key.
					}
					const label = displayURL(entry.url);
					const { group, bucket: endpoint } = bucketOf(
						groups,
						hostname,
						label,
						(): EndpointBucket => ({
							endpoint: label,
							urls: new Set(),
							uses: [],
							samples: []
						})
					);
					group.rules.add(rule.name);
					endpoint.urls.add(entry.url);
					endpoint.samples.push(entry.stats || {});
					if (
						!endpoint.uses.some(
							(use) => use.rule === rule.name && use.way === way && use.index === hop.index
						)
					) {
						endpoint.uses.push({ rule: rule.name, way, index: hop.index });
					}
				}
			}
		}
	}
	return Array.from(groups.values(), (group) => {
		const buckets = Array.from(group.endpoints.values());
		return {
			host: group.host,
			rules: Array.from(group.rules),
			stats: sumStats(buckets.flatMap((endpoint) => endpoint.samples)),
			endpoints: buckets
				.map((endpoint) => ({
					endpoint: endpoint.endpoint,
					urls: Array.from(endpoint.urls),
					uses: endpoint.uses,
					stats: sumStats(endpoint.samples)
				}))
				.sort(byTraffic)
		};
	}).sort(byTrafficThenHost);
}

export type HostSortKey = 'traffic' | 'host' | 'rate' | 'active' | 'dial_failures' | 'latency';
export type HostSort = ListSort<HostSortKey>;

// Descending traffic is the order aggregateHosts already yields.
export const DEFAULT_HOST_SORT: HostSort = { key: 'traffic', direction: 'descending' };

export const HOST_SORT_KEYS: readonly HostSortKey[] = [
	'traffic',
	'host',
	'rate',
	'active',
	'dial_failures',
	'latency'
];

export function hostSortLabel(key: HostSortKey): string {
	switch (key) {
		case 'traffic':
			return t('traffic');
		case 'host':
			return t('host');
		case 'rate':
			return t('currentRate');
		case 'active':
			return t('connections');
		case 'dial_failures':
			return t('dialFailures');
		case 'latency':
			return t('latency');
	}
}

// A host matches by its name, its endpoints or the rules that use it, which its row shows; as a
// target host does.
export function filterHosts(
	hosts: readonly HostAggregate[],
	query: string,
	language: string
): HostAggregate[] {
	return hosts.filter((host) =>
		fuzzyMatch(
			query,
			[host.host, ...host.endpoints.map((endpoint) => endpoint.endpoint), ...host.rules],
			language
		)
	);
}

// What sorting reads of a host; target hosts sort the same way.
interface Sortable {
	host: string;
	stats: Stats;
}

const hostValue = (host: Sortable, key: Exclude<HostSortKey, 'host'>): number => {
	switch (key) {
		case 'traffic':
			return trafficOf(host.stats);
		case 'rate':
			return host.stats.rate_up + host.stats.rate_down;
		case 'active':
			return host.stats.active;
		case 'dial_failures':
			return host.stats.dial_failures;
		case 'latency':
			return host.stats.avg_latency_ms;
	}
};

// Ties keep the aggregate order (traffic, then host name) in either direction.
export function sortHosts<T extends Sortable>(
	hosts: readonly T[],
	sort: HostSort,
	language: string
): T[] {
	const direction = sort.direction === 'ascending' ? 1 : -1;
	const key = sort.key;
	const compare =
		key === 'host'
			? (left: T, right: T) => left.host.localeCompare(right.host, language, { numeric: true })
			: (left: T, right: T) => hostValue(left, key) - hostValue(right, key);
	// A host with no successful dial shows no latency, so it sorts last either way.
	const unmeasured = (host: T) => host.stats.dials <= host.stats.dial_failures;
	return hosts
		.slice()
		.sort((left, right) =>
			key === 'latency' && unmeasured(left) !== unmeasured(right)
				? Number(unmeasured(left)) - Number(unmeasured(right))
				: compare(left, right) * direction
		);
}
