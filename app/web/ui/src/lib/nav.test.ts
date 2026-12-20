import { afterEach, beforeEach, expect, test } from 'vitest';
import { i18n } from './i18n.svelte';
import { NAV_GROUPS, NAV_ITEMS, navCurrent, pageTitle } from './nav';
import { routeFor, type PageKind } from './routes';

// Record<PageKind, …> keeps this list exhaustive at compile time.
const KINDS = Object.keys({
	overview: true,
	new: true,
	rule: true,
	nodes: true,
	lists: true,
	stats: true,
	hosts: true,
	targets: true,
	connections: true,
	processes: true,
	latency: true,
	bandwidth: true,
	exits: true,
	settings: true,
	yaml: true
} satisfies Record<PageKind, true>) as PageKind[];

beforeEach(() => {
	history.replaceState(null, '', '/');
	localStorage.clear();
	i18n.init();
});

afterEach(() => {
	i18n.dispose();
});

const SECTION_HASHES = [
	'#/settings/web-ui',
	'#/settings/language',
	'#/settings/startup',
	'#/settings/ip',
	'#/settings/no-proxy',
	'#/settings/system-proxy',
	'#/settings/udp',
	'#/settings/dns',
	'#/settings/fake-ip',
	'#/settings/transparent-proxy',
	'#/settings/compatibility',
	'#/settings/ip-location',
	'#/settings/defaults',
	'#/settings/authorization'
];

test('every route is current for exactly one navigation entry, and each entry is current for its own hash', () => {
	const entriesFor = (hash: string) => NAV_ITEMS.filter((item) => navCurrent(item, routeFor(hash)));
	for (const kind of KINDS) {
		// Settings has an entry per section instead of one for the page.
		const count = NAV_ITEMS.filter((item) => item.kinds.includes(kind)).length;
		expect(count).toBe(kind === 'settings' ? SECTION_HASHES.length : 1);
	}
	for (const hash of [
		'#/',
		'#/new',
		'#/rules/office',
		'#/nodes',
		'#/lists',
		'#/settings',
		...SECTION_HASHES,
		'#/latency',
		'#/bandwidth'
	]) {
		expect(entriesFor(hash)).toHaveLength(1);
	}
	// The bare settings address opens the first section; the lists, once a section, are under the rules.
	expect(entriesFor('#/settings')[0].hash).toBe('#/settings/web-ui');
	expect(entriesFor('#/settings/lists')[0].hash).toBe('#/lists');
	// The TUN and TPROXY sections are parts of the page of the transparent proxy.
	for (const hash of ['#/settings/tun', '#/settings/tproxy']) {
		expect(entriesFor(hash).map((item) => item.hash)).toEqual(['#/settings/transparent-proxy']);
	}
	expect(new Set(NAV_ITEMS.map((item) => item.hash)).size).toBe(NAV_ITEMS.length);
	expect(new Set(NAV_ITEMS.map((item) => item.icon)).size).toBe(NAV_ITEMS.length);
	for (const item of NAV_ITEMS) {
		expect(navCurrent(item, routeFor(item.hash))).toBe(true);
		expect(typeof item.icon).toBe('function');
	}
	// Rules are managed on the overview, so its entry stays current while one is being edited.
	expect(NAV_ITEMS).toHaveLength(26);
	expect(NAV_ITEMS.map((item) => item.hash)).not.toContain('#/rules');
	const hashFor = (kind: PageKind) => NAV_ITEMS.find((item) => item.kinds.includes(kind))?.hash;
	expect(hashFor('rule')).toBe('#/');
	expect(hashFor('new')).toBe('#/');
	expect(hashFor('lists')).toBe('#/lists');
	expect(hashFor('nodes')).toBe('#/nodes');
});

test('pageTitle names ordinary pages by their entry, the new-rule page by itself and the editor by its rule', () => {
	const titles = (hashes: string[]) => hashes.map((hash) => pageTitle(routeFor(hash)));
	expect(titles(NAV_ITEMS.map((item) => item.hash))).toEqual([
		'Rules',
		'Nodes',
		'Lists',
		'Connections',
		'Traffic by Rule',
		'Proxy Servers',
		'Destinations',
		'Processes',
		'Latency Test',
		'Bandwidth Test',
		'Exit Check',
		'Web UI',
		'Language',
		'Launch at startup',
		'IP',
		'No proxy',
		'System proxy',
		'UDP',
		'DNS',
		'Fake IP',
		'Transparent proxy',
		'Compatibility',
		'IP location',
		'Defaults',
		'Authorization',
		'Config File'
	]);
	expect(titles(['#/settings'])).toEqual(['Web UI']);
	expect(titles(['#/new', '#/rules/office', '#/rules/a%2Fb', '#/nowhere'])).toEqual([
		'New rule',
		'office',
		'a/b',
		'Rules'
	]);
	i18n.setLanguage('zh');
	expect(titles(['#/', '#/connections', '#/new', '#/rules/office'])).toEqual([
		'规则',
		'活动连接',
		'新建规则',
		'office'
	]);
});

test('the sidebar lists rules first, then what is happening, then the configuration', () => {
	expect(NAV_GROUPS.map(({ group, items }) => [group, items.map((item) => item.hash)])).toEqual([
		[null, ['#/', '#/nodes', '#/lists']],
		['observe', ['#/connections', '#/stats', '#/hosts', '#/targets', '#/processes']],
		['diagnose', ['#/latency', '#/bandwidth', '#/exits']],
		['configure', [...SECTION_HASHES, '#/yaml']]
	]);
	expect(NAV_GROUPS.flatMap(({ items }) => items)).toEqual(NAV_ITEMS);
});
