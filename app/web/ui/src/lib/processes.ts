import { t, type MessageKey } from './i18n.svelte';
import { fuzzyMatch, type ListSort } from './search';
import { list, type ProcessEntry, type ProcessSocket, type SocketRoute } from './types';

// In the order a process's sockets are listed.
export const SOCKET_ROUTES: readonly SocketRoute[] = [
	'proxied',
	'jumpway',
	'direct',
	'local',
	'listen',
	'self'
];

export const ROUTE_LABELS: Record<SocketRoute, MessageKey> = {
	proxied: 'socketRoute.proxied',
	jumpway: 'socketRoute.jumpway',
	direct: 'socketRoute.direct',
	local: 'socketRoute.local',
	listen: 'socketRoute.listen',
	self: 'socketRoute.self'
};

export const ROUTE_HELP: Record<SocketRoute, MessageKey> = {
	proxied: 'help.socketRoute.proxied',
	jumpway: 'help.socketRoute.jumpway',
	direct: 'help.socketRoute.direct',
	local: 'help.socketRoute.local',
	listen: 'help.socketRoute.listen',
	self: 'help.socketRoute.self'
};

// Text and background per route: going through JumpWay reads as healthy, bypassing it as a warning.
export const ROUTE_CLASSES: Record<SocketRoute, string> = {
	proxied: 'bg-running-soft text-running',
	jumpway: 'bg-running-soft text-running',
	direct: 'bg-warning-soft text-warning',
	local: 'bg-surface-2 text-fg-muted',
	listen: 'bg-surface-2 text-fg-muted',
	self: 'bg-surface-2 text-fg-subtle'
};

// '' lists every process; a route lists those with at least one socket on it.
export type ProcessFilter = '' | SocketRoute;

export const PROCESS_FILTERS: readonly ProcessFilter[] = ['', 'direct', 'proxied', 'listen'];

const FILTER_LABELS: Partial<Record<ProcessFilter, MessageKey>> = {
	'': 'allProcesses',
	direct: 'processesDirect',
	proxied: 'processesProxied',
	listen: 'processesListening'
};

export function processFilterLabel(filter: ProcessFilter): string {
	const key = FILTER_LABELS[filter];
	return key ? t(key) : t(ROUTE_LABELS[filter as SocketRoute]);
}

export type ProcessSortKey = 'name' | 'pid' | 'direct' | 'proxied' | 'sockets';
export type ProcessSort = ListSort<ProcessSortKey>;

export const DEFAULT_PROCESS_SORT: ProcessSort = { key: 'name', direction: 'ascending' };
export const PROCESS_SORT_KEYS: readonly ProcessSortKey[] = [
	'name',
	'pid',
	'direct',
	'proxied',
	'sockets'
];

export function processSortLabel(key: ProcessSortKey): string {
	switch (key) {
		case 'name':
			return t('processName');
		case 'pid':
			return t('pid');
		case 'sockets':
			return t('sockets');
		default:
			return t(ROUTE_LABELS[key]);
	}
}

const routed = (process: ProcessEntry, route: SocketRoute): number => process.counts?.[route] ?? 0;

const socketCount = (process: ProcessEntry): number => list(process.sockets).length;

// Matches the process itself or any of its sockets' addresses, rules and targets.
export function filterProcesses(
	processes: readonly ProcessEntry[],
	filter: ProcessFilter,
	query: string,
	language: string
): ProcessEntry[] {
	return processes.filter(
		(process) =>
			(!filter || routed(process, filter) > 0) && fuzzyMatch(query, searchValues(process), language)
	);
}

function searchValues(process: ProcessEntry): unknown[] {
	const values: unknown[] = [process.name, String(process.pid), process.exe, process.user];
	for (const socket of list(process.sockets)) {
		values.push(socket.local, socket.remote, socket.connection?.rule, socket.connection?.target);
	}
	return values;
}

// JumpWay itself leads in either direction; ties fall back to the name, then the PID.
export function sortProcesses(
	processes: readonly ProcessEntry[],
	sort: ProcessSort,
	language: string
): ProcessEntry[] {
	const direction = sort.direction === 'ascending' ? 1 : -1;
	const byName = (left: ProcessEntry, right: ProcessEntry) =>
		left.name.localeCompare(right.name, language, { numeric: true });
	const value = (process: ProcessEntry): number => {
		switch (sort.key) {
			case 'pid':
				return process.pid;
			case 'sockets':
				return socketCount(process);
			case 'direct':
			case 'proxied':
				return routed(process, sort.key);
			default:
				return 0;
		}
	};
	return processes.slice().sort((left, right) => {
		if (Boolean(left.self) !== Boolean(right.self)) return left.self ? -1 : 1;
		const comparison = sort.key === 'name' ? byName(left, right) : value(left) - value(right);
		return comparison * direction || byName(left, right) || left.pid - right.pid;
	});
}

// The routes a process has sockets on, in listing order.
export function processRoutes(process: ProcessEntry): SocketRoute[] {
	return SOCKET_ROUTES.filter((route) => routed(process, route) > 0);
}

export function socketProtocol(socket: ProcessSocket): string {
	return socket.proto.toUpperCase() + (socket.family === 6 ? 'v6' : '');
}

// The file name of an executable path, after its last "/" or "\\".
export function binaryName(path: string): string {
	return path.slice(Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\')) + 1);
}
