import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import {
	SECRET,
	rulesFixture,
	snapshotFixture,
	statusFixture,
	summaryOf
} from '../e2e/fixtures/api';
import App from './App.svelte';
import { i18n } from './lib/i18n.svelte';
import { stats, statsSummary } from './lib/stats.svelte';
import { status } from './lib/status.svelte';
import { toasts } from './lib/toast.svelte';
import { click, json, settle, stubMobile } from './test/libHarness';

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

test('the sidebar clamps a long runtime error to three lines until it is clicked open; a new error starts clamped', async () => {
	let reported = statusFixture.error;
	stubApi({ '/apis/configs/status': () => json({ ...statusFixture, error: reported }) });
	render();
	await settle();
	const runtime = target.querySelector('aside [data-state]')!.parentElement!;
	const error = runtime.querySelector<HTMLButtonElement>('[data-runtime-error]')!;
	expect(error.tagName).toBe('BUTTON');
	expect(error.getAttribute('aria-expanded')).toBe('false');
	expect(error.classList.contains('line-clamp-3')).toBe(true);
	// The whole redacted text stays in the DOM; the clamp is visual only.
	expect(error.textContent).toContain(
		'invalid proxy URL "socks5://xxxxx@host:bad": parse "socks5://xxxxx@host:bad": invalid port ":bad" after host (e.g. socks5://host:1080)'
	);
	expect(error.textContent).not.toContain(SECRET);
	error.focus();
	click(error);
	flushSync();
	expect(error.getAttribute('aria-expanded')).toBe('true');
	expect(error.classList.contains('line-clamp-3')).toBe(false);
	expect(document.activeElement).toBe(error);
	click(error);
	flushSync();
	expect(error.getAttribute('aria-expanded')).toBe('false');
	expect(error.classList.contains('line-clamp-3')).toBe(true);

	click(error);
	flushSync();
	expect(error.getAttribute('aria-expanded')).toBe('true');
	reported = 'reload failed: boom';
	void status.refresh();
	await settle();
	flushSync();
	expect(error.isConnected).toBe(true);
	expect(error.textContent?.trim()).toBe('reload failed: boom');
	expect(error.getAttribute('aria-expanded')).toBe('false');
	expect(error.classList.contains('line-clamp-3')).toBe(true);
});

test('sidebar links navigate in place and stats polling follows the page', async () => {
	render();
	await settle();
	// The overview shows the rules' totals alone.
	expect(statsSummary.active).toBe(true);
	expect(stats.active).toBe(false);
	click(target.querySelector('nav a[href="#/yaml"]')!);
	await settle();
	expect(location.hash).toBe('#/yaml');
	expect(target.querySelector('h1')?.textContent).toBe('Config File');
	expect(statsSummary.active).toBe(false);
	click(target.querySelector('nav a[href="#/connections"]')!);
	await settle();
	expect(stats.active).toBe(true);
	expect(statsSummary.active).toBe(false);
	click(target.querySelector('nav a[href="#/"]')!);
	await settle();
	expect(target.querySelector('h1')?.textContent).toBe('Rules');
	expect(statsSummary.active).toBe(true);
	expect(stats.active).toBe(false);
});

const NAV_LABELS = [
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
];
const navLinks = () => Array.from(target.querySelectorAll('aside nav a'));
const sidebarToggle = () =>
	target.querySelector<HTMLButtonElement>('aside button[aria-controls="sidebar"]')!;

test('the desktop sidebar collapses to an icon rail that keeps every control reachable, and the choice survives a reload', async () => {
	render();
	await settle();
	expect(target.querySelector('aside')?.id).toBe('sidebar');
	const toggle = sidebarToggle();
	expect(toggle.getAttribute('aria-label')).toBe('Collapse sidebar');
	expect(toggle.getAttribute('aria-expanded')).toBe('true');
	expect(navLinks().map((a) => a.textContent?.trim())).toEqual(NAV_LABELS);

	toggle.focus();
	click(toggle);
	flushSync();
	expect(sidebarToggle()).toBe(toggle);
	expect(document.activeElement).toBe(toggle);
	expect(toggle.getAttribute('aria-label')).toBe('Expand sidebar');
	expect(toggle.getAttribute('aria-expanded')).toBe('false');
	expect(localStorage.getItem('jumpway.sidebarCollapsed')).toBe('true');
	// Icon links: the name moves into aria-label, nothing visible is left to clip.
	expect(navLinks().map((a) => a.getAttribute('aria-label'))).toEqual(NAV_LABELS);
	expect(navLinks().map((a) => a.textContent?.trim())).toEqual(NAV_LABELS.map(() => ''));
	expect(navLinks().every((a) => a.querySelector('svg') !== null)).toBe(true);
	expect(target.querySelector('aside nav a[aria-current="page"]')?.getAttribute('href')).toBe('#/');
	// The brand keeps its bitmap and its name, not a cropped word.
	const brand = target.querySelector('aside a[href="#/"]')!;
	expect(brand.querySelector('img')).not.toBeNull();
	expect(brand.textContent?.trim()).toBe('');
	expect(brand.getAttribute('aria-label')).toBe('JumpWay');
	// The runtime shrinks to a dot whose name, address and error stay readable.
	const runtime = target.querySelector<HTMLButtonElement>('aside [data-state]')!;
	expect(runtime.tagName).toBe('BUTTON');
	expect(runtime.getAttribute('data-state')).toBe('running');
	expect(runtime.getAttribute('aria-label')).toBe('Runtime: Running');
	const details = document.getElementById(runtime.getAttribute('aria-describedby')!)!;
	expect(details.textContent).toContain('127.0.0.1:1088');
	expect(details.textContent).toContain('invalid proxy URL "socks5://xxxxx@host:bad"');
	expect(target.innerHTML).not.toContain(SECRET);
	// The theme lives behind a Preferences button; the resources stay icon links.
	const preferences = target.querySelector<HTMLButtonElement>(
		'aside button[aria-label="Preferences"]'
	)!;
	const menu = document.getElementById(preferences.getAttribute('popovertarget')!)!;
	expect(menu.getAttribute('popover')).toBe('auto');
	expect(preferences.getAttribute('aria-controls')).toBe(menu.id);
	expect(preferences.getAttribute('aria-expanded')).toBe('false');
	expect(
		Array.from(menu.querySelectorAll('[role="group"]')).map((group) =>
			group.getAttribute('aria-label')
		)
	).toEqual(['Theme']);
	expect(
		menu.querySelector('[role="group"][aria-label="Theme"] [aria-label="Dark"]')
	).not.toBeNull();
	expect(
		Array.from(target.querySelectorAll('aside [aria-label="Resources"] a')).map((a) =>
			a.getAttribute('aria-label')
		)
	).toEqual(['Prometheus metrics', 'API docs', 'pprof', 'GitHub']);
	click(menu.querySelector('[aria-label="Dark"]')!);
	flushSync();
	expect(document.documentElement.dataset.theme).toBe('dark');
	// In another language the rail names its entries in it.
	i18n.setLanguage('zh');
	flushSync();
	expect(navLinks().map((a) => a.getAttribute('aria-label'))).toEqual([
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
	expect(toggle.getAttribute('aria-label')).toBe('\u5c55\u5f00\u4fa7\u8fb9\u680f');
	expect(runtime.getAttribute('aria-label')).toBe('\u8fd0\u884c\u72b6\u6001: \u8fd0\u884c\u4e2d');
	i18n.setLanguage('en');
	flushSync();
	expect(toggle.getAttribute('aria-label')).toBe('Expand sidebar');

	// The rail is remembered across a reload; the compact runtime expands it again.
	teardown();
	render();
	await settle();
	expect(sidebarToggle().getAttribute('aria-expanded')).toBe('false');
	expect(navLinks().map((a) => a.textContent?.trim())).toEqual(NAV_LABELS.map(() => ''));
	click(target.querySelector('aside [data-state]')!);
	flushSync();
	expect(sidebarToggle().getAttribute('aria-expanded')).toBe('true');
	expect(navLinks().map((a) => a.textContent?.trim())).toEqual(NAV_LABELS);
	expect(navLinks().map((a) => a.getAttribute('aria-label'))).toEqual(NAV_LABELS.map(() => null));
	expect(target.querySelector('aside [data-state]')?.tagName).toBe('P');
	expect(target.querySelector('aside button[aria-label="Preferences"]')).toBeNull();
	expect(localStorage.getItem('jumpway.sidebarCollapsed')).toBe('false');
});

test('the sidebar toggle is the last control, after the resource links at the foot of the sidebar, in both widths', async () => {
	render();
	await settle();
	const placement = () => {
		const aside = target.querySelector('aside')!;
		const toggle = sidebarToggle();
		const resources = aside.querySelector('ul[aria-label="Resources"]')!;
		return {
			afterResources: Boolean(
				resources.compareDocumentPosition(toggle) & Node.DOCUMENT_POSITION_FOLLOWING
			),
			sameRow: toggle.parentElement === resources.parentElement,
			headerButtons: aside.firstElementChild!.querySelectorAll('button').length,
			last: Array.from(aside.querySelectorAll('a, button')).at(-1) === toggle
		};
	};
	const expected = { afterResources: true, sameRow: true, headerButtons: 0, last: true };
	expect(placement()).toEqual(expected);
	click(sidebarToggle());
	flushSync();
	expect(sidebarToggle().getAttribute('aria-expanded')).toBe('false');
	expect(placement()).toEqual(expected);
});

test('a denied storage neither blocks collapsing nor breaks the start-up read; the drawer ignores the rail choice', async () => {
	vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
		throw new Error('denied');
	});
	vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
		throw new Error('denied');
	});
	render();
	expect(sidebarToggle().getAttribute('aria-expanded')).toBe('true');
	click(sidebarToggle());
	flushSync();
	expect(sidebarToggle().getAttribute('aria-expanded')).toBe('false');
	expect(navLinks().map((a) => a.textContent?.trim())).toEqual(NAV_LABELS.map(() => ''));
	teardown();
	vi.restoreAllMocks();

	localStorage.setItem('jumpway.sidebarCollapsed', 'true');
	stubMobile();
	render();
	expect(target.querySelector('aside')).toBeNull();
	click(target.querySelector('header button[aria-expanded]')!);
	flushSync();
	const drawer = target.querySelector<HTMLDialogElement>('dialog#navigation-drawer')!;
	expect(Array.from(drawer.querySelectorAll('nav a')).map((a) => a.textContent?.trim())).toEqual(
		NAV_LABELS
	);
	expect(drawer.querySelector('[aria-label="English"]')).toBeNull();
	expect(drawer.querySelector('[aria-label="Dark"]')).not.toBeNull();
	expect(drawer.querySelector('[aria-label="Preferences"]')).toBeNull();
	expect(drawer.querySelector('[aria-controls="sidebar"]')).toBeNull();
});
