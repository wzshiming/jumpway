import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import {
	LEAKY_SSH_URL,
	LEAKY_URL,
	SECRET,
	rulesFixture,
	snapshotFixture,
	snapshotTotals,
	statusFixture,
	summaryOf
} from '../e2e/fixtures/api';
import App from './App.svelte';
import { formatCount, formatShortTime } from './lib/format';
import { sumStats } from './lib/hosts';
import { stats, statsSummary } from './lib/stats.svelte';
import { status } from './lib/status.svelte';
import { toasts } from './lib/toast.svelte';
import { list } from './lib/list';
import { click, json, settle } from './test/libHarness';

let target: HTMLElement;
let app: ReturnType<typeof mount> | null = null;
let requests: string[];

function stubApi(overrides: Record<string, () => Response | Promise<Response>> = {}) {
	requests = [];
	vi.stubGlobal(
		'fetch',
		vi.fn((url: string) => {
			requests.push(url);
			const override = overrides[url];
			if (override) return Promise.resolve().then(override);
			switch (url) {
				case '/apis/configs/status':
					return Promise.resolve(json(statusFixture));
				case '/apis/configs/rules':
					return Promise.resolve(json(rulesFixture));
				case '/apis/stats':
					return Promise.resolve(json(snapshotFixture));
				case '/apis/stats/summary':
					return Promise.resolve(json(summaryOf(snapshotFixture)));
			}
			return Promise.resolve(new Response('not found', { status: 404 }));
		})
	);
}

function render() {
	target = document.body.appendChild(document.createElement('div'));
	app = mount(App, { target });
	flushSync();
}

function teardown() {
	if (app) unmount(app);
	app = null;
	target?.remove();
}

beforeEach(() => {
	vi.useFakeTimers();
	history.replaceState(null, '', '/');
	stubApi();
});

afterEach(() => {
	teardown();
	toasts.clear();
	vi.useRealTimers();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
	localStorage.clear();
	document.documentElement.removeAttribute('data-theme');
	document.documentElement.lang = 'en';
	document.body.innerHTML = '';
});

test('renders the brand with the bundled icon asset and one link per top-level route', () => {
	render();
	const brand = target.querySelector('a[href="#/"] img');
	expect(brand?.getAttribute('src')).toMatch(/icon/);
	expect(target.textContent).toContain('JumpWay');
	const links = Array.from(target.querySelectorAll('nav a')).map((a) => a.getAttribute('href'));
	expect(links).toEqual([
		'#/',
		'#/nodes',
		'#/lists',
		'#/connections',
		'#/stats',
		'#/hosts',
		'#/targets',
		'#/processes',
		'#/latency',
		'#/bandwidth',
		'#/exits',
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
		'#/settings/authorization',
		'#/yaml'
	]);
	// The labels say what each page is for, not what it is made of.
	expect(Array.from(target.querySelectorAll('nav a')).map((a) => a.textContent?.trim())).toEqual([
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
	expect(target.querySelector('nav a[aria-current="page"]')?.getAttribute('href')).toBe('#/');
	// Every settings section is an entry of its own, marked as one with data-nav-section.
	expect(target.querySelectorAll('nav a[data-nav-section]')).toHaveLength(14);
});

test('polls the runtime status while mounted and stops on unmount', async () => {
	render();
	expect(requests).toContain('/apis/configs/status');
	await settle();
	expect(target.textContent).toContain('Running');
	expect(target.textContent).toContain('127.0.0.1:1088');
	expect(status.active).toBe(true);
	teardown();
	expect(status.active).toBe(false);
});

test('the overview shows KPIs and one card per configured rule from status, rules and stats', async () => {
	render();
	await settle();
	expect(requests).toContain('/apis/configs/rules');
	// The rules' totals are all the overview shows: it does not read their targets and connections.
	expect(requests).toContain('/apis/stats/summary');
	expect(requests).not.toContain('/apis/stats');
	const kpi = (name: string) => target.querySelector(`[data-kpi="${name}"]`)?.textContent?.trim();
	expect(kpi('rules')).toBe('2 Running');
	expect(kpi('rule-states')?.replace(/\s+/g, ' ')).toBe('4 configured · 1 Retrying · 1 Disabled');
	expect(kpi('active')).toBe(String(snapshotTotals.active));
	const total = sumStats(list(snapshotFixture.rules).map((rule) => rule.stats)).total;
	expect(kpi('connections-total')?.replace(/\s+/g, ' ')).toBe(
		`${formatCount(total)} total · since ${formatShortTime(snapshotFixture.since)}`
	);
	// The direction arrows carry their names for assistive technology.
	expect(kpi('rate')?.replace(/\s+/g, ' ')).toBe(
		`Upload ${snapshotTotals.rateUp} Download ${snapshotTotals.rateDown}`
	);
	expect(kpi('total')?.replace(/\s+/g, ' ')).toBe(
		`Upload ${snapshotTotals.up} Download ${snapshotTotals.down}`
	);

	const cards = Array.from(target.querySelectorAll('article'));
	expect(cards.map((card) => card.querySelector('a')?.textContent?.trim())).toEqual([
		'office',
		'mirror',
		'db-tunnel',
		'lab'
	]);
	const chips = cards.map((card) => card.querySelector('[data-state]')?.getAttribute('data-state'));
	expect(chips).toEqual(['running', 'running', 'retrying', 'disabled']);
	const office = cards[0].textContent!.replace(/\s+/g, ' ');
	expect(office).toContain('127.0.0.1:18097');
	expect(office).toContain('bastion.example ssh +1');
	expect(office).toContain('12.0 KB/s');
	expect(office).toContain('1.0 MB/s');
	expect(cards[1].textContent).toContain('10.0.0.5:5432');
	expect(cards[2].textContent).toContain('Retrying (3)');
	expect(cards[2].textContent).toContain('connection refused');
	expect(cards[2].textContent!.replace(/\s+/g, ' ')).toContain('edge.example ssh');
	expect(cards[0].querySelector('a[href="#/rules/office"]')).not.toBeNull();
	expect(cards[0].querySelector('a[href="#/stats?rule=office"]')).not.toBeNull();
	expect(statsSummary.active).toBe(true);
});

test('runtime and rule errors show proxy URLs with their credentials masked, nowhere in the DOM', async () => {
	stubApi({
		'/apis/configs/rules': () =>
			new Response(`rules[0].forward.way[0]: invalid proxy URL "${LEAKY_URL}": bad`, {
				status: 400
			})
	});
	render();
	await settle();
	expect(statusFixture.error).toContain(SECRET);
	expect(statusFixture.rules?.[2].error).toContain(SECRET);
	const runtime = target.querySelector('aside [data-state]')!.parentElement!;
	expect(runtime.textContent).toContain(
		'invalid proxy URL "socks5://xxxxx@host:bad": parse "socks5://xxxxx@host:bad": invalid port ":bad" after host (e.g. socks5://host:1080)'
	);
	const banner = target.querySelector('main [role="alert"]')!;
	expect(banner.textContent).toContain('invalid proxy URL "socks5://xxxxx@host:bad": bad');
	expect(target.innerHTML).not.toContain(SECRET);
	expect(target.innerHTML).not.toContain('review-user');
	expect(target.innerHTML).not.toContain(LEAKY_URL);
	expect(target.innerHTML).not.toContain(LEAKY_SSH_URL);
	for (const element of target.querySelectorAll('[title]')) {
		expect(element.getAttribute('title')).not.toContain(SECRET);
	}
});

test('a rule card masks the credentials in its runtime error', async () => {
	render();
	await settle();
	const card = Array.from(target.querySelectorAll('article'))[2];
	expect(card.textContent).toContain(
		'listen through "ssh://xxxxx@edge.example:22": ssh: handshake failed'
	);
	expect(card.innerHTML).not.toContain(SECRET);
	expect(card.innerHTML).not.toContain('ops:');
});

test('a failed rule list shows an error banner whose retry reloads it', async () => {
	let failures = 1;
	stubApi({
		'/apis/configs/rules': () =>
			failures-- > 0 ? new Response('boom', { status: 500 }) : json(rulesFixture)
	});
	render();
	await settle();
	const banner = target.querySelector('main [role="alert"]');
	expect(banner?.textContent).toContain('boom');
	click(banner!.querySelector('button')!);
	await settle();
	expect(target.querySelector('main [role="alert"]')).toBeNull();
	expect(target.querySelectorAll('article')).toHaveLength(4);
});

test('settings does not poll stats; a retired address such as #/web-ui is an unknown one', async () => {
	history.replaceState(null, '', '/#/settings');
	render();
	await settle();
	expect(location.hash).toBe('#/settings');
	expect(target.querySelector('h1')?.textContent).toBe('Web UI');
	// #/settings opens its first section, which the sidebar marks as current.
	expect(document.title).toBe('Web UI \u00b7 JumpWay');
	expect(target.querySelector('nav a[aria-current="page"]')?.getAttribute('href')).toBe(
		'#/settings/web-ui'
	);
	expect(target.querySelectorAll('nav a[aria-current="page"]')).toHaveLength(1);
	expect(requests).not.toContain('/apis/stats');
	expect(requests).not.toContain('/apis/stats/summary');
	expect(stats.active).toBe(false);
	expect(statsSummary.active).toBe(false);
	teardown();
	history.replaceState(null, '', '/#/web-ui');
	render();
	await settle();
	expect(location.hash).toBe('#/');
	expect(target.querySelector('h1')?.textContent).toBe('Rules');
});

test('?lang=zh renders Chinese; the language is chosen under Settings, not in the sidebar', async () => {
	history.replaceState(null, '', '/?lang=zh#/');
	render();
	expect(document.documentElement.lang).toBe('zh-CN');
	expect(target.querySelector('h1')?.textContent).toBe('\u89c4\u5219');
	expect(Array.from(target.querySelectorAll('nav a')).map((a) => a.textContent?.trim())).toEqual([
		'\u89c4\u5219',
		'\u8282\u70b9',
		'\u5217\u8868',
		'\u6d3b\u52a8\u8fde\u63a5',
		'\u89c4\u5219\u6d41\u91cf',
		'\u4ee3\u7406\u670d\u52a1\u5668',
		'\u8bbf\u95ee\u76ee\u6807',
		'\u672c\u673a\u8fdb\u7a0b',
		'\u5ef6\u8fdf\u6d4b\u8bd5',
		'\u5e26\u5bbd\u6d4b\u8bd5',
		'\u51fa\u53e3\u68c0\u6d4b',
		'Web UI',
		'\u8bed\u8a00',
		'\u5f00\u673a\u542f\u52a8',
		'IP',
		'\u4e0d\u8d70\u4ee3\u7406',
		'\u7cfb\u7edf\u4ee3\u7406',
		'UDP',
		'DNS',
		'Fake IP',
		'\u900f\u660e\u4ee3\u7406',
		'\u517c\u5bb9',
		'IP \u5f52\u5c5e\u5730',
		'\u9ed8\u8ba4\u8bbe\u7f6e',
		'\u7ba1\u7406\u5458\u6388\u6743',
		'\u914d\u7f6e\u6587\u4ef6'
	]);
	expect(target.querySelector('aside [aria-label="English"]')).toBeNull();
	expect(target.querySelector('aside [aria-label="\u4e2d\u6587"]')).toBeNull();
	expect(
		Array.from(target.querySelectorAll('aside [role="group"]')).map((group) =>
			group.getAttribute('aria-label')
		)
	).toEqual(['\u4e3b\u9898']);
});

test('the theme switch stamps data-theme and persists', () => {
	render();
	click(target.querySelector('[aria-label="Dark"]')!);
	flushSync();
	expect(document.documentElement.dataset.theme).toBe('dark');
	expect(localStorage.getItem('jumpway.theme')).toBe('dark');
	expect(target.querySelector('[aria-label="Dark"]')?.getAttribute('aria-pressed')).toBe('true');
	expect(target.querySelector('a[href="#/"] img')?.getAttribute('src')).toMatch(/icon_white/);
});

test('an unreachable backend shows the recovery banner until a retry succeeds', async () => {
	let down = true;
	stubApi({
		'/apis/configs/status': () =>
			down ? Promise.reject(new TypeError('Failed to fetch')) : json(statusFixture)
	});
	render();
	await settle();
	const banner = target.querySelector('main [role="alert"]')!;
	expect(banner.textContent).toContain('Cannot reach JumpWay.');
	expect(banner.textContent).toContain('Edit Config');
	expect(target.querySelector('[data-state="unknown"]')).not.toBeNull();
	down = false;
	click(banner.querySelector('button')!);
	await settle();
	expect(target.querySelector('main [role="alert"]')).toBeNull();
	expect(target.textContent).toContain('Running');
});
