import { displayClient, displayURL, text } from './format';
import { i18n, t } from './i18n.svelte';
import { fuzzyMatch, type ListSort, type SortDirection } from './search';
import { TRAFFIC_SORT_KEYS, trafficSortLabel } from './traffic';
import {
	list,
	type Connection,
	type Network,
	type Nullable,
	type PathHop,
	type RuleStats,
	type Stats
} from './types';

export type RuleConnection = Connection & { rule: string };

export type ConnectionSortKey = 'rule' | 'client' | 'target' | 'started' | keyof Stats;
export type { SortDirection };

export type ConnectionSort = ListSort<ConnectionSortKey>;

export const DEFAULT_CONNECTION_SORT: ConnectionSort = { key: 'started', direction: 'descending' };

// Rows revealed per step of the connections list (a rendering batch, not a cap on the data).
export const CONNECTION_PAGE_SIZE = 200;

export function currentConnections(rules: Nullable<RuleStats[]>): RuleConnection[] {
	return list(rules).flatMap((rule) =>
		list(rule.connections).map((connection) => ({ ...connection, rule: rule.name }))
	);
}

export function clientLabel(connection: Pick<Connection, 'client' | 'process'>): string {
	return connection.process?.name || displayClient(connection.client);
}

// The connections of rule (any when empty) over network (any when empty) that the query matches;
// the query also matches the transport, so "udp" finds the UDP sessions.
export function filterConnections(
	connections: readonly RuleConnection[],
	rule: string,
	query: string,
	network: Network | '' = ''
): RuleConnection[] {
	const language = i18n.language;
	return connections.filter(
		(connection) =>
			(!rule || connection.rule === rule) &&
			(!network || connection.network === network) &&
			fuzzyMatch(
				query,
				[
					connection.target,
					connection.network,
					connection.host,
					connection.client,
					connection.rule,
					connection.process?.name
				],
				language
			)
	);
}

// How many of the items run over TCP and over UDP.
export function networkCounts(items: readonly { network?: Network }[]): Record<Network, number> {
	const counts = { tcp: 0, udp: 0 };
	for (const item of items)
		if (item.network === 'tcp' || item.network === 'udp') counts[item.network]++;
	return counts;
}

const STRING_KEYS = new Set<ConnectionSortKey>(['rule', 'client', 'target']);
const TIME_KEYS = new Set<ConnectionSortKey>(['started', 'last_up', 'last_down']);

export function sortConnections(
	connections: readonly RuleConnection[],
	sort: ConnectionSort = DEFAULT_CONNECTION_SORT
): RuleConnection[] {
	const language = i18n.language;
	const direction = sort.direction === 'ascending' ? 1 : -1;
	const value = (connection: RuleConnection): unknown =>
		sort.key === 'client'
			? clientLabel(connection)
			: sort.key in connection
				? connection[sort.key as keyof RuleConnection]
				: connection.stats?.[sort.key as keyof Stats];
	return connections.slice().sort((left, right) => {
		const comparison = STRING_KEYS.has(sort.key)
			? text(value(left)).localeCompare(text(value(right)), language, { numeric: true })
			: TIME_KEYS.has(sort.key)
				? (Date.parse(text(value(left))) || 0) - (Date.parse(text(value(right))) || 0)
				: (Number(value(left)) || 0) - (Number(value(right)) || 0);
		return comparison * direction || left.id - right.id;
	});
}

// The sort options in menu order: the identity keys, then the traffic counters.
export const CONNECTION_SORT_KEYS: readonly ConnectionSortKey[] = [
	'started',
	'target',
	'client',
	'rule',
	...TRAFFIC_SORT_KEYS
];

export function connectionSortLabel(key: ConnectionSortKey): string {
	switch (key) {
		case 'started':
			return t('duration');
		case 'target':
			return t('target');
		case 'client':
			return t('client');
		case 'rule':
			return t('ruleLabel');
	}
	return trafficSortLabel(key);
}

export function formatConnectionPath(connection: {
	path: Nullable<PathHop[]>;
	target?: string;
}): string {
	const path = list(connection.path);
	if (!path.length) return t('direct');
	const hops = path
		.slice()
		.reverse()
		.map((hop) => {
			const label = hop.url ? displayURL(hop.url) : t('hop', { number: hop.index + 1 });
			return label + (hop.dialed === false ? ' (' + t('reused') + ')' : '');
		});
	return [t('chainLocal'), ...hops, connection.target || t('chainTarget')].join(' \u2192 ');
}
