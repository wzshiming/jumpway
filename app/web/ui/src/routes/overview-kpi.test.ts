import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { rulesFixture, snapshotFixture, statusFixture } from '../../e2e/fixtures/api';
import App from '../App.svelte';
import { formatCount, formatDateTime, formatShortTime } from '../lib/format';
import { toasts } from '../lib/toast.svelte';
import { trend } from '../lib/trend.svelte';
import type { Rule, Snapshot, Status } from '../lib/types';
import {
	type Call,
	aggregateTotal,
	overviewQueries,
	settle,
	stubOverviewApi
} from '../test/overviewHarness';

// The overview's KPI strip: the running count, the other rule states and the connections total.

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

const { card, connectionsTotal, kpi, ruleStates, sinceSpans, tooltipText } = overviewQueries(
	() => target
);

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

// First in this file: the status poller keeps its last answer, so only a fresh module has none.
test('while the status has not loaded the running count is a dash and enabled rules are of unknown state', async () => {
	let release!: () => void;
	delay.set(
		'GET /apis/configs/status',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	await render();
	expect(kpi('rules')).toBe('\u2014 Running');
	expect(ruleStates()).toBe('4 configured \u00b7 3 Status unknown \u00b7 1 Disabled');
	release();
	await settle();
	expect(kpi('rules')).toBe('2 Running');
	expect(ruleStates()).toBe('4 configured \u00b7 1 Retrying \u00b7 1 Disabled');
});

test('the Rules KPI counts running rules and lists the other states in the card colours; the connections KPI names the total and its start', async () => {
	await render();
	expect(kpi('rules')).toBe('2 Running');
	expect(ruleStates()).toBe('4 configured \u00b7 1 Retrying \u00b7 1 Disabled');
	const segments = Array.from(
		target.querySelectorAll('[data-kpi="rule-states"] [data-rule-state]')
	);
	expect(segments.map((segment) => segment.getAttribute('data-rule-state'))).toEqual([
		'retrying',
		'disabled'
	]);
	// lab is disabled although the status lists it as not running: Disabled, never Stopped.
	expect(target.querySelector('[data-rule-state="stopped"]')).toBeNull();
	const dot = segments[0].querySelector('[aria-hidden="true"]')!;
	expect(dot.classList.contains('text-warning')).toBe(true);
	expect(
		card('db-tunnel').querySelector('[data-state="retrying"]')!.classList.contains('text-warning')
	).toBe(true);
	expect(kpi('active')).toBe('4');
	const since = snapshotFixture.since;
	expect(connectionsTotal()).toBe(
		`${formatCount(aggregateTotal())} total \u00b7 since ${formatShortTime(since)}`
	);
	expect(sinceSpans().map((span) => span.textContent)).toEqual([formatShortTime(since)]);
	sinceSpans()[0].dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(tooltipText()).toBe(formatDateTime(since));
});

test('the KPI strip reads in Chinese too', async () => {
	await render('/?lang=zh#/');
	expect(kpi('rules')).toBe('2 运行中');
	expect(ruleStates()).toBe('共 4 条 \u00b7 重试中 1 \u00b7 已禁用 1');
	const since = snapshotFixture.since;
	expect(connectionsTotal()).toBe(
		`累计 ${formatCount(aggregateTotal())} \u00b7 自 ${formatShortTime(since)} 起`
	);
	expect(sinceSpans().map((span) => span.textContent)).toEqual([formatShortTime(since)]);
});

test('a state segment is one unbreakable span that carries the separator after it; only a plain space sits between segments', async () => {
	await render();
	const line = target.querySelector('[data-kpi="rule-states"]')!;
	const spans = Array.from(line.querySelectorAll<HTMLElement>(':scope > span'));
	expect(spans.map((span) => span.className)).toEqual(Array(3).fill('whitespace-nowrap'));
	expect(spans.map((span) => span.textContent)).toEqual([
		'4 configured\u00a0\u00b7',
		'1 Retrying\u00a0\u00b7',
		'1 Disabled'
	]);
	expect(
		spans.map((span) => span.querySelector('[data-rule-state]')?.getAttribute('data-rule-state'))
	).toEqual([undefined, 'retrying', 'disabled']);
	// The only break opportunity on the line is the space between two segments.
	const between = (from: Element, to: Element) => {
		let text = '';
		for (let node = from.nextSibling; node && node !== to; node = node.nextSibling) {
			expect(node.nodeType).toBe(Node.TEXT_NODE);
			text += node.textContent;
		}
		return text;
	};
	expect(between(spans[0], spans[1])).toBe(' ');
	expect(between(spans[1], spans[2])).toBe(' ');
});

test('when every configured rule runs the second line is just the configured count', async () => {
	rules = rules.filter((rule) => rule.name === 'office' || rule.name === 'mirror');
	runtime.rules = statusFixture.rules!.filter(
		(entry) => entry.name === 'office' || entry.name === 'mirror'
	);
	await render();
	expect(kpi('rules')).toBe('2 Running');
	expect(ruleStates()).toBe('2 configured');
	expect(target.querySelector('[data-kpi="rule-states"] [data-rule-state]')).toBeNull();
});
