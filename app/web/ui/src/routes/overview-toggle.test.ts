import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { rulesFixture, snapshotFixture, statusFixture } from '../../e2e/fixtures/api';
import App from '../App.svelte';
import { SAVED_PREFIX } from '../lib/api';
import { toasts } from '../lib/toast.svelte';
import { trend } from '../lib/trend.svelte';
import type { Rule, Snapshot, Status } from '../lib/types';
import {
	type Call,
	callCounters,
	click,
	json,
	overviewQueries,
	settle,
	stubOverviewApi
} from '../test/overviewHarness';

// The overview's rule cards switch a rule on and off against a method-aware in-memory /apis stub.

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

const { requested, writes } = callCounters(() => calls);
const { card, chip, toastTexts, toggle } = overviewQueries(() => target);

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

test('switching a rule off re-reads it, PUTs it back with only `disabled` added, and flips only once answered', async () => {
	await render();
	// The overview's copy is stale: the exit chain grew behind its back.
	const latestWay = [...(rules[0].forward.way as unknown[]), 'ssh://ops@third.example:22'];
	rules[0].forward.way = latestWay as Rule['forward']['way'];
	const statusReads = requested('GET /apis/configs/status');
	let release!: () => void;
	delay.set(
		'PUT /apis/configs/rules/office',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);

	toggle('office').focus();
	click(toggle('office'));
	await settle();
	expect(requested('GET /apis/configs/rules/office')).toBe(1);
	expect(requested('PUT /apis/configs/rules/office')).toBe(1);
	// Pending: still shown as enabled, the control is disabled, and a second click is a no-op.
	expect(toggle('office').checked).toBe(true);
	expect(toggle('office').disabled).toBe(true);
	expect(chip('office')).toBe('running');
	click(toggle('office'));
	await settle();
	expect(requested('PUT /apis/configs/rules/office')).toBe(1);
	// Other cards keep working meanwhile.
	expect(toggle('mirror').disabled).toBe(false);
	// Browsers drop focus from a disabled control (Chrome on the next key press): it comes back.
	const title = card('office').querySelector('a')!;
	title.focus();
	title.blur();
	expect(document.activeElement).toBe(document.body);

	release();
	await settle();
	expect(toggle('office').checked).toBe(false);
	expect(toggle('office').disabled).toBe(false);
	expect(document.activeElement).toBe(toggle('office'));
	expect(chip('office')).toBe('disabled');
	expect(writes()).toEqual([
		{
			method: 'PUT',
			url: '/apis/configs/rules/office',
			body: { ...rulesFixture[0], forward: { way: latestWay }, disabled: true }
		}
	]);
	expect(requested('GET /apis/configs/status')).toBe(statusReads + 1);
	expect(toastTexts('status')).toEqual(['Saved and applied.']);
	expect(toastTexts('alert')).toEqual([]);
	// The card now draws the stored rule: the hop added behind its back is dialed first.
	expect(
		Array.from(card('office').querySelectorAll('[data-way-line="exit"] [data-hop]')).map((hop) =>
			hop.textContent!.replace(/\s+/g, ' ').trim()
		)
	).toEqual(['third.example ssh', 'bastion.example ssh +1', 'hop-a.example socks5']);
});

test('switching a disabled rule on drops `disabled` and keeps its credentials and every other field', async () => {
	await render();
	expect(chip('lab')).toBe('disabled');
	click(toggle('lab'));
	await settle();
	const [write] = writes();
	expect(write.url).toBe('/apis/configs/rules/lab');
	const { disabled: _, ...expected } = rulesFixture[3];
	expect(write.body).toEqual(expected);
	expect('disabled' in (write.body as object)).toBe(false);
	expect((write.body as Rule).listen.password).toBe('placeholder');
	expect(toggle('lab').checked).toBe(true);
	expect(chip('lab')).toBe('stopped');
	expect(target.innerHTML).not.toContain('placeholder');
});

test('an ordinary 400 keeps the switch where it was and reports the message', async () => {
	await render();
	fail.set('PUT /apis/configs/rules/mirror', 'rules[1].listen.port 18098 is in use');
	click(toggle('mirror'));
	await settle();
	expect(requested('PUT /apis/configs/rules/mirror')).toBe(1);
	expect(toggle('mirror').checked).toBe(true);
	expect(toggle('mirror').disabled).toBe(false);
	expect(chip('mirror')).toBe('running');
	expect(rules[1].disabled).toBeUndefined();
	expect(toastTexts('alert')).toEqual(['rules[1].listen.port 18098 is in use']);
	expect(toastTexts('status')).toEqual([]);
	// The card is usable again: the next attempt goes through.
	fail.clear();
	click(toggle('mirror'));
	await settle();
	expect(requested('PUT /apis/configs/rules/mirror')).toBe(2);
	expect(toggle('mirror').checked).toBe(false);
});

test('"saved, but" shows the persisted value with a warning instead of a success', async () => {
	await render();
	const message =
		SAVED_PREFIX + 'reload failed: listen tcp 127.0.0.1:18099: bind: address already in use';
	fail.set('PUT /apis/configs/rules/db-tunnel', message);
	const statusReads = requested('GET /apis/configs/status');
	click(toggle('db-tunnel'));
	await settle();
	expect(toggle('db-tunnel').checked).toBe(false);
	expect(chip('db-tunnel')).toBe('disabled');
	expect(rules[2].disabled).toBe(true);
	expect(toastTexts('alert')).toEqual([message]);
	expect(toastTexts('status')).toEqual([]);
	await settle();
	expect(requested('GET /apis/configs/status')).toBe(statusReads + 1);
});

test('a lost answer is not claimed either way: the rule is re-read and the switch follows what is stored', async () => {
	await render();
	lost.add('/apis/configs/rules/office');
	click(toggle('office'));
	await settle();
	expect(requested('PUT /apis/configs/rules/office')).toBe(1);
	expect(toastTexts('alert')).toEqual([
		'The request did not complete. The change may or may not have been applied.'
	]);
	expect(toastTexts('status')).toEqual([]);
	// Re-read after the failure: the write had been applied, so the switch shows off.
	expect(requested('GET /apis/configs/rules/office')).toBe(2);
	expect(toggle('office').checked).toBe(false);
	expect(chip('office')).toBe('disabled');
	expect(toggle('office').disabled).toBe(false);
});

test('a re-read that fails too leaves the switch untouched', async () => {
	await render();
	let puts = 0;
	vi.mocked(fetch).mockImplementation(async (url: unknown, init?: RequestInit) => {
		const method = init?.method ?? 'GET';
		calls.push({ method, url: String(url), body: undefined });
		if (url === '/apis/configs/rules/office' && method === 'GET' && puts > 0)
			throw new TypeError('Failed to fetch');
		if (method === 'PUT') {
			puts++;
			throw new TypeError('Failed to fetch');
		}
		if (url === '/apis/configs/rules/office') return json(rules[0]);
		if (url === '/apis/configs/status') return json(statusFixture);
		return json(snapshotFixture);
	});
	click(toggle('office'));
	await settle();
	expect(puts).toBe(1);
	expect(toggle('office').checked).toBe(true);
	expect(chip('office')).toBe('running');
	expect(toggle('office').disabled).toBe(false);
	expect(toastTexts('alert')).toEqual([
		'The request did not complete. The change may or may not have been applied.'
	]);
});

test('unmounting during a pending write neither touches the DOM nor polls again', async () => {
	await render();
	let release!: () => void;
	delay.set(
		'PUT /apis/configs/rules/office',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	click(toggle('office'));
	await settle();
	expect(requested('PUT /apis/configs/rules/office')).toBe(1);
	teardown();
	const seen = calls.length;
	release();
	await settle();
	await settle();
	expect(calls.length).toBe(seen);
	expect(rules[0].disabled).toBe(true);
});

test('leaving the page while a switch is still re-reading abandons it: what it read is never written', async () => {
	await render();
	let release!: () => void;
	delay.set(
		'GET /apis/configs/rules/office',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	click(toggle('office'));
	await settle();
	expect(requested('GET /apis/configs/rules/office')).toBe(1);
	expect(writes()).toEqual([]);

	// Meanwhile the user opens the editor (the overview unmounts) and the rule is saved with a new port.
	click(card('office').querySelector('a[href="#/rules/office"]'));
	await settle();
	expect(location.hash).toBe('#/rules/office');
	expect(target.querySelector('main h1')?.textContent?.trim()).toBe('office');
	rules[0] = { ...rules[0], listen: { ...rules[0].listen, port: 18123 } };
	const stored = structuredClone(rules[0]);
	const statusReads = requested('GET /apis/configs/status');

	// The stale answer (port 18097) arrives now: too late to become a write.
	release();
	await settle();
	await settle();
	expect(writes()).toEqual([]);
	expect(rules[0]).toEqual(stored);
	expect(requested('GET /apis/configs/status')).toBe(statusReads);
	expect(toastTexts('status')).toEqual([]);
	expect(toastTexts('alert')).toEqual([]);
});
