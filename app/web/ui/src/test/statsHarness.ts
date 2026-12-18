import { flushSync } from 'svelte';
import { expect, vi } from 'vitest';
import { rulesFixture, snapshotFixture, statusFixture, summaryOf } from '../../e2e/fixtures/api';
import { configuredRules } from '../lib/configuredRules.svelte';
import { i18n } from '../lib/i18n.svelte';
import { toasts } from '../lib/toast.svelte';
import { DIRECTIONS, TRAFFIC_METRICS } from '../lib/traffic';
import { trend } from '../lib/trend.svelte';
import type { Rule, Snapshot, Status } from '../lib/types';

// Shared helpers of the routes/stats-*.test.ts and routes/inspect.test.ts files: Statistics,
// Hosts and Connections mounted in jsdom against an in-memory /apis stub whose snapshot the tests
// mutate between polls.

export interface Call {
	method: string;
	url: string;
}

// What the /apis stub answers from; the tests mutate it in place.
export interface ApiState {
	calls: Call[];
	snapshot: Snapshot;
	rules: Rule[];
	status: Status;
	// `${method} ${url}` → 400 text.
	fail: Map<string, string>;
	// `${method} ${url}` that fail at the network level.
	down: Set<string>;
	// `${method} ${url}` whose next answer waits for the promise.
	delay: Map<string, Promise<void>>;
}

export const NOW = Date.parse('2026-09-19T09:00:00Z');

export const json = (body: unknown) =>
	new Response(JSON.stringify(body), {
		status: 200,
		headers: { 'Content-Type': 'application/json' }
	});
export const text = (status: number, body: string) => new Response(body, { status });

// Stubs fetch with the /apis fake over fresh fixtures and returns its state.
export function stubApi(): ApiState {
	const state: ApiState = {
		calls: [],
		snapshot: structuredClone(snapshotFixture),
		rules: structuredClone(rulesFixture),
		status: structuredClone(statusFixture),
		fail: new Map(),
		down: new Set(),
		delay: new Map()
	};
	const { calls, fail, down, delay } = state;
	vi.stubGlobal(
		'fetch',
		vi.fn(async (url: string, init?: RequestInit) => {
			const method = init?.method ?? 'GET';
			calls.push({ method, url });
			const entry = `${method} ${url}`;
			if (down.has(entry)) throw new TypeError('Failed to fetch');
			const held = delay.get(entry);
			if (held) {
				delay.delete(entry);
				await held;
			}
			const injected = fail.get(entry);
			if (injected !== undefined) return text(400, injected);
			if (url === '/apis/configs/status') return json(state.status);
			if (url === '/apis/configs/rules') return json(state.rules);
			if (url === '/apis/stats') {
				if (method === 'GET') return json(state.snapshot);
				return json(null);
			}
			if (url === '/apis/stats/summary') return json(summaryOf(state.snapshot));
			const match = /^\/apis\/stats\/connections\/(\d+)$/.exec(url);
			if (match && method === 'DELETE') {
				const id = Number(match[1]);
				for (const rule of state.snapshot.rules ?? []) {
					const index = rule.connections?.findIndex((connection) => connection.id === id) ?? -1;
					if (index >= 0) {
						rule.connections!.splice(index, 1);
						return json(null);
					}
				}
				return text(400, `connection ${id} not found`);
			}
			return text(404, 'not found');
		})
	);
	return state;
}

// The global half of each file's afterEach, run once the app is unmounted.
export function resetGlobals() {
	toasts.clear();
	trend.reset();
	configuredRules.reset();
	vi.useRealTimers();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
	localStorage.clear();
	document.body.innerHTML = '';
	history.replaceState(null, '', '/');
}

export const settle = () => vi.advanceTimersByTimeAsync(0);
export const poll = () => vi.advanceTimersByTimeAsync(1_000);
export const compact = (element: Element | null | undefined) =>
	element?.textContent?.replace(/\s+/g, ' ').trim() ?? null;

export const click = (element: Element | null | undefined) => {
	if (!element) throw new Error('missing element');
	element.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 }));
	flushSync();
};

// The eight traffic counters in canonical order (upload first), read from the first band under
// the element whatever the band's own reading order.
export const TRAFFIC_KEYS = DIRECTIONS.flatMap((direction) =>
	TRAFFIC_METRICS.map((metric) => direction[metric])
);
export const traffic = (root: Element | null | undefined) =>
	TRAFFIC_KEYS.map((key) => compact(root?.querySelector(`[data-traffic] [data-metric="${key}"]`)));
// One band as its metric columns: each column names its counter and holds the upload value
// above the download value.
export const columnsOf = (band: Element) =>
	Array.from(band.querySelectorAll<HTMLElement>('[data-column]')).map((column) => [
		column.dataset.column,
		Array.from(column.querySelectorAll<HTMLElement>('[data-metric]')).map(
			(element) => element.dataset.metric
		)
	]);
export const METRIC_COLUMNS = TRAFFIC_METRICS.map((metric) => [
	metric,
	DIRECTIONS.map((direction) => direction[metric])
]);
// The expanded content a toggle controls.
export const detailsOf = (toggle: Element) =>
	document.getElementById(toggle.getAttribute('aria-controls')!)!;
// The first detail band under an element (an item's own band, never a nested hop's).
export const bandOf = (root: Element) => root.querySelector('[data-traffic]')!;
export const labels = (root: Element) => Array.from(root.querySelectorAll('dt')).map(compact);
// The metrics an item shows outside its expanded content, keyed by counter.
export const ownMetricsOf = (item: Element) => {
	const controls = item.querySelector('[data-header-toggle]')?.getAttribute('aria-controls');
	const expanded = controls ? document.getElementById(controls) : null;
	return Object.fromEntries(
		Array.from(item.querySelectorAll<HTMLElement>('[data-metric]'))
			.filter((element) => !expanded?.contains(element))
			.map((element) => [element.dataset.metric, compact(element)])
	);
};
// The metrics of one item, keyed by counter.
export const metricsOf = (root: Element) =>
	Object.fromEntries(
		Array.from(root.querySelectorAll<HTMLElement>('[data-metric]')).map((element) => [
			element.dataset.metric,
			compact(element)
		])
	);
export const FOUR_LABELS = ['now', 'peak', 'total', 'last'];

export const loadingAnnounced = (root: ParentNode) =>
	Array.from(root.querySelectorAll('.sr-only')).some(
		(element) => element.textContent?.trim() === 'Loading...'
	);
export const LIST_PAGES = [
	['#/stats', 'Statistics', 'article[data-rule]'],
	['#/hosts', 'Hosts', 'article[data-host]'],
	['#/connections', 'Connections', 'article[data-connection]']
] as const;

export const OFFICE_METRICS = {
	rate_up: '12.0 KB/s',
	peak_rate_up: '64.0 KB/s',
	up: '5.0 MB',
	last_up: '—',
	rate_down: '1.0 MB/s',
	peak_rate_down: '4.0 MB/s',
	down: '100.0 MB',
	last_down: '—'
};

export const CURL_METRICS = {
	rate_up: '1.0 KB/s',
	peak_rate_up: '4.0 KB/s',
	up: '12.0 KB',
	last_up: '3 s ago',
	rate_down: '512.0 KB/s',
	peak_rate_down: '1.0 MB/s',
	down: '1.0 MB',
	last_down: '2 s ago'
};

export const CURL_PATH =
	'this machine → ssh://bastion.example:22 → socks5://hop-a.example:1080 → example.com:443';
export const CHROME_PATH =
	'this machine → ssh://bastion-2.example:22 (reused) → Hop 1 (reused) → cdn.example.net:443';

export const helpNames = (root: ParentNode) =>
	Array.from(root.querySelectorAll('[data-help]')).map((element) =>
		element.getAttribute('aria-label')
	);
export const escape = () => {
	document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
	flushSync();
};

export const input = (element: HTMLInputElement | HTMLSelectElement, value: string) => {
	element.value = value;
	element.dispatchEvent(
		new Event(element instanceof HTMLSelectElement ? 'change' : 'input', { bubbles: true })
	);
	flushSync();
};

export const pointsOf = (svg: Element) =>
	Array.from(svg.querySelectorAll('polyline')).map(
		(line) => line.getAttribute('points')!.split(' ').length
	);

// Queries on the page a test mounted; `mounted` returns the current mount point.
export function pageQueries(mounted: () => HTMLElement) {
	const button = (name: string, root: ParentNode = mounted()) =>
		Array.from(root.querySelectorAll('button')).find(
			(element) =>
				element.textContent?.trim() === name || element.getAttribute('aria-label') === name
		);
	const confirmDialog = () =>
		mounted().querySelector<HTMLDialogElement>('dialog[open][data-confirm]');
	const rows = (selector = 'main article[data-rule]') =>
		Array.from(mounted().querySelectorAll<HTMLElement>(selector));
	const tooltipText = () => mounted().querySelector('#tooltip')?.textContent ?? null;
	const helpText = (name: string, root: ParentNode = mounted()) => {
		button(name, root)!.dispatchEvent(new Event('pointerenter'));
		flushSync();
		return tooltipText()!;
	};
	// The language is a setting of JumpWay's; the page shows another as the status brings it.
	const switchLanguage = (label: 'English' | '中文') => {
		i18n.setLanguage(label === '中文' ? 'zh' : 'en');
		flushSync();
	};
	const pathCard = () => compact(mounted().querySelector('#inspect [data-inspect-path]'));
	const connectionIds = () => rows('main [data-connection]').map((row) => row.dataset.connection);
	const expandedIds = () =>
		rows('main [data-connection]')
			.filter(
				(row) => row.querySelector('[data-header-toggle]')?.getAttribute('aria-expanded') === 'true'
			)
			.map((row) => row.dataset.connection);
	const more = () => mounted().querySelector<HTMLElement>('main [data-connections-more]');
	const searchBox = () => mounted().querySelector<HTMLInputElement>('main input[type="search"]')!;
	const sortSelect = () =>
		mounted().querySelector<HTMLSelectElement>('main select[aria-label="Sort by"]')!;
	const ruleNames = () => rows().map((row) => row.dataset.rule);
	const hostNames = () => rows('main article[data-host]').map((row) => row.dataset.host);
	const sparklines = (root: ParentNode = mounted()) =>
		Array.from(root.querySelectorAll<SVGSVGElement>('svg[data-sparkline]'));
	// An item's one line: under the two "now" values of its own band, inside a definition of its
	// own, hidden from assistive technology; both values keep a slot as wide as the longest rate,
	// so the line beside them holds still.
	const lineOf = (item: Element, name: string) => {
		const own = sparklines(item);
		expect(own, name).toHaveLength(1);
		const column = own[0].closest('[data-column]') as HTMLElement;
		expect(column.dataset.column, name).toBe('rate');
		expect(own[0].parentElement?.tagName, name).toBe('DD');
		expect(own[0].parentElement?.previousElementSibling?.tagName, name).toBe('DD');
		expect(own[0].getAttribute('aria-hidden'), name).toBe('true');
		expect(
			Array.from(column.querySelectorAll('[data-metric]')).map((value) =>
				value.classList.contains('min-w-[11ch]')
			),
			name
		).toEqual([true, true]);
		expect(bandOf(item).contains(own[0]), name).toBe(true);
		expect(own[0].closest('button'), name).toBeNull();
		return own[0];
	};
	return {
		button,
		confirmDialog,
		rows,
		tooltipText,
		helpText,
		switchLanguage,
		pathCard,
		connectionIds,
		expandedIds,
		more,
		searchBox,
		sortSelect,
		ruleNames,
		hostNames,
		sparklines,
		lineOf
	};
}
