export type PageKind =
	| 'overview'
	| 'new'
	| 'rule'
	| 'stats'
	| 'hosts'
	| 'targets'
	| 'connections'
	| 'processes'
	| 'settings'
	| 'yaml';

export interface Route {
	kind: PageKind;
	hash: string;
	name: string | null;
	rule: string;
	// The settings page's section, each its own address; '' on every other page.
	section: SettingsSection | '';
}

// The settings sections in sidebar order, one form each; #/settings alone opens the first. IP
// comes early: UDP, DNS, fake IP, TUN and TPROXY follow the IP families it keeps.
export const SETTINGS_SECTIONS = [
	'web-ui',
	'language',
	'startup',
	'ip',
	'no-proxy',
	'lists',
	'udp',
	'dns',
	'fake-ip',
	'tun',
	'tproxy',
	'compatibility',
	'ip-location',
	'authorization'
] as const;
export type SettingsSection = (typeof SETTINGS_SECTIONS)[number];

export const settingsRoute = (section: SettingsSection): string => '#/settings/' + section;

export const HOME_ROUTE = '#/';
export const NEW_RULE_ROUTE = '#/new';

const PAGES: Record<string, PageKind> = {
	'#/': 'overview',
	'#/new': 'new',
	'#/stats': 'stats',
	'#/hosts': 'hosts',
	'#/targets': 'targets',
	'#/connections': 'connections',
	'#/processes': 'processes',
	'#/settings': 'settings',
	'#/yaml': 'yaml'
};

const home = (): Route => ({
	kind: 'overview',
	hash: HOME_ROUTE,
	name: null,
	rule: '',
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
			section: kind === 'settings' ? SETTINGS_SECTIONS[0] : ''
		};
	}
	const section = /^#\/settings\/([a-z-]+)$/.exec(path)?.[1];
	if (section && (SETTINGS_SECTIONS as readonly string[]).includes(section)) {
		return {
			kind: 'settings',
			hash: canonical,
			name: null,
			rule: '',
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

export const statsRoute = (kind: 'stats' | 'connections', rule = ''): string =>
	'#/' + kind + (rule ? '?' + new URLSearchParams({ rule }) : '');
