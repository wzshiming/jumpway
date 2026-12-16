import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { statsOf, virtualRulesFixture } from '../../e2e/fixtures/api';
import App from '../App.svelte';
import { formatDateTime } from '../lib/format';
import { toasts } from '../lib/toast.svelte';
import type { Rule, Snapshot } from '../lib/types';
import {
	type Call,
	NOW,
	settle,
	poll,
	compact,
	click,
	TRAFFIC_KEYS,
	traffic,
	columnsOf,
	METRIC_COLUMNS,
	detailsOf,
	bandOf,
	labels,
	metricsOf,
	FOUR_LABELS,
	CURL_METRICS,
	CURL_PATH,
	CHROME_PATH,
	pageQueries,
	resetGlobals,
	stubApi
} from '../test/statsHarness';

// #/connections: items, filters, sort, focus, disconnect, paging and virtual rows.

let target: HTMLElement;
let app: ReturnType<typeof mount> | null = null;
let calls: Call[];
let snapshot: Snapshot;
let rules: Rule[];
let fail: Map<string, string>;

const { button, rows, pathCard, connectionIds, expandedIds, more } = pageQueries(() => target);
const requested = (entry: string) =>
	calls.filter((call) => `${call.method} ${call.url}` === entry).length;

async function render(hash: string) {
	history.replaceState(null, '', '/' + hash);
	target = document.body.appendChild(document.createElement('div'));
	app = mount(App, { target });
	flushSync();
	await settle();
}

beforeEach(() => {
	vi.useFakeTimers();
	vi.setSystemTime(NOW);
	({ calls, snapshot, rules, fail } = stubApi());
});

afterEach(() => {
	if (app) unmount(app);
	app = null;
	target?.remove();
	resetGlobals();
});

// `count` connections of the office rule in place of the fixture's three, the newest first.
function manyConnections(count: number) {
	const template = snapshot.rules![0].connections![0];
	snapshot.rules![0].connections = Array.from({ length: count }, (_, index) => ({
		...template,
		id: 1_000 + index,
		client: `10.0.0.${index % 250}:${20_000 + index}`,
		started: new Date(NOW - (count - index) * 1_000).toISOString()
	}));
}

test('#/connections lists every connection as an item: target, rule link, full client with process, all eight traffic values and duration; expanding adds the start time and path; items open independently and survive polls', async () => {
	await render('#/connections');
	expect(document.title).toBe('Connections \u00b7 JumpWay');
	const list = rows('main [data-connection]');
	expect(list.map((row) => row.dataset.connection)).toEqual(['103', '102', '101', '201']);
	expect(list.map((row) => row.tagName)).toEqual(['ARTICLE', 'ARTICLE', 'ARTICLE', 'ARTICLE']);
	expect(compact(target.querySelector('[data-connection-count]'))).toBe('4 connections');
	// The sort controls stand alone: there is no table header.
	expect(target.querySelector('main table, main thead')).toBeNull();
	const sortBy = target.querySelector<HTMLSelectElement>('main select[aria-label="Sort by"]')!;
	expect(sortBy.value).toBe('started');
	expect(button('Descending')).toBeDefined();

	const curl = list[2];
	expect(compact(curl.querySelector('[data-target]'))).toBe('example.com:443');
	// The client keeps its port: nothing about it is left for the expansion.
	expect(compact(curl.querySelector('[data-client]'))).toBe('127.0.0.1:18094 curl 4242');
	const rule = curl.querySelector('[data-rule-link]')!;
	expect(rule.textContent?.trim()).toBe('office');
	expect(rule.getAttribute('href')).toBe('#/stats?rule=office');
	expect(curl.querySelectorAll('button a, a button')).toHaveLength(0);
	// The item carries all eight traffic values in one labelled band, each exactly once, the
	// upload value above the download value of the same counter.
	const band = bandOf(curl);
	expect(band.getAttribute('role')).toBe('group');
	expect(labels(band)).toEqual(FOUR_LABELS);
	expect(columnsOf(band)).toEqual(METRIC_COLUMNS);
	expect(metricsOf(curl)).toEqual(CURL_METRICS);
	expect(Object.keys(metricsOf(curl)).sort()).toEqual([...TRAFFIC_KEYS].sort());
	expect(band.querySelector('[data-connections], [data-latency], [data-failures]')).toBeNull();
	const last = band.querySelector('[data-metric="last_down"]')!;
	last.dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(target.querySelector('#tooltip')?.textContent).toBe(
		new Date('2026-09-19T08:59:58Z').toLocaleString('en')
	);
	expect(compact(curl.querySelector('[data-duration]'))).toBe('1 min 30 s');
	expect(button('Disconnect', curl)).toBeDefined();
	// The path button opens the path as a card, each hop a proxy with its own tag.
	const path = button('Path', curl)!;
	click(path);
	expect(target.querySelector<HTMLElement>('#inspect')?.dataset.inspect).toBe('path');
	expect(pathCard()).toBe(CURL_PATH);
	click(path);
	expect(target.querySelector('#inspect [data-inspect-path]')).toBeNull();

	// Expanded: only what the item leaves out — the start time and the path. Traffic, client
	// and process are the item's alone.
	const toggle = button('Expand: example.com:443', curl)!;
	expect(toggle.getAttribute('aria-expanded')).toBe('false');
	click(toggle);
	expect(toggle.getAttribute('aria-expanded')).toBe('true');
	expect(toggle.getAttribute('aria-label')).toBe('Collapse: example.com:443');
	const details = detailsOf(toggle);
	expect(details.closest('article')).toBe(curl);
	expect(details.querySelectorAll('[data-traffic], [data-metric]')).toHaveLength(0);
	expect(metricsOf(curl)).toEqual(CURL_METRICS);
	const facts = details.querySelector('[data-connection-facts]')!;
	expect(labels(details)).toEqual(['Started', 'Path']);
	expect(compact(facts.querySelector('[data-started]'))).toBe(
		formatDateTime('2026-09-19T08:58:30Z')
	);
	expect(facts.querySelector('[data-started] time')?.getAttribute('datetime')).toBe(
		'2026-09-19T08:58:30.000Z'
	);
	// Every time shows the other form on hover: the start's exact time names how long ago it
	// was, the duration names its exact start.
	facts.querySelector('[data-started] time')!.dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(target.querySelector('#tooltip')?.textContent).toBe('1 min ago');
	const duration = curl.querySelector<HTMLElement>('[data-duration]')!;
	expect(duration.tagName).toBe('TIME');
	expect(duration.getAttribute('datetime')).toBe('2026-09-19T08:58:30.000Z');
	duration.dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(target.querySelector('#tooltip')?.textContent).toBe(
		formatDateTime('2026-09-19T08:58:30Z')
	);
	duration.dispatchEvent(new Event('pointerleave'));
	flushSync();
	expect(compact(facts.querySelector('[data-path]'))).toBe(CURL_PATH);
	expect(details.querySelector('[data-client-address], [data-client]')).toBeNull();
	expect(curl.querySelectorAll('[data-client]')).toHaveLength(1);
	expect(details.textContent).not.toContain('curl');
	expect(details.textContent).not.toContain('127.0.0.1');

	// A reused transport and an unknown path; items stay open independently of each other and
	// a poll keeps them open.
	const chrome = list[1];
	click(button('Path', chrome));
	expect(pathCard()).toBe(CHROME_PATH);
	click(button('Path', chrome));
	expect(compact(chrome.querySelector('[data-client]'))).toBe(
		'127.0.0.1:18095 Google Chrome Helper 777'
	);
	click(button('Expand: cdn.example.net:443', chrome));
	expect(expandedIds()).toEqual(['102', '101']);
	expect(
		compact(
			detailsOf(button('Collapse: cdn.example.net:443', chrome)!).querySelector('[data-path]')
		)
	).toBe(CHROME_PATH);
	await poll();
	expect(expandedIds()).toEqual(['102', '101']);
	expect(detailsOf(toggle)).toBe(details);
	click(button('Collapse: example.com:443', curl));
	expect(expandedIds()).toEqual(['102']);
	expect(connectionIds()).toEqual(['103', '102', '101', '201']);

	click(button('Path', list[0]));
	expect(pathCard()).toBe('this machine → direct → 10.1.2.3:8080');
	click(button('Path', list[0]));
	expect(compact(list[0].querySelector('[data-client]'))).toBe('[::1]:52000');
	expect(compact(list[0].querySelector('[data-rule-link]'))).toBe('office');
	// A connection without traffic yet shows zero rates and totals and no last activity.
	expect(traffic(list[0])).toEqual([
		'0 B/s',
		'0 B/s',
		'0 B',
		'\u2014',
		'0 B/s',
		'0 B/s',
		'0 B',
		'\u2014'
	]);
	click(button('Expand: 10.1.2.3:8080', list[0]));
	const direct = detailsOf(button('Collapse: 10.1.2.3:8080', list[0])!);
	expect(compact(direct.querySelector('[data-path]'))).toBe(
		'this machine → direct → 10.1.2.3:8080'
	);
	expect(direct.textContent).not.toContain('::1');
	expect(target.innerHTML).not.toContain('demo:placeholder');

	// A connection without a client address shows a dash; the facts are the same two.
	delete snapshot.rules![1].connections![0].client;
	await poll();
	const psql = rows('main [data-connection]')[3];
	expect(compact(psql.querySelector('[data-client]'))).toBe('\u2014 psql 9');
	click(button('Expand: 10.0.0.5:5432', psql));
	const anonymous = detailsOf(button('Collapse: 10.0.0.5:5432', psql)!);
	expect(labels(anonymous.querySelector('[data-connection-facts]')!)).toEqual(['Started', 'Path']);
	// The polls aged the "ago" values by their seconds.
	expect(traffic(psql)).toEqual([
		'2.0 KB/s',
		'8.0 KB/s',
		'1.0 MB',
		'1 min ago',
		'4.0 KB/s',
		'16.0 KB/s',
		'2.0 MB',
		'32 s ago'
	]);
});

test('the protocol select narrows the connections to TCP or UDP; each item names its transport', async () => {
	await render('#/connections');
	const select = target.querySelector<HTMLSelectElement>('main select#connections-network')!;
	expect(select.getAttribute('aria-label')).toBe('Protocol');
	expect(Array.from(select.options).map((option) => option.textContent?.trim())).toEqual([
		'All protocols',
		'TCP',
		'UDP'
	]);
	expect(compact(target.querySelector('[data-network-counts]'))).toBe('TCP 3 · UDP 1');
	const badge = (id: string) =>
		target.querySelector(`[data-connection="${id}"] [data-network]`)?.textContent?.trim();
	expect(['101', '102', '103', '201'].map(badge)).toEqual(['TCP', 'UDP', 'TCP', 'TCP']);

	select.value = 'udp';
	select.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	expect(connectionIds()).toEqual(['102']);
	expect(compact(target.querySelector('[data-connection-count]'))).toBe('1 of 4 connections');
	expect(compact(target.querySelector('[data-network-counts]'))).toBe('TCP 0 · UDP 1');
	// The protocol is not part of the route.
	expect(location.hash).toBe('#/connections');

	select.value = 'tcp';
	select.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	expect(connectionIds()).toHaveLength(3);
	expect(connectionIds()).not.toContain('102');
});

test('the rule select and the fuzzy search filter; ?rule= preselects and the query follows the select', async () => {
	await render('#/connections?rule=mirror');
	expect(location.hash).toBe('#/connections?rule=mirror');
	const select = target.querySelector<HTMLSelectElement>('main select#connections-rule')!;
	expect(select.value).toBe('mirror');
	expect(Array.from(select.options).map((option) => option.value)).toEqual([
		'',
		'office',
		'mirror',
		'db-tunnel'
	]);
	expect(connectionIds()).toEqual(['201']);
	expect(compact(target.querySelector('[data-connection-count]'))).toBe('1 of 4 connections');
	expect(compact(target.querySelector('[data-network-counts]'))).toBe('TCP 1 · UDP 0');

	select.value = '';
	select.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	await settle();
	expect(location.hash).toBe('#/connections');
	expect(connectionIds()).toHaveLength(4);

	const search = target.querySelector<HTMLInputElement>('main input[type="search"]')!;
	expect(button('Clear search')).toBeUndefined();
	search.value = '1809';
	search.dispatchEvent(new Event('input', { bubbles: true }));
	flushSync();
	expect(connectionIds()).toEqual(['102', '101']);
	expect(compact(target.querySelector('[data-connection-count]'))).toBe('2 of 4 connections');
	// The process name is searched too.
	search.value = 'psql';
	search.dispatchEvent(new Event('input', { bubbles: true }));
	flushSync();
	expect(connectionIds()).toEqual(['201']);
	search.value = 'zzz';
	search.dispatchEvent(new Event('input', { bubbles: true }));
	flushSync();
	expect(connectionIds()).toHaveLength(0);
	// Only the search hides them: "No matches", not "no connections", with a way back.
	expect(compact(target.querySelector('main [data-empty="filtered"]'))).toBe(
		'No matches Clear filters'
	);
	click(button('Clear search'));
	expect(search.value).toBe('');
	expect(connectionIds()).toHaveLength(4);

	// Clear filters drops the search, the protocol and the rule, ?rule= included.
	select.value = 'mirror';
	select.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	await settle();
	search.value = 'zzz';
	search.dispatchEvent(new Event('input', { bubbles: true }));
	flushSync();
	click(button('Clear filters'));
	await settle();
	expect(search.value).toBe('');
	expect(select.value).toBe('');
	expect(location.hash).toBe('#/connections');
	expect(connectionIds()).toHaveLength(4);

	// A query-only route change updates the select without a remount or focus change.
	search.focus();
	history.pushState({ jumpwayHistoryIndex: 1 }, '', '/#/connections?rule=office');
	window.dispatchEvent(new PopStateEvent('popstate'));
	flushSync();
	await settle();
	expect(select.value).toBe('office');
	expect(connectionIds()).toHaveLength(3);
	expect(document.activeElement).toBe(search);
	expect(requested('GET /apis/stats')).toBe(1);

	// An unknown rule is still selectable and simply matches nothing.
	history.pushState({ jumpwayHistoryIndex: 2 }, '', '/#/connections?rule=ghost');
	window.dispatchEvent(new PopStateEvent('popstate'));
	flushSync();
	await settle();
	expect(select.value).toBe('ghost');
	expect(connectionIds()).toHaveLength(0);
	expect(target.querySelector('main [role="alert"]')).toBeNull();
});

test('the sort select offers every identity and traffic key and the direction button flips the order; the ordering matches each counter', async () => {
	await render('#/connections');
	const sortBy = target.querySelector<HTMLSelectElement>('main select[aria-label="Sort by"]')!;
	expect(sortBy.value).toBe('started');
	expect(Array.from(sortBy.options).map((option) => option.value)).toEqual([
		'started',
		'target',
		'client',
		'rule',
		'rate_down',
		'rate_up',
		'peak_rate_down',
		'peak_rate_up',
		'down',
		'up',
		'last_down',
		'last_up'
	]);
	expect(Array.from(sortBy.options).map((option) => option.textContent)).toEqual([
		'Duration',
		'Target',
		'Client',
		'Rule',
		'Download \u00b7 now',
		'Upload \u00b7 now',
		'Download \u00b7 peak',
		'Upload \u00b7 peak',
		'Download \u00b7 total',
		'Upload \u00b7 total',
		'Download \u00b7 last',
		'Upload \u00b7 last'
	]);
	const direction = button('Descending')!;
	direction.dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(target.querySelector('#tooltip')?.textContent).toBe('Descending');
	const ids = connectionIds;
	const choose = (key: string) => {
		sortBy.value = key;
		sortBy.dispatchEvent(new Event('change', { bubbles: true }));
		flushSync();
	};
	expect(ids()).toEqual(['103', '102', '101', '201']);

	// A new key keeps the direction; the button flips it and its own name follows.
	choose('target');
	expect(direction.getAttribute('aria-label')).toBe('Descending');
	expect(ids()).toEqual(['101', '102', '103', '201']);
	click(direction);
	expect(direction.getAttribute('aria-label')).toBe('Ascending');
	expect(ids()).toEqual(['201', '103', '102', '101']);

	choose('rate_down');
	expect(ids()).toEqual(['103', '201', '102', '101']);
	click(direction);
	expect(ids()).toEqual(['101', '102', '201', '103']);

	choose('peak_rate_down');
	expect(direction.getAttribute('aria-label')).toBe('Descending');
	expect(ids()).toEqual(['101', '102', '201', '103']);
	click(direction);
	expect(direction.getAttribute('aria-label')).toBe('Ascending');
	expect(ids()).toEqual(['103', '201', '102', '101']);
	expect(sortBy.value).toBe('peak_rate_down');

	choose('rate_up');
	expect(ids()).toEqual(['103', '102', '101', '201']);
	click(direction);
	expect(ids()).toEqual(['201', '101', '102', '103']);

	choose('client');
	click(direction);
	expect(direction.getAttribute('aria-label')).toBe('Ascending');
	expect(ids()).toEqual(['103', '101', '102', '201']);
	choose('started');
	click(direction);
	expect(direction.getAttribute('aria-label')).toBe('Descending');
	expect(ids()).toEqual(['103', '102', '101', '201']);
});

test('a focused row control keeps focus when a poll moves its row; a removed or filtered-out row does not get it back', async () => {
	await render('#/connections');
	const ids = connectionIds;
	// Ascending download total, chosen through the toolbar.
	const sortBy = target.querySelector<HTMLSelectElement>('main select[aria-label="Sort by"]')!;
	sortBy.value = 'down';
	sortBy.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	click(button('Descending'));
	expect(ids()).toEqual(['103', '102', '101', '201']);
	const chrome = rows('main [data-connection]')[1];
	const path = button('Path', chrome)!;
	path.focus();
	flushSync();
	expect(document.activeElement).toBe(path);
	expect(pathCard()).toBe(CHROME_PATH);

	// Its download total grows past every other row: the poll moves the row (same element) last.
	snapshot.rules![0].connections![1].stats.down = 3_000_000;
	await poll();
	expect(ids()).toEqual(['103', '101', '201', '102']);
	expect(rows('main [data-connection]')[3]).toBe(chrome);
	expect(button('Path', chrome)).toBe(path);
	expect(document.activeElement).toBe(path);
	expect(pathCard()).toBe(CHROME_PATH);

	// The connection closes: its control is gone and focus is not sent to the detached button.
	snapshot.rules![0].connections!.splice(1, 1);
	await poll();
	expect(ids()).toEqual(['103', '101', '201']);
	expect(path.isConnected).toBe(false);
	expect(document.activeElement).toBe(document.body);
	expect(target.querySelector('#inspect [data-inspect-path]')).toBeNull();

	// Filtering the focused row away is what the user asked for: no restore, nothing thrown.
	const disconnect = button('Disconnect', rows('main [data-connection]')[0])!;
	disconnect.focus();
	const select = target.querySelector<HTMLSelectElement>('main select#connections-rule')!;
	select.value = 'mirror';
	select.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	await settle();
	expect(ids()).toEqual(['201']);
	expect(disconnect.isConnected).toBe(false);
	expect(document.activeElement).toBe(document.body);
	button('Disconnect', rows('main [data-connection]')[0])!.focus();
	const search = target.querySelector<HTMLInputElement>('main input[type="search"]')!;
	search.value = 'zzz';
	search.dispatchEvent(new Event('input', { bubbles: true }));
	flushSync();
	expect(ids()).toEqual([]);
	expect(document.activeElement).toBe(document.body);
});

test('disconnect disables only that row, DELETEs its id, toasts and the row goes on the next read', async () => {
	await render('#/connections');
	const list = rows('main [data-connection]');
	const chrome = list[1];
	const disconnect = button('Disconnect', chrome)!;
	disconnect.dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(target.querySelector('#tooltip')?.textContent).toBe('Disconnect');
	click(disconnect);
	expect(disconnect.disabled).toBe(true);
	expect(button('Disconnect', list[0])!.disabled).toBe(false);
	await settle();
	expect(requested('DELETE /apis/stats/connections/102')).toBe(1);
	expect(requested('GET /apis/stats')).toBe(2);
	expect(connectionIds()).toEqual(['103', '101', '201']);
	expect(toasts.list.map((toast) => [toast.kind, toast.message])).toEqual([
		['success', 'Connection closed.']
	]);
	// The hovered row was removed: its tooltip is gone too.
	expect(target.querySelector('#tooltip')).toBeNull();
	// The surviving rows kept their elements.
	expect(rows('main [data-connection]')[0]).toBe(list[0]);

	fail.set('DELETE /apis/stats/connections/101', 'connection 101 not found');
	click(button('Disconnect', list[2]));
	await settle();
	expect(toasts.list.at(-1)).toMatchObject({ kind: 'error', message: 'connection 101 not found' });
	expect(button('Disconnect', list[2])!.disabled).toBe(false);
});

// Hundreds of connection items take jsdom seconds to lay out; CI runners need about three times this machine.
test(
	'250 connections render as 200 rows with a note and a Show more button; the click reveals the rest and moves focus to the first new row, and a new query starts over',
	{ timeout: 20_000 },
	async () => {
		manyConnections(250);
		await render('#/connections');
		const list = rows('main [data-connection]');
		expect(list).toHaveLength(200);
		expect(list[0].dataset.connection).toBe('1249');
		expect(compact(target.querySelector('[data-connection-count]'))).toBe('251 connections');
		expect(compact(more())).toBe('Showing 200 of 251 Show 51 more');
		const show = button('Show 51 more', more()!)!;
		show.focus();
		click(show);
		await settle();
		const revealed = rows('main [data-connection]');
		expect(revealed).toHaveLength(251);
		// The first page kept its elements; the second starts where it ended.
		expect(revealed.slice(0, 200)).toEqual(list);
		expect(revealed[200].dataset.connection).toBe('1049');
		expect(revealed[250].dataset.connection).toBe('201');
		expect(more()).toBeNull();
		// The button went with the last page: reading continues from the first row it revealed.
		expect(document.activeElement).toBe(button('Expand: example.com:443', revealed[200]));

		// A query that fits on one page needs no note; clearing it starts from the first page again.
		const search = target.querySelector<HTMLInputElement>('main input[type="search"]')!;
		search.value = 'psql';
		search.dispatchEvent(new Event('input', { bubbles: true }));
		flushSync();
		expect(connectionIds()).toEqual(['201']);
		expect(more()).toBeNull();
		search.value = '';
		search.dispatchEvent(new Event('input', { bubbles: true }));
		flushSync();
		expect(rows('main [data-connection]')).toHaveLength(200);
		expect(compact(more())).toBe('Showing 200 of 251 Show 51 more');
	}
);

test(
	'Show more reveals 200 rows per click and keeps focus while rows remain; a re-sort keeps the revealed rows, another rule starts over',
	{ timeout: 30_000 },
	async () => {
		manyConnections(450);
		await render('#/connections');
		expect(rows('main [data-connection]')).toHaveLength(200);
		expect(compact(more())).toBe('Showing 200 of 451 Show 200 more');
		const show = button('Show 200 more', more()!)!;
		show.focus();
		click(show);
		await settle();
		expect(rows('main [data-connection]')).toHaveLength(400);
		expect(compact(more())).toBe('Showing 400 of 451 Show 51 more');
		expect(button('Show 51 more', more()!)).toBe(show);
		expect(document.activeElement).toBe(show);

		// The same rows in another order: nothing to hide again.
		const sortBy = target.querySelector<HTMLSelectElement>('main select[aria-label="Sort by"]')!;
		sortBy.value = 'client';
		sortBy.dispatchEvent(new Event('change', { bubbles: true }));
		flushSync();
		expect(rows('main [data-connection]')).toHaveLength(400);
		expect(compact(more())).toBe('Showing 400 of 451 Show 51 more');

		// Another rule is another list: it starts from its first page.
		const select = target.querySelector<HTMLSelectElement>('main select#connections-rule')!;
		select.value = 'office';
		select.dispatchEvent(new Event('change', { bubbles: true }));
		flushSync();
		await settle();
		expect(rows('main [data-connection]')).toHaveLength(200);
		expect(compact(more())).toBe('Showing 200 of 450 Show 200 more');
	}
);

test('virtual rows label channels as virtual:// and link peers from the loaded rule list; without that list the association stays unknown', async () => {
	rules.push(...structuredClone(virtualRulesFixture));
	await render('#/stats');
	const peers = (row: Element) =>
		Array.from(row.querySelectorAll('[data-virtual-peers] a')).map((link) => [
			link.textContent?.trim(),
			link.getAttribute('href')
		]);
	const list = rows();
	expect(list.map((row) => row.dataset.rule)).toEqual([
		'office',
		'mirror',
		'db-tunnel',
		'lab',
		'shared-exit',
		'lan-entry',
		'orphan'
	]);
	const [exit, entry, orphan] = list.slice(4);
	expect(compact(exit.querySelector('[data-mode]'))).toBe('Proxy');
	expect(compact(exit.querySelector('[data-address]'))).toBe('virtual://exit Virtual channel');
	expect(compact(exit.querySelector('[data-virtual-peers]'))).toBe('Incoming rules lan-entry');
	expect(peers(exit)).toEqual([['lan-entry', '#/stats?rule=lan-entry']]);
	expect(compact(entry.querySelector('[data-mode]'))).toBe('Port forward');
	expect(compact(entry.querySelector('[data-address]'))).toBe(
		'0.0.0.0:18101 \u2192 virtual://exit Virtual channel'
	);
	expect(peers(entry)).toEqual([['shared-exit', '#/stats?rule=shared-exit']]);
	expect(compact(orphan.querySelector('[data-virtual-peers]'))).toBe(
		'No enabled rule listens on this channel.'
	);
	expect(list[0].querySelector('[data-virtual-peers]')).toBeNull();
	expect(exit.querySelectorAll('button a, a button')).toHaveLength(0);

	// The channel's tag opens its card: which rules send into it and which one listens on it.
	const card = () => target.querySelector<HTMLElement>('#inspect');
	const tag = entry.querySelector<HTMLElement>('[data-address] [data-channel-tag]')!;
	expect(tag.getAttribute('aria-haspopup')).toBe('dialog');
	click(tag);
	await settle();
	expect(card()?.dataset.inspect).toBe('channel');
	expect(compact(card()!.querySelector('[data-inspect-value]'))).toBe('virtual://exit');
	const named = (key: string) =>
		Array.from(card()!.querySelectorAll(`[data-inspect-channel="${key}"] [data-rule-ref]`)).map(
			(ref) => ref.getAttribute('data-rule-ref')
		);
	expect(named('entries')).toEqual(['lan-entry']);
	expect(named('exits')).toEqual(['shared-exit']);
	// Inside the card the rules are plain chips: no card from a card.
	expect(card()!.querySelector('a, [aria-haspopup]')).toBeNull();
	expect(card()!.querySelector('[data-inspect-status="no-listener"]')).toBeNull();
	click(tag);
	expect(card()).toBeNull();
	// A channel nobody listens on says so.
	click(orphan.querySelector('[data-address] [data-channel-tag]'));
	await settle();
	expect(named('exits')).toEqual([]);
	expect(card()!.querySelector('[data-inspect-status="no-listener"]')).not.toBeNull();
	click(orphan.querySelector('[data-address] [data-channel-tag]'));

	unmount(app!);
	app = null;
	target.remove();
	snapshot.rules!.push({
		name: 'orphan',
		stats: statsOf({}),
		listen: null,
		forward: null,
		targets: null,
		connections: null,
		targets_evicted: 0
	});
	fail.set('GET /apis/configs/rules', 'boom');
	await render('#/stats');
	expect(rows().map((row) => row.dataset.rule)).toContain('orphan');
	expect(target.querySelector('main [data-virtual-peers]')).toBeNull();
});
