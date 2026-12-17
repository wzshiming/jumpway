import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import {
	rulesFixture,
	snapshotFixture,
	snapshotTotals,
	statusFixture
} from '../../e2e/fixtures/api';
import App from '../App.svelte';
import { formatRate } from '../lib/format';
import { sumStats } from '../lib/hosts';
import { toasts } from '../lib/toast.svelte';
import { trend } from '../lib/trend.svelte';
import { list } from '../lib/list';
import type { Rule, Snapshot, Status } from '../lib/types';
import {
	type Call,
	compact,
	overviewQueries,
	poll,
	polylines,
	settle,
	stubOverviewApi
} from '../test/overviewHarness';

// The rate lines: the Current rate tile and every card footer trace one point per stats poll.

let target: HTMLElement;
let app: ReturnType<typeof mount> | null = null;
let rules: Rule[];
let runtime: Status;
let snapshot: Snapshot;
let calls: Call[];
let fail: Map<string, string>;
let delay: Map<string, Promise<void>>;
let lost: Set<string>;

function stubApi() {
	rules = structuredClone(rulesFixture);
	runtime = structuredClone(statusFixture);
	snapshot = structuredClone(snapshotFixture);
	calls = [];
	fail = new Map();
	delay = new Map();
	lost = new Set();
	stubOverviewApi(() => ({ rules, runtime, snapshot, calls, fail, delay, lost }));
}

const { card, kpiTrend, names } = overviewQueries(() => target);

const officeRate = (up: number) => {
	snapshot.rules![0].stats.rate_up = up;
};

async function render(path = '/') {
	history.replaceState(null, '', path);
	target = document.body.appendChild(document.createElement('div'));
	app = mount(App, { target });
	flushSync();
	await settle();
}

function teardown() {
	if (app) unmount(app);
	app = null;
	target?.remove();
}

beforeEach(() => {
	vi.useFakeTimers();
	stubApi();
});

afterEach(() => {
	teardown();
	toasts.clear();
	trend.reset();
	vi.useRealTimers();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
	localStorage.clear();
	document.documentElement.lang = 'en';
	document.body.innerHTML = '';
});

test('the Current rate tile keeps an empty line box after the first snapshot and traces one point per poll, right-aligned, without touching the numbers', async () => {
	await render();
	const svg = kpiTrend();
	expect(svg).not.toBeNull();
	expect(svg!.getAttribute('data-samples')).toBe('1');
	expect(svg!.getAttribute('aria-hidden')).toBe('true');
	expect(svg!.getAttribute('viewBox')).toBe('0 0 120 24');
	expect(svg!.getAttribute('preserveAspectRatio')).toBe('none');
	expect(svg!.querySelectorAll('polyline')).toHaveLength(0);
	expect(compact(target.querySelector('[data-kpi="rate"]'))).toBe(
		`Upload ${snapshotTotals.rateUp} Download ${snapshotTotals.rateDown}`
	);
	// Each value keeps a slot as wide as the longest rate, so the line beside them never moves.
	const values = Array.from(target.querySelectorAll('[data-kpi="rate"] dd'));
	expect(values).toHaveLength(2);
	expect(values.every((value) => value.classList.contains('min-w-[11ch]'))).toBe(true);
	// The total tile has no line.
	expect(target.querySelector('[data-kpi="total"] ~ [data-sparkline]')).toBeNull();

	officeRate(24_576);
	await poll();
	expect(kpiTrend()).toBe(svg);
	expect(svg!.getAttribute('data-samples')).toBe('2');
	officeRate(49_152);
	await poll();
	expect(svg!.getAttribute('data-samples')).toBe('3');
	const lines = polylines(svg);
	expect(lines).toHaveLength(2);
	for (const line of lines) {
		expect(line).toHaveLength(3);
		expect(line.at(-1)![0]).toBe(120 - 1);
		expect(line[0][0]).toBeLessThan(line[1][0]);
	}
	// Upload grew each poll: the line rises (y shrinks) towards the newest sample.
	const [up, down] = lines;
	expect(up[0][1]).toBeGreaterThan(up[1][1]);
	expect(up[1][1]).toBeGreaterThan(up[2][1]);
	// One scale for both: download (1.0 MB/s) is the maximum and sits at the top pad.
	expect(down.every(([, y]) => y === 1)).toBe(true);
	const strokes = Array.from(svg!.querySelectorAll('polyline')).map((line) => [
		line.getAttribute('stroke'),
		line.getAttribute('fill'),
		line.getAttribute('vector-effect'),
		line.parentElement?.getAttribute('class')
	]);
	expect(strokes).toEqual([
		['currentColor', 'none', 'non-scaling-stroke', 'text-link'],
		['currentColor', 'none', 'non-scaling-stroke', 'text-accent']
	]);
	const totals = sumStats(list(snapshot.rules).map((rule) => rule.stats));
	expect(compact(target.querySelector('[data-kpi="rate"]'))).toBe(
		`Upload ${formatRate(totals.rate_up)} Download ${formatRate(totals.rate_down)}`
	);
});

test('every card footer carries one hidden rate line after its rates; a rule without statistics keeps an empty box', async () => {
	await render();
	officeRate(24_576);
	await poll();
	officeRate(49_152);
	await poll();
	for (const name of names()) {
		const footer = card(name!).querySelector('footer')!;
		const lines = footer.querySelectorAll('svg[data-sparkline]');
		expect(lines, name).toHaveLength(1);
		expect(lines[0].getAttribute('aria-hidden'), name).toBe('true');
		// The last item of the rates group, after the stack of both rates, apart from the icon
		// actions; each rate keeps a slot as wide as the longest one.
		const group = lines[0].parentElement!;
		expect(group.querySelectorAll(':scope > span'), name).toHaveLength(1);
		const stack = group.firstElementChild!;
		const rates = Array.from(stack.querySelectorAll(':scope > span'));
		expect(rates, name).toHaveLength(2);
		expect(
			rates.map((rate) => rate.lastElementChild?.classList.contains('min-w-[11ch]')),
			name
		).toEqual([true, true]);
		expect(lines[0].previousElementSibling, name).toBe(stack);
		expect(lines[0].nextElementSibling, name).toBeNull();
		expect(group.querySelector('.icon-btn'), name).toBeNull();
		expect(footer.querySelectorAll('.icon-btn'), name).toHaveLength(4);
	}
	const office = card('office').querySelector('footer svg[data-sparkline]')!;
	expect(office.getAttribute('data-samples')).toBe('3');
	expect(polylines(office).map((line) => line.length)).toEqual([3, 3]);
	const lab = card('lab').querySelector('footer svg[data-sparkline]')!;
	expect(lab.getAttribute('data-samples')).toBe('0');
	expect(lab.querySelectorAll('polyline')).toHaveLength(0);
	expect(compact(card('office').querySelector('footer'))).toMatch(
		/^Upload 48\.0 KB\/s Download 1\.0 MB\/s/
	);
	expect(
		Array.from(target.querySelectorAll('[data-sparkline]')).every(
			(svg) => svg.getAttribute('aria-hidden') === 'true' && svg.textContent === ''
		)
	).toBe(true);
	expect(target.querySelectorAll('[data-sparkline]')).toHaveLength(5);
});
