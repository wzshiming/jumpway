export type PageKind =
	| 'overview'
	| 'new'
	| 'rule'
	| 'nodes'
	| 'lists'
	| 'stats'
	| 'hosts'
	| 'targets'
	| 'connections'
	| 'processes'
	| 'latency'
	| 'bandwidth'
	| 'exits'
	| 'settings'
	| 'yaml';

export interface Route {
	kind: PageKind;
	hash: string;
	name: string | null;
	rule: string;
	// The routes the connections page lists the connections of, see RouteStats.path; null for all.
	branch: string | null;
	// The settings page's section, each its own address; '' on every other page.
	section: SettingsSection | '';
}

// The settings sections in sidebar order, one form each; #/settings alone opens the first. IP
// comes early: UDP, DNS, fake IP, TUN and TPROXY follow the IP families it keeps. The transparent proxy's
// share of the traffic comes before the TUN and the TPROXY entries it shares it between. The defaults
// follow the IP location, whose databases are among what follows them.
export const SETTINGS_SECTIONS = [
	'web-ui',
	'language',
	'startup',
	'ip',
	'no-proxy',
	'system-proxy',
	'udp',
	'dns',
	'fake-ip',
	'transparent-proxy',
	'tun',
	'tproxy',
	'compatibility',
	'ip-location',
	'defaults',
	'authorization'
] as const;
export type SettingsSection = (typeof SETTINGS_SECTIONS)[number];

// The page a section shows on: the TUN and the TPROXY sections are parts of the page of the transparent proxy,
// which shares the traffic between them; every other section is a page of its own.
export const pageOfSection = (section: SettingsSection): SettingsSection =>
	section === 'tun' || section === 'tproxy' ? 'transparent-proxy' : section;

// The settings sections the sidebar lists, one per page.
export const SETTINGS_PAGES = SETTINGS_SECTIONS.filter(
	(section) => pageOfSection(section) === section
);

// A form saved the way a settings section is: the sections, and the nodes and the lists, which have
// a page of their own each under the rules, as the rules go through the ones and match by the others.
export type FormSection = SettingsSection | 'nodes' | 'lists';

export const NODES_ROUTE = '#/nodes';
export const LISTS_ROUTE = '#/lists';
// The latency test of every region.
export const LATENCY_ROUTE = '#/latency';
export const BANDWIDTH_ROUTE = '#/bandwidth';
export const EXITS_ROUTE = '#/exits';

export const settingsRoute = (section: SettingsSection): string => '#/settings/' + section;

export const HOME_ROUTE = '#/';
export const NEW_RULE_ROUTE = '#/new';

const PAGES: Record<string, PageKind> = {
	'#/': 'overview',
	'#/new': 'new',
	'#/nodes': 'nodes',
	'#/lists': 'lists',
	'#/stats': 'stats',
	'#/hosts': 'hosts',
	'#/targets': 'targets',
	'#/connections': 'connections',
	'#/processes': 'processes',
	'#/latency': 'latency',
	'#/bandwidth': 'bandwidth',
	'#/exits': 'exits',
	'#/settings': 'settings',
	'#/yaml': 'yaml'
};

const home = (): Route => ({
	kind: 'overview',
	hash: HOME_ROUTE,
	name: null,
	rule: '',
	branch: null,
	section: ''
});

// URLSearchParams tolerates bad escapes ("%GG", truncated UTF-8); treat them like a bad route name.
function wellFormed(component: string): boolean {
	try {
		decodeURIComponent(component);
		return true;
	} catch {
		return false;
	}
}

export function routeFor(hash: string): Route {
	const queryIndex = hash.indexOf('?');
	const path = queryIndex < 0 ? hash : hash.slice(0, queryIndex);
	const query = queryIndex < 0 ? '' : hash.slice(queryIndex + 1);
	if (!wellFormed(query)) return home();
	const canonical = path + (query ? '?' + query : '');
	if (Object.hasOwn(PAGES, path)) {
		const kind = PAGES[path];
		return {
			kind,
			hash: canonical,
			name: null,
			rule: new URLSearchParams(query).get('rule') || '',
			branch: kind === 'connections' ? new URLSearchParams(query).get('route') : null,
			section: kind === 'settings' ? SETTINGS_SECTIONS[0] : ''
		};
	}
	const section = /^#\/settings\/([a-z-]+)$/.exec(path)?.[1];
	// The lists were a section of the settings once: their address there still opens them.
	if (section === 'lists') return routeFor(LISTS_ROUTE);
	if (section && (SETTINGS_SECTIONS as readonly string[]).includes(section)) {
		return {
			kind: 'settings',
			hash: canonical,
			name: null,
			rule: '',
			branch: null,
			section: section as SettingsSection
		};
	}
	const match = /^#\/rules\/([^/]+)$/.exec(path);
	if (match) {
		try {
			return {
				kind: 'rule',
				hash: canonical,
				name: decodeURIComponent(match[1]),
				rule: '',
				branch: null,
				section: ''
			};
		} catch {
			return home();
		}
	}
	return home();
}

// Which page a route shows, mounted afresh when it changes: its kind, the rule it edits and the rule
// a new one starts from. Another settings section or ?rule= of a statistics page keeps the page.
export const pageKey = (route: Route): string =>
	route.kind + '\u0000' + (route.name ?? '') + (route.kind === 'new' ? route.rule : '');

export const ruleRoute = (name: string): string => '#/rules/' + encodeURIComponent(name);

// The new-rule page prefilled from a stored rule.
export const duplicateRoute = (name: string): string =>
	NEW_RULE_ROUTE + '?' + new URLSearchParams({ rule: name });

// A statistics page, of the rule called rule, if any, and for the connections, those that took the
// routes at path, see RouteStats.path.
export const statsRoute = (
	kind: 'stats' | 'connections',
	rule = '',
	path: string | null = null
): string => {
	const query = new URLSearchParams();
	if (rule) query.set('rule', rule);
	if (rule && path !== null && kind === 'connections') query.set('route', path);
	return '#/' + kind + (query.size ? '?' + query : '');
};
