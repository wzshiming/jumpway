import { t } from './i18n.svelte';
import { list } from './list';
import type { Connection, Nullable, RouteStats, Stats } from './types';

// The step of a route path where connections matched none of the routes of a fork.
export const ROUTE_NONE = '*';

// The path of the route numbered number, see RouteStats.path: "3.1" is "2.0".
export const routePath = (number: string): string =>
	number
		.split('.')
		.map((step) => String(Number(step) - 1))
		.join('.');

// The path of what matched none of the routes of the fork after the way of the route at fork, or of
// the rule's own way with none.
export const nonePath = (fork = ''): string => (fork ? fork + '.' : '') + ROUTE_NONE;

// The statistics of the connections that took the route at path, or null while none has.
export const routeStatsOf = (
	routes: Nullable<RouteStats[]> | undefined,
	path: string
): Stats | null => list(routes).find((route) => route.path === path)?.stats ?? null;

// Whether a connection that took route went through the route at path.
export const tookRoute = (route: string | undefined, path: string): boolean =>
	route !== undefined && (route === path || route.startsWith(path + '.'));

// The live connections that went through the route at path.
export const connectionsOn = <T extends Pick<Connection, 'route'>>(
	connections: readonly T[],
	path: string
): T[] => connections.filter((connection) => tookRoute(connection.route, path));

// How the route at path reads: "Route 3.1", or what matched none of a fork.
export function routeName(path: string): string {
	const steps = path.split('.');
	if (steps.at(-1) === ROUTE_NONE) {
		const fork = steps.slice(0, -1).join('.');
		return fork ? t('routing.noneAfter', { number: routeNumber(fork) }) : t('routing.others');
	}
	return t('routing.routeTitle', { number: routeNumber(path) });
}

// The number of the route at path, see routePath.
const routeNumber = (path: string): string =>
	path
		.split('.')
		.map((step) => String(Number(step) + 1))
		.join('.');
