import { flushSync, mount, tick, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { statsOf } from '../../e2e/fixtures/api';
import App from '../App.svelte';
import { stats } from '../lib/stats.svelte';
import type { Rule, Snapshot } from '../lib/types';
import {
	type Call,
	NOW,
	settle,
	poll,
	compact,
	click,
	traffic,
	columnsOf,
	METRIC_COLUMNS,
	detailsOf,
	bandOf,
	labels,
	ownMetricsOf,
	FOUR_LABELS,
	OFFICE_METRICS,
	input,
	pageQueries,
	resetGlobals,
	stubApi
} from '../test/statsHarness';

// #/stats: the rule list, chains and targets, ?rule= focus, search and sort.

let target: HTMLElement;
let app: ReturnType<typeof mount> | null = null;
let calls: Call[];
let snapshot: Snapshot;
let rules: Rule[];
let delay: Map<string, Promise<void>>;

const { button, rows, tooltipText, helpText, searchBox, sortSelect, ruleNames } = pageQueries(
	() => target
);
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
	({ calls, snapshot, rules, delay } = stubApi());
});

afterEach(() => {
	if (app) unmount(app);
	app = null;
	target?.remove();
	resetGlobals();
});

test('#/stats lists every configured rule with status, traffic, connections, latency and failures', async () => {
	await render('#/stats');
	expect(target.querySelector('h1')?.textContent).toBe('Traffic by Rule');
	expect(document.title).toBe('Traffic by Rule \u00b7 JumpWay');
	expect(requested('GET /apis/stats')).toBe(1);
	expect(requested('GET /apis/configs/rules')).toBe(1);
	const list = rows();
	expect(list.map((row) => row.dataset.rule)).toEqual(['office', 'mirror', 'db-tunnel', 'lab']);
	expect(target.querySelector('main table')).toBeNull();

	// Collapsed: identity, state, mode, address and the full statistics band.
	const office = list[0];
	expect(office.tagName).toBe('ARTICLE');
	expect(compact(office.querySelector('[data-state]'))).toBe('Running');
	expect(office.querySelector('[data-state]')?.getAttribute('data-state')).toBe('running');
	expect(compact(office.querySelector('[data-mode]'))).toBe('Proxy');
	expect(compact(office.querySelector('[data-address]'))).toBe('127.0.0.1:18097');
	// The name links within statistics and is not nested in the toggle.
	const name = office.querySelector('a[href="#/stats?rule=office"]')!;
	expect(name.textContent?.trim()).toBe('office');
	expect(name.closest('button')).toBeNull();
	expect(office.querySelectorAll('button a, a button')).toHaveLength(0);

	// The band names all eight traffic values plus connections, latency and failures.
	const block = office.querySelector('[data-stats]')!;
	const band = bandOf(block);
	expect(band.getAttribute('role')).toBe('group');
	expect(band.getAttribute('aria-label')).toBe('Traffic');
	expect(columnsOf(band)).toEqual(METRIC_COLUMNS);
	expect(labels(block)).toEqual([
		...FOUR_LABELS,
		'Connections Active / total',
		'Latency Last / average',
		'Failures Failed / attempted'
	]);
	expect(traffic(band)).toEqual([
		'12.0 KB/s',
		'64.0 KB/s',
		'5.0 MB',
		'\u2014',
		'1.0 MB/s',
		'4.0 MB/s',
		'100.0 MB',
		'\u2014'
	]);
	const connections = block.querySelector('[data-connections] dd')!;
	expect(compact(connections)).toBe('3 / 120');
	expect(connections.querySelector('a')?.getAttribute('href')).toBe('#/connections?rule=office');
	expect(compact(block.querySelector('[data-latency] dd'))).toBe('41.2 ms / 38.7 ms');
	expect(compact(block.querySelector('[data-failures] dd'))).toBe('2 / 118');
	// Expanding adds the chain below the band and repeats none of it.
	const toggle = button('Expand: office', office)!;
	click(toggle);
	const details = detailsOf(toggle);
	expect(details.closest('article')).toBe(office);
	expect(
		details.querySelector('[data-stats]')?.closest('[data-hop-stats], [data-url]')
	).not.toBeNull();
	expect(ownMetricsOf(office)).toEqual(OFFICE_METRICS);

	const mirror = list[1];
	expect(compact(mirror.querySelector('[data-mode]'))).toBe('Port forward');
	expect(compact(mirror.querySelector('[data-address]'))).toBe(
		'127.0.0.1:18098 \u2192 10.0.0.5:5432'
	);
	expect(compact(mirror.querySelector('[data-connections] dd'))).toBe('1 / 4');

	// db-tunnel: all dials failed, null slices; the listen chain makes it remote.
	const tunnel = list[2];
	expect(tunnel.querySelector('[data-state]')?.getAttribute('data-state')).toBe('retrying');
	expect(compact(tunnel.querySelector('[data-mode]'))).toBe('Port forward \u00b7 remote');
	expect(compact(tunnel.querySelector('[data-latency] dd'))).toBe('\u2014 / \u2014');
	expect(compact(tunnel.querySelector('[data-failures] dd'))).toBe('3 / 3');
	expect(compact(tunnel.querySelector('[data-connections] dd'))).toBe('0 / 0');
	expect(tunnel.querySelector('[data-connections] a')).toBeNull();

	// lab: disabled, has no stats entry.
	const lab = list[3];
	expect(lab.querySelector('[data-state]')?.getAttribute('data-state')).toBe('disabled');
	expect(traffic(bandOf(lab))).toEqual(Array(8).fill('\u2014'));
	expect(compact(lab.querySelector('[data-connections] dd'))).toBe('\u2014');
	expect(compact(lab.querySelector('[data-failures] dd'))).toBe('\u2014');

	// Toolbar: since, reset and Prometheus.
	expect(target.querySelector('main')?.textContent).toContain('Since ');
	const since = target.querySelector<HTMLElement>('main [data-since] time')!;
	expect(since.getAttribute('datetime')).toBe(new Date(snapshot.since!).toISOString());
	expect(target.querySelector('main a[href="/metrics"]')?.textContent?.trim()).toBe(
		'Prometheus metrics'
	);
	expect(button('Reset statistics')).not.toBeUndefined();
	expect(stats.active).toBe(true);
});

test('the last-activity value shows "ago" text and names the absolute time as its tooltip', async () => {
	await render('#/stats');
	// The poll itself moved the fake clock one second on.
	snapshot.rules![0].stats.last_up = '2026-09-19T08:59:57Z';
	snapshot.rules![0].stats.last_down = '2026-09-19T08:59:58Z';
	await poll();
	const office = rows()[0];
	const band = bandOf(office);
	expect(traffic(band).slice(3, 4)).toEqual(['4 s ago']);
	expect(traffic(band).slice(7)).toEqual(['3 s ago']);
	const ago = band.querySelector('[data-metric="last_down"]')!;
	ago.dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(target.querySelector('#tooltip')?.textContent).toBe(
		new Date('2026-09-19T08:59:58Z').toLocaleString('en')
	);
	// The text keeps counting between polls.
	await vi.advanceTimersByTimeAsync(2000);
	flushSync();
	expect(ago.textContent?.trim()).toBe('5 s ago');
	expect(ago.tagName).toBe('TIME');
});

test('expanding a rule shows its chain with per-hop and per-URL statistics and the targets stage', async () => {
	await render('#/stats');
	const office = rows()[0];
	const toggle = button('Expand: office', office)!;
	expect(toggle.getAttribute('aria-expanded')).toBe('false');
	const controls = toggle.getAttribute('aria-controls')!;
	expect(target.querySelector('#' + controls)).toBeNull();

	click(toggle);
	expect(toggle.getAttribute('aria-expanded')).toBe('true');
	expect(toggle.getAttribute('aria-label')).toBe('Collapse: office');
	const details = target.querySelector('#' + controls)!;
	expect(details.closest('article[data-rule]')).toBe(office);
	expect(rows()[1].dataset.rule).toBe('mirror');
	// The chain follows the item's own band as a vertical timeline.
	expect(
		bandOf(office).compareDocumentPosition(details.querySelector('ol[aria-label="Chain"]')!)
	).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
	expect(details.querySelector('[data-traffic]')?.closest('[data-hop-stats]')).not.toBeNull();
	const stages = Array.from(details.querySelectorAll('ol[aria-label="Chain"] > li'));
	expect(stages.map((stage) => stage.getAttribute('data-stage'))).toEqual([
		'clients',
		'local',
		'forward-1',
		'forward-0',
		'target'
	]);
	const titles = stages.map((stage) => compact(stage.querySelector('p')));
	expect(titles).toEqual([
		'Clients',
		'This machine',
		'Hop 2 \u00b7 entry node \u00b7 dialed from this machine',
		'Hop 1 \u00b7 exit node',
		'Targets'
	]);
	// Hop 2 is dialed from this machine and carries the true (server-side) peak, not a sum.
	const entry = stages[2];
	expect(compact(entry.querySelector('[data-parent]'))).toBe('via this machine');
	expect(traffic(entry.querySelector('[data-hop-stats]')).slice(4, 6)).toEqual([
		'1.0 MB/s',
		'4.1 MB/s'
	]);
	const urls = Array.from(entry.querySelectorAll('[data-url]'));
	expect(urls.map((url) => compact(url.querySelector('[data-endpoint]')))).toEqual([
		'ssh://bastion.example:22',
		'ssh://bastion-2.example:22'
	]);
	expect(traffic(urls[1]).slice(4, 8)).toEqual(['244.1 KB/s', '1.9 MB/s', '23.8 MB', '15 min ago']);
	expect(compact(urls[1].querySelector('[data-connections] dd'))).toBe('1 / 3');
	expect(compact(urls[1].querySelector('[data-latency] dd'))).toBe('25.0 ms / 22.3 ms');
	expect(compact(urls[1].querySelector('[data-failures] dd'))).toBe('1 / 3');
	// Hop 1 sits behind hop 2.
	expect(compact(stages[3].querySelector('[data-parent]'))).toBe('via Hop 2');
	expect(compact(stages[3].querySelector('[data-endpoint]'))).toBe('socks5://hop-a.example:1080');
	expect(details.innerHTML).not.toContain('demo:placeholder');
	// Targets: distinct count, the live connections link, the dropped-targets hint and the list
	// itself, most recently active first, the never-active one last.
	const targets = stages[4];
	expect(compact(targets)).toContain('Targets 3 distinct targets 3 connections');
	expect(targets.querySelector('a')?.getAttribute('href')).toBe('#/connections?rule=office');
	expect(compact(targets.querySelector('[data-evicted]'))).toBe(
		'3 older targets were dropped from this list'
	);
	expect(
		Array.from(targets.querySelectorAll('[data-target] [data-target-address]')).map(compact)
	).toEqual(['cdn.example.net:443', 'example.com:443', '10.1.2.3:8080']);
	expect(targets.querySelector('[data-targets-more]')).toBeNull();

	// Items and the expansion survive a poll unchanged (same elements).
	snapshot.rules![0].stats.rate_up = 24_576;
	await poll();
	expect(target.querySelector('#' + controls)).toBe(details);
	expect(rows()[0]).toBe(office);
	expect(traffic(bandOf(office))[0]).toBe('24.0 KB/s');
	expect(
		details.querySelector('[data-metric="rate_up"]')?.closest('[data-hop-stats]')
	).not.toBeNull();

	click(toggle);
	expect(target.querySelector('#' + controls)).toBeNull();
	expect(toggle.getAttribute('aria-expanded')).toBe('false');
});

test('the listen chain of a remote rule is shown from the clients side and a rule without stats still expands', async () => {
	await render('#/stats');
	click(button('Expand: db-tunnel')!);
	const details = detailsOf(button('Collapse: db-tunnel')!);
	const stages = Array.from(details.querySelectorAll('ol[aria-label="Chain"] > li'));
	expect(stages.map((stage) => stage.getAttribute('data-stage'))).toEqual([
		'clients',
		'listen-0',
		'local',
		'direct',
		'target'
	]);
	expect(compact(stages[0])).toBe('Clients 0.0.0.0:18099');
	expect(compact(stages[1].querySelector('p'))).toBe(
		'Hop 1 \u00b7 binds the port \u00b7 dialed from this machine'
	);
	expect(compact(stages[1].querySelector('[data-endpoint]'))).toBe('ssh://edge.example:22');
	expect(compact(stages[1].querySelector('[data-failures] dd'))).toBe('3 / 3');
	// A forward rule names its fixed target; no connection has been seen yet.
	expect(compact(stages[4])).toBe('Targets 127.0.0.1:5432 No connections yet');

	click(button('Expand: lab')!);
	const lab = detailsOf(button('Collapse: lab')!);
	expect(compact(lab.querySelector('ol[aria-label="Chain"]'))).toBe(
		'Clients This machine 127.0.0.1:18100 Direct Targets No connections yet'
	);
});

test('?rule= pre-expands and focuses that rule once; later polls and query changes do not steal focus', async () => {
	await render('#/stats?rule=mirror');
	const toggle = button('Collapse: mirror')!;
	expect(toggle.getAttribute('aria-expanded')).toBe('true');
	expect(document.activeElement).toBe(toggle);
	expect(button('Expand: office')!.getAttribute('aria-expanded')).toBe('false');

	const link = target.querySelector<HTMLAnchorElement>('main a[href="#/connections?rule=mirror"]')!;
	link.focus();
	await poll();
	expect(document.activeElement).toBe(link);

	// The rule name links within statistics; only the query changes: no remount, the new rule
	// expands and takes focus, the old one stays open.
	click(target.querySelector('main a[href="#/stats?rule=office"]'));
	await settle();
	await tick();
	expect(location.hash).toBe('#/stats?rule=office');
	expect(button('Collapse: office')!.getAttribute('aria-expanded')).toBe('true');
	expect(document.activeElement).toBe(button('Collapse: office'));
	expect(button('Collapse: mirror')!.getAttribute('aria-expanded')).toBe('true');

	// Back/Forward to another query does the same through popstate.
	history.pushState({ jumpwayHistoryIndex: 2 }, '', '/#/stats?rule=db-tunnel');
	window.dispatchEvent(new PopStateEvent('popstate'));
	flushSync();
	await tick();
	expect(button('Collapse: db-tunnel')!.getAttribute('aria-expanded')).toBe('true');
	expect(document.activeElement).toBe(button('Collapse: db-tunnel'));
	expect(requested('GET /apis/configs/rules')).toBe(1);
});

test('rules named like Object.prototype members expand and focus from ?rule= once their row exists, also when the config arrives late', async () => {
	const listen = (port: number) => ({ host: '127.0.0.1', port });
	rules.push(
		{ name: 'toString', listen: listen(18101), forward: {} },
		{ name: '__proto__', listen: listen(18102), forward: {} },
		{ name: 'constructor', listen: listen(18103), forward: {} }
	);
	let release!: () => void;
	delay.set('GET /apis/configs/rules', new Promise<void>((resolve) => (release = resolve)));
	await render('#/stats?rule=toString');
	// Only the snapshot's rules are rows so far: nothing to focus yet, nothing thrown.
	expect(rows().map((row) => row.dataset.rule)).toEqual(['office', 'mirror', 'db-tunnel']);
	expect(document.activeElement).toBe(document.body);

	release();
	await settle();
	expect(rows().map((row) => row.dataset.rule)).toEqual([
		'office',
		'mirror',
		'db-tunnel',
		'lab',
		'toString',
		'__proto__',
		'constructor'
	]);
	const toggle = button('Collapse: toString')!;
	expect(toggle.getAttribute('aria-expanded')).toBe('true');
	expect(document.activeElement).toBe(toggle);
	expect(button('Expand: __proto__')!.getAttribute('aria-expanded')).toBe('false');
	expect(button('Expand: constructor')!.getAttribute('aria-expanded')).toBe('false');

	// Focused once: a poll leaves focus where the user put it.
	const link = target.querySelector<HTMLAnchorElement>('main a[href="#/stats?rule=__proto__"]')!;
	link.focus();
	await poll();
	expect(document.activeElement).toBe(link);

	// Query-only navigation and Back/Forward to the other two names.
	click(link);
	await settle();
	await tick();
	expect(location.hash).toBe('#/stats?rule=__proto__');
	expect(button('Collapse: __proto__')!.getAttribute('aria-expanded')).toBe('true');
	expect(document.activeElement).toBe(button('Collapse: __proto__'));
	expect(button('Collapse: toString')!.getAttribute('aria-expanded')).toBe('true');

	history.pushState({ jumpwayHistoryIndex: 2 }, '', '/#/stats?rule=constructor');
	window.dispatchEvent(new PopStateEvent('popstate'));
	flushSync();
	await tick();
	expect(document.activeElement).toBe(button('Collapse: constructor'));
	await poll();
	expect(document.activeElement).toBe(button('Collapse: constructor'));
	expect(requested('GET /apis/configs/rules')).toBe(1);
});

test('an unknown ?rule= and a rule missing from the runtime status render without errors', async () => {
	await render('#/stats?rule=ghost');
	expect(rows().map((row) => row.dataset.rule)).toEqual(['office', 'mirror', 'db-tunnel', 'lab']);
	expect(target.querySelector('main [role="alert"]')).toBeNull();
	// The snapshot may name a rule the config no longer has: it is listed from the snapshot.
	snapshot.rules!.push({
		name: 'orphan',
		stats: snapshot.rules![1].stats,
		listen: null,
		forward: null,
		targets: null,
		connections: null,
		targets_evicted: 0
	});
	await poll();
	const orphan = rows().find((row) => row.dataset.rule === 'orphan')!;
	expect(orphan.querySelector('[data-state]')?.getAttribute('data-state')).toBe('unknown');
	expect(compact(orphan.querySelector('[data-address]'))).toBe('\u2014');
});

test('a hop listing one URL in two slots shows both: the server keeps a slot per configured URL', async () => {
	// ssh://u:a@h and ssh://u:b@h on one hop both read ssh://u:xxxxx@h once the password is hidden.
	const office = snapshot.rules![0];
	const hop = office.forward!.find((entry) => entry.urls?.length)!;
	hop.urls = [hop.urls![0], { ...hop.urls![0] }, ...hop.urls!.slice(1)];
	await render('#/stats?rule=office');
	const slots = [...(office.listen ?? []), ...(office.forward ?? [])].flatMap(
		(entry) => entry.urls ?? []
	);
	expect(target.querySelectorAll('main [data-url]')).toHaveLength(slots.length);
});

test('an expanded rule lists its targets most recently active first with their hop and counters, notes dropped targets only when there are any, and caps the list at 20', async () => {
	await render('#/stats');
	const office = rows()[0];
	click(button('Expand: office', office)!);
	const details = detailsOf(button('Collapse: office', office)!);
	const stage = details.querySelector('[data-stage="target"]')!;
	// Dropped targets: the hint and its definition.
	const evicted = stage.querySelector('[data-evicted]')!;
	expect(compact(evicted)).toBe('3 older targets were dropped from this list');
	expect(helpText('About Targets', stage)).toContain('at most 1000 targets');
	expect(helpText('About Targets', stage)).toContain('stays in the rule totals');
	// The list: cdn (newest) first, the never-active 10.1.2.3 last; each with its own band.
	const items = Array.from(stage.querySelectorAll('[data-targets] > [data-target]'));
	expect(items.map((item) => compact(item.querySelector('[data-target-address]')))).toEqual([
		'cdn.example.net:443',
		'example.com:443',
		'10.1.2.3:8080'
	]);
	// Each target names its transport: the cdn is reached over QUIC.
	expect(items.map((item) => item.querySelector('[data-network]')?.textContent?.trim())).toEqual([
		'UDP',
		'TCP',
		'TCP'
	]);
	expect(compact(stage.querySelector('[data-network-counts]'))).toBe('TCP 2 · UDP 1');
	expect(items.map((item) => compact(item.querySelector('[data-via]')))).toEqual([
		'via ssh://bastion-2.example:22',
		'via ssh://bastion.example:22',
		null
	]);
	items[1].querySelector('[data-via] [data-proxy-ref]')!.dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(tooltipText()).toBe('ssh://xxxxx@bastion.example:22');
	expect(details.innerHTML).not.toContain('ops@');
	expect(traffic(items[0])).toEqual([
		'0 B/s',
		'0 B/s',
		'1.9 MB',
		'\u2014',
		'0 B/s',
		'0 B/s',
		'38.1 MB',
		'\u2014'
	]);
	expect(compact(items[0].querySelector('[data-connections] dd'))).toBe('1 / 30');
	expect(compact(items[0].querySelector('[data-latency] dd'))).toBe('22.0 ms / 24.5 ms');
	expect(compact(items[0].querySelector('[data-failures] dd'))).toBe('0 / 30');
	expect(compact(items[1].querySelector('[data-failures] dd'))).toBe('2 / 80');
	// Compact bands: no help tips of their own.
	expect(stage.querySelectorAll('[data-target] [data-help]')).toHaveLength(0);
	expect(stage.querySelector('[data-targets-more]')).toBeNull();

	// mirror has nothing dropped: no hint; its single target is listed.
	click(button('Expand: mirror')!);
	const mirror = detailsOf(button('Collapse: mirror')!).querySelector('[data-stage="target"]')!;
	expect(mirror.querySelector('[data-evicted]')).toBeNull();
	expect(
		Array.from(mirror.querySelectorAll('[data-target] [data-target-address]')).map(compact)
	).toEqual(['10.0.0.5:5432']);

	// 25 targets on the next poll: 20 listed, the note says so; the hint follows the count.
	const template = snapshot.rules![0].targets![0];
	snapshot.rules![0].targets = Array.from({ length: 25 }, (_, index) => ({
		...structuredClone(template),
		address: `10.9.0.${index}:443`,
		stats: statsOf({
			last_active: new Date(NOW - (25 - index) * 60_000).toISOString()
		})
	}));
	snapshot.rules![0].targets_evicted = 1;
	await poll();
	const listed = Array.from(stage.querySelectorAll('[data-target] [data-target-address]')).map(
		compact
	);
	expect(listed).toHaveLength(20);
	expect(listed[0]).toBe('10.9.0.24:443');
	expect(listed[19]).toBe('10.9.0.5:443');
	expect(compact(stage.querySelector('[data-targets-more]'))).toBe('Showing 20 of 25 targets');
	expect(compact(stage.querySelector('[data-evicted]'))).toBe(
		'1 older targets were dropped from this list'
	);
	expect(stage.textContent).toContain('25 distinct targets');
	snapshot.rules![0].targets_evicted = 0;
	await poll();
	expect(stage.querySelector('[data-evicted]')).toBeNull();
});

test('#/stats has a search box and sort controls: the search narrows the rows by name, address or target and reports the count; sorting reorders by a counter and the direction button flips it', async () => {
	await render('#/stats');
	expect(ruleNames()).toEqual(['office', 'mirror', 'db-tunnel', 'lab']);
	expect(target.querySelector('[data-rule-count]')).toBeNull();
	const search = searchBox();
	expect(search.getAttribute('aria-label')).toBe('Search');
	input(search, '1809');
	expect(ruleNames()).toEqual(['office', 'mirror', 'db-tunnel']);
	expect(compact(target.querySelector('[data-rule-count]'))).toBe('3 of 4 rules');
	input(search, 'tun');
	expect(ruleNames()).toEqual(['db-tunnel']);
	expect(compact(target.querySelector('[data-rule-count]'))).toBe('1 of 4 rules');
	// The forward target is searched too.
	input(search, '5432');
	expect(ruleNames()).toEqual(['mirror', 'db-tunnel']);
	input(search, 'zzz');
	expect(ruleNames()).toEqual([]);
	expect(target.querySelector('main')?.textContent).toContain('No matches');
	expect(target.querySelector('main')?.textContent).not.toContain('No rules yet.');
	expect(compact(target.querySelector('[data-rule-count]'))).toBe('0 of 4 rules');
	click(button('Clear search'));
	expect(search.value).toBe('');
	expect(ruleNames()).toEqual(['office', 'mirror', 'db-tunnel', 'lab']);
	expect(target.querySelector('[data-rule-count]')).toBeNull();

	// Sorting: configured order by default; a counter reorders; the button flips.
	const sortBy = sortSelect();
	expect(sortBy.value).toBe('configured');
	expect(Array.from(sortBy.options).map((option) => option.value)).toEqual([
		'configured',
		'name',
		'rate_down',
		'rate_up',
		'peak_rate_down',
		'peak_rate_up',
		'down',
		'up',
		'last_down',
		'last_up',
		'active',
		'dial_failures'
	]);
	expect(Array.from(sortBy.options).map((option) => option.textContent)).toEqual([
		'Configured order',
		'Rule',
		'Download \u00b7 now',
		'Upload \u00b7 now',
		'Download \u00b7 peak',
		'Upload \u00b7 peak',
		'Download \u00b7 total',
		'Upload \u00b7 total',
		'Download \u00b7 last',
		'Upload \u00b7 last',
		'Connections',
		'Failures'
	]);
	const direction = button('Ascending')!;
	input(sortBy, 'down');
	expect(ruleNames()).toEqual(['db-tunnel', 'lab', 'mirror', 'office']);
	click(direction);
	expect(direction.getAttribute('aria-label')).toBe('Descending');
	expect(ruleNames()).toEqual(['office', 'mirror', 'db-tunnel', 'lab']);
	input(sortBy, 'dial_failures');
	expect(ruleNames()).toEqual(['db-tunnel', 'office', 'mirror', 'lab']);
	input(sortBy, 'name');
	expect(ruleNames()).toEqual(['office', 'mirror', 'lab', 'db-tunnel']);
	input(sortBy, 'configured');
	expect(ruleNames()).toEqual(['lab', 'db-tunnel', 'mirror', 'office']);
	click(direction);
	expect(ruleNames()).toEqual(['office', 'mirror', 'db-tunnel', 'lab']);

	// A poll that moves a focused row keeps its element, expansion and focus.
	input(sortBy, 'down');
	click(direction);
	expect(ruleNames()).toEqual(['office', 'mirror', 'db-tunnel', 'lab']);
	const mirror = rows()[1];
	click(button('Expand: mirror', mirror)!);
	const toggle = button('Collapse: mirror', mirror)!;
	toggle.focus();
	snapshot.rules![1].stats.down = 500_000_000;
	await poll();
	expect(ruleNames()).toEqual(['mirror', 'office', 'db-tunnel', 'lab']);
	expect(rows()[0]).toBe(mirror);
	expect(toggle.getAttribute('aria-expanded')).toBe('true');
	expect(document.activeElement).toBe(toggle);
	// The search applies on top of the sort.
	input(search, 'o');
	expect(ruleNames()).toEqual(['mirror', 'office']);
});
