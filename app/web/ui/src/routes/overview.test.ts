import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import {
	rulesFixture,
	snapshotFixture,
	snapshotTotals,
	statusFixture,
	tproxyStatusFixture,
	tunStatusFixture,
	virtualRulesFixture
} from '../../e2e/fixtures/api';
import App from '../App.svelte';
import { SAVED_PREFIX } from '../lib/api';
import { formatCount, formatDateTime, formatRate, formatShortTime } from '../lib/format';
import { sumStats } from '../lib/hosts';
import { router } from '../lib/router.svelte';
import { STATUS_INTERVAL_MS } from '../lib/status.svelte';
import { toasts } from '../lib/toast.svelte';
import { trend } from '../lib/trend.svelte';
import { list, type Rule, type Snapshot, type Status } from '../lib/types';

// The overview's rule cards switch a rule on and off against a method-aware in-memory /apis stub.

interface Call {
	method: string;
	url: string;
	body: unknown;
}

let target: HTMLElement;
let app: ReturnType<typeof mount> | null = null;
let rules: Rule[];
// What GET /apis/configs/status answers; the fixture unless a test replaces it.
let runtime: Status;
// What GET /apis/stats answers; tests mutate it between polls.
let snapshot: Snapshot;
let calls: Call[];
// `${method} ${url}` → 400 text. A "saved, but " text still applies the mutation first.
let fail: Map<string, string>;
// `${method} ${url}` whose answer waits for the promise; like a slow server, the answer (and a
// mutation) is fixed when the request arrives.
let delay: Map<string, Promise<void>>;
// URLs whose PUT is applied but whose answer is lost on the way back.
let lost: Set<string>;

const json = (body: unknown) =>
	new Response(JSON.stringify(body), {
		status: 200,
		headers: { 'Content-Type': 'application/json' }
	});
const text = (status: number, body: string) => new Response(body, { status });

function stubApi() {
	rules = structuredClone(rulesFixture);
	runtime = structuredClone(statusFixture);
	snapshot = structuredClone(snapshotFixture);
	calls = [];
	fail = new Map();
	delay = new Map();
	lost = new Set();
	vi.stubGlobal(
		'fetch',
		vi.fn(async (url: string, init?: RequestInit) => {
			const method = init?.method ?? 'GET';
			const body: unknown = init?.body ? JSON.parse(String(init.body)) : undefined;
			calls.push({ method, url, body });
			const respond = (): Response => {
				const injected = fail.get(`${method} ${url}`);
				if (injected !== undefined && !injected.startsWith(SAVED_PREFIX))
					return text(400, injected);
				const answer = () => {
					if (lost.has(url)) throw new TypeError('Failed to fetch');
					return injected === undefined ? json(null) : text(400, injected);
				};
				if (url === '/apis/configs/status') return json(runtime);
				if (url === '/apis/stats') return json(snapshot);
				if (url === '/apis/configs/rules') return json(rules);
				const match = /^\/apis\/configs\/rules\/([^/]+)$/.exec(url);
				if (!match) return text(404, 'not found');
				const name = decodeURIComponent(match[1]);
				const index = rules.findIndex((entry) => entry.name === name);
				if (index < 0) return text(400, `rule ${JSON.stringify(name)} not found`);
				if (method === 'GET') return json(rules[index]);
				if (method === 'PUT') rules[index] = body as Rule;
				else if (method === 'DELETE') rules.splice(index, 1);
				return answer();
			};
			const held = delay.get(`${method} ${url}`);
			delay.delete(`${method} ${url}`);
			const response = respond();
			if (held) await held;
			return response;
		})
	);
}

const settle = () => vi.advanceTimersByTimeAsync(0);
const poll = () => vi.advanceTimersByTimeAsync(1_000);
const requested = (entry: string) =>
	calls.filter((call) => `${call.method} ${call.url}` === entry).length;
// POST /apis/geo only reads locations.
const writes = () => calls.filter((call) => call.method !== 'GET' && call.url !== '/apis/geo');

const click = (element: Element | null | undefined) => {
	if (!element) throw new Error('missing element');
	element.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 }));
	flushSync();
};

const cards = () => Array.from(target.querySelectorAll<HTMLElement>('main article'));
const card = (name: string) => {
	const found = cards().find((element) => element.querySelector('a')?.textContent?.trim() === name);
	if (!found) throw new Error('missing card ' + name);
	return found;
};
const names = () => cards().map((element) => element.querySelector('a')?.textContent?.trim());
const toggle = (name: string) => card(name).querySelector<HTMLInputElement>('[role="switch"]')!;
const deleteButton = (name: string) =>
	card(name).querySelector<HTMLButtonElement>('footer button[aria-label="Delete"]')!;
const confirmDialog = () =>
	target.querySelector<HTMLDialogElement>('dialog[open][aria-describedby="confirm-message"]');
const answer = (index: 0 | 1) => click(confirmDialog()!.querySelectorAll('button')[index]);
const kpi = (name: string) => target.querySelector(`[data-kpi="${name}"]`)?.textContent?.trim();
const chip = (name: string) => card(name).querySelector('[data-state]')?.getAttribute('data-state');
const toastTexts = (role: string) =>
	Array.from(target.querySelectorAll(`[aria-label="Notifications"] [role="${role}"]`)).map(
		(element) => element.querySelector('p')?.textContent?.trim()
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

test('every card has an accessible switch that mirrors the configured state, labelled in en and zh', async () => {
	await render();
	const switches = cards().map((element) =>
		element.querySelector<HTMLInputElement>('[role="switch"]')!
	);
	expect(switches.map((element) => element.checked)).toEqual([true, true, true, false]);
	expect(switches.map((element) => element.getAttribute('aria-label'))).toEqual([
		'Enabled',
		'Enabled',
		'Enabled',
		'Enabled'
	]);
	expect(switches.every((element) => element.type === 'checkbox' && !element.disabled)).toBe(true);
	// The runtime chip stays a separate fact: "enabled" is configuration, "running" is what happens.
	expect(
		cards().map((element) => element.querySelector('[data-state]')?.getAttribute('data-state'))
	).toEqual(['running', 'running', 'retrying', 'disabled']);
	teardown();
	await render('/?lang=zh#/');
	expect(toggle('office').getAttribute('aria-label')).toBe('启用');
});

const pageHeader = () => target.querySelector('main h1')!.closest('header')!;
const breadcrumb = () => target.querySelector('main nav[aria-label="Breadcrumb"] a');
const grid = () => target.querySelector<HTMLElement>('main section[aria-label="Rules"] > div')!;

test('the overview manages the rules: a New rule card closes the grid and Edit, Duplicate, Traffic by Rule, Delete sit on every card', async () => {
	await render();
	expect(pageHeader().querySelector('a[href="#/new"]')).toBeNull();
	const create = grid().lastElementChild!;
	expect([create.tagName, create.getAttribute('href'), create.textContent?.trim()]).toEqual([
		'A',
		'#/new',
		'New rule'
	]);
	expect(create.previousElementSibling?.tagName).toBe('ARTICLE');
	expect(target.querySelectorAll('main a[href="#/new"]')).toHaveLength(1);
	for (const element of cards()) {
		const controls = Array.from(element.querySelectorAll('footer a, footer button')).map(
			(control) => [control.tagName, control.getAttribute('aria-label')]
		);
		expect(controls).toEqual([
			['A', 'Edit'],
			['A', 'Duplicate rule'],
			['A', 'Traffic by Rule'],
			['BUTTON', 'Delete']
		]);
	}
	expect(target.querySelector('nav a[href="#/rules"]')).toBeNull();
	// The editor belongs to the overview's entry, which is where rules are managed.
	click(card('office').querySelector('a[href="#/rules/office"]'));
	await settle();
	expect(target.querySelector('nav a[aria-current="page"]')?.getAttribute('href')).toBe('#/');
	expect(breadcrumb()?.getAttribute('href')).toBe('#/');
	expect(breadcrumb()?.textContent?.trim()).toBe('Rules');
});

test('an empty list shows only the New rule card', async () => {
	rules = [];
	await render('/#/');
	expect(target.querySelector('main h1')?.textContent).toBe('Rules');
	expect(cards()).toEqual([]);
	expect(target.querySelector('main section[aria-label="Rules"]')?.textContent).not.toContain(
		'No rules yet.'
	);
	expect(
		Array.from(grid().children).map((element) => [element.tagName, element.getAttribute('href')])
	).toEqual([['A', '#/new']]);
	expect(pageHeader().querySelector('a[href="#/new"]')).toBeNull();
	teardown();
	rules = structuredClone(rulesFixture);
	await render('/?lang=zh#/');
	const trailing = card('office').parentElement!.lastElementChild;
	expect(trailing?.getAttribute('href')).toBe('#/new');
	expect(trailing?.textContent?.trim()).toBe('新建规则');
	expect(card('office').querySelector('footer button')?.getAttribute('aria-label')).toBe('删除');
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
		Array.from(
			card('office').querySelectorAll('[data-route-segment="forward"] [data-route-hop]')
		).map((hop) => hop.textContent?.trim())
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

test('Delete asks by name; Cancel sends nothing, confirming removes the card, re-reads the list and status, and counts it out of the KPI even while the status still lists it', async () => {
	await render();
	expect(kpi('rules')).toBe('2 Running');
	click(deleteButton('office'));
	await settle();
	expect(confirmDialog()?.textContent).toContain('Delete rule "office"?');
	answer(0);
	await settle();
	expect(confirmDialog()).toBeNull();
	expect(writes()).toEqual([]);
	expect(names()).toEqual(['office', 'mirror', 'db-tunnel', 'lab']);
	expect(deleteButton('office').disabled).toBe(false);

	click(deleteButton('office'));
	await settle();
	answer(1);
	await settle();
	expect(writes()).toEqual([
		{ method: 'DELETE', url: '/apis/configs/rules/office', body: undefined }
	]);
	expect(names()).toEqual(['mirror', 'db-tunnel', 'lab']);
	// The stub's status still lists office as running: a rule that is gone is not counted.
	expect(kpi('rules')).toBe('1 Running');
	expect(compact(target.querySelector('[data-kpi="rule-states"]'))).toBe(
		'3 configured · 1 Retrying · 1 Disabled'
	);
	expect(toastTexts('status')).toEqual(['Rule deleted.']);
	expect(toastTexts('alert')).toEqual([]);
	expect(requested('GET /apis/configs/status')).toBe(2);
	expect(requested('GET /apis/configs/rules')).toBe(2);
	// The remaining cards are untouched: same switches, same states.
	expect(cards().map((element) => toggle(names()[cards().indexOf(element)]!).checked)).toEqual([
		true,
		true,
		false
	]);
	expect(
		cards().every(
			(element) => !element.querySelector<HTMLInputElement>('[role="switch"]')!.disabled
		)
	).toBe(true);
});

test('an ordinary 400 on delete keeps the card and reports the message; nothing is re-read', async () => {
	await render();
	fail.set('DELETE /apis/configs/rules/mirror', 'rule "mirror" is in use');
	click(deleteButton('mirror'));
	await settle();
	answer(1);
	await settle();
	expect(requested('DELETE /apis/configs/rules/mirror')).toBe(1);
	expect(names()).toEqual(['office', 'mirror', 'db-tunnel', 'lab']);
	expect(toastTexts('alert')).toEqual(['rule "mirror" is in use']);
	expect(toastTexts('status')).toEqual([]);
	expect(requested('GET /apis/configs/rules')).toBe(1);
	expect(requested('GET /apis/configs/status')).toBe(1);
	expect(deleteButton('mirror').disabled).toBe(false);
	expect(toggle('mirror').disabled).toBe(false);
});

test('a "saved, but" delete is a delete: the card goes with a warning instead of a success', async () => {
	await render();
	const message =
		SAVED_PREFIX + 'reload failed: listen tcp 127.0.0.1:18097: bind: address already in use';
	fail.set('DELETE /apis/configs/rules/mirror', message);
	click(deleteButton('mirror'));
	await settle();
	answer(1);
	await settle();
	expect(names()).toEqual(['office', 'db-tunnel', 'lab']);
	expect(rules.map((rule) => rule.name)).toEqual(['office', 'db-tunnel', 'lab']);
	expect(toastTexts('alert')).toEqual([message]);
	expect(toastTexts('status')).toEqual([]);
	expect(requested('GET /apis/configs/status')).toBe(2);
	expect(requested('GET /apis/configs/rules')).toBe(2);
});

test('a lost delete answer is not claimed: the list is re-read and shows what is stored', async () => {
	await render();
	lost.add('/apis/configs/rules/db-tunnel');
	click(deleteButton('db-tunnel'));
	await settle();
	answer(1);
	await settle();
	expect(requested('DELETE /apis/configs/rules/db-tunnel')).toBe(1);
	expect(toastTexts('alert')).toEqual([
		'The request did not complete. The change may or may not have been applied.'
	]);
	expect(toastTexts('status')).toEqual([]);
	// The re-read is the only source of truth: the server had applied it.
	expect(requested('GET /apis/configs/rules')).toBe(2);
	expect(names()).toEqual(['office', 'mirror', 'lab']);
});

test('a card with a write in flight cannot be deleted, and a card being deleted cannot be switched; others stay usable', async () => {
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
	expect(toggle('office').disabled).toBe(true);
	expect(deleteButton('office').disabled).toBe(true);
	click(deleteButton('office'));
	await settle();
	expect(confirmDialog()).toBeNull();
	expect(deleteButton('mirror').disabled).toBe(false);
	release();
	await settle();
	expect(deleteButton('office').disabled).toBe(false);

	click(deleteButton('mirror'));
	await settle();
	expect(confirmDialog()).not.toBeNull();
	expect(toggle('mirror').disabled).toBe(true);
	expect(deleteButton('mirror').disabled).toBe(true);
	expect(toggle('db-tunnel').disabled).toBe(false);
	click(toggle('mirror'));
	await settle();
	answer(0);
	await settle();
	expect(toggle('mirror').disabled).toBe(false);
	expect(deleteButton('mirror').disabled).toBe(false);
	expect(writes()).toEqual([
		{
			method: 'PUT',
			url: '/apis/configs/rules/office',
			body: { ...rulesFixture[0], disabled: true }
		}
	]);
});

test('leaving the overview while the delete question is open: a late "Delete" answer deletes nothing and says nothing', async () => {
	await render();
	click(deleteButton('lab'));
	await settle();
	const question = confirmDialog()!;
	expect(question.textContent).toContain('Delete rule "lab"?');
	// A browser Back is not blocked by a page-level question; the overview unmounts under it.
	await router.navigate('#/hosts');
	await settle();
	expect(location.hash).toBe('#/hosts');
	expect(target.querySelector('main h1')?.textContent).toBe('Proxy Servers');
	expect(question.open).toBe(true);
	click(question.querySelectorAll('button')[1]);
	await settle();
	await settle();
	expect(writes()).toEqual([]);
	expect(rules.map((rule) => rule.name)).toContain('lab');
	expect(toastTexts('status')).toEqual([]);
	expect(toastTexts('alert')).toEqual([]);
	expect(requested('GET /apis/configs/status')).toBe(1);
});

test('a list answer that predates a delete cannot bring the deleted card back', async () => {
	await render();
	// The re-read after the first delete is slow; its payload is fixed when it is requested.
	let release!: () => void;
	delay.set(
		'GET /apis/configs/rules',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	click(deleteButton('office'));
	await settle();
	answer(1);
	await settle();
	expect(names()).toEqual(['mirror', 'db-tunnel', 'lab']);
	expect(requested('GET /apis/configs/rules')).toBe(2);

	click(deleteButton('mirror'));
	await settle();
	answer(1);
	await settle();
	expect(requested('DELETE /apis/configs/rules/mirror')).toBe(1);
	expect(requested('GET /apis/configs/rules')).toBe(3);
	expect(names()).toEqual(['db-tunnel', 'lab']);
	// The slow answer still lists mirror; it is superseded, not applied.
	release();
	await settle();
	await settle();
	expect(names()).toEqual(['db-tunnel', 'lab']);
});

test.each([
	{
		name: 'mirror',
		enabled: false,
		state: 'disabled',
		running: '0 Running',
		states: '3 configured · 1 Retrying · 2 Disabled'
	},
	{
		name: 'lab',
		enabled: true,
		state: 'stopped',
		running: '1 Running',
		states: '3 configured · 1 Stopped · 1 Retrying'
	}
])(
	'a list answer that predates an accepted write cannot undo it: $name switched while the re-read after a delete is still open',
	async ({ name, enabled, state, running, states }) => {
		await render();
		const section = target.querySelector('main section[aria-label="Rules"]')!;
		// The re-read after the delete is slow; its payload is fixed when it is requested.
		let release!: () => void;
		delay.set(
			'GET /apis/configs/rules',
			new Promise<void>((resolve) => {
				release = resolve;
			})
		);
		click(deleteButton('office'));
		await settle();
		answer(1);
		await settle();
		expect(names()).toEqual(['mirror', 'db-tunnel', 'lab']);
		expect(requested('GET /apis/configs/rules')).toBe(2);
		expect(section.getAttribute('aria-busy')).toBe('true');

		// Meanwhile the switch is answered: the backend now stores the flipped value.
		click(toggle(name));
		await settle();
		expect(requested(`PUT /apis/configs/rules/${name}`)).toBe(1);
		expect(rules.find((rule) => rule.name === name)?.disabled).toBe(enabled ? undefined : true);
		expect(toggle(name).checked).toBe(enabled);
		expect(chip(name)).toBe(state);
		expect(toggle(name).disabled).toBe(false);
		expect(deleteButton(name).disabled).toBe(false);

		// The slow answer still carries the value from before the write: superseded, not applied.
		release();
		await settle();
		await settle();
		expect(toggle(name).checked).toBe(enabled);
		expect(chip(name)).toBe(state);
		expect(names()).toEqual(['mirror', 'db-tunnel', 'lab']);
		// The KPI follows the cards: the switched rule's own state, office no longer counted.
		expect(kpi('rules')).toBe(running);
		expect(compact(target.querySelector('[data-kpi="rule-states"]'))).toBe(states);
		expect(section.getAttribute('aria-busy')).toBe('false');
		expect(toggle(name).disabled).toBe(false);
		expect(deleteButton(name).disabled).toBe(false);
		expect(toastTexts('status')).toEqual(['Rule deleted.', 'Saved and applied.']);
		expect(toastTexts('alert')).toEqual([]);
		// What the overview shows is what the backend stores.
		expect(requested('GET /apis/configs/rules')).toBe(3);
		expect(cards().map((element) => element.querySelector('a')?.textContent?.trim())).toEqual(
			rules.map((rule) => rule.name)
		);
		expect(
			cards().map((element) => element.querySelector<HTMLInputElement>('[role="switch"]')!.checked)
		).toEqual(rules.map((rule) => !rule.disabled));
	}
);

const compact = (element: Element | null | undefined) =>
	element?.textContent?.replace(/\s+/g, ' ').trim() ?? null;
const peersOf = (name: string) =>
	Array.from(card(name).querySelectorAll('[data-virtual-peers] a')).map((link) => [
		link.textContent?.trim(),
		link.getAttribute('href')
	]);

test('virtual cards label channels as virtual:// and link peers by channel; a dangling target warns; disabling the exit makes its entries dangling', async () => {
	rules.push(...structuredClone(virtualRulesFixture));
	await render();
	expect(names()).toEqual([
		'office',
		'mirror',
		'db-tunnel',
		'lab',
		'shared-exit',
		'lan-entry',
		'orphan'
	]);
	const node = (name: string, kind: 'entry' | 'target') =>
		card(name).querySelector(`[data-route-node="${kind}"]`)!;
	expect(compact(card('shared-exit').querySelector('header p'))).toBe('Proxy');
	expect(node('shared-exit', 'entry').textContent).toContain('Listens on a virtual channel');
	expect(node('shared-exit', 'entry').textContent).toContain('virtual://exit');
	expect(compact(node('shared-exit', 'entry').querySelector('[data-virtual-peers]'))).toBe(
		'Incoming rules lan-entry'
	);
	expect(peersOf('shared-exit')).toEqual([['lan-entry', '#/stats?rule=lan-entry']]);
	expect(compact(card('lan-entry').querySelector('header p'))).toBe('Port forward');
	expect(node('lan-entry', 'target').textContent).toContain('Into a virtual channel');
	expect(node('lan-entry', 'target').textContent).toContain('virtual://exit');
	expect(peersOf('lan-entry')).toEqual([['shared-exit', '#/stats?rule=shared-exit']]);
	expect(peersOf('orphan')).toEqual([]);
	expect(compact(card('orphan').querySelector('[data-virtual-peers]'))).toBe(
		'No enabled rule listens on this channel.'
	);
	for (const name of ['office', 'mirror', 'db-tunnel', 'lab']) {
		expect(card(name).querySelector('[data-virtual-peers]')).toBeNull();
	}

	click(toggle('shared-exit'));
	await settle();
	expect(rules.find((rule) => rule.name === 'shared-exit')?.disabled).toBe(true);
	expect(compact(card('lan-entry').querySelector('[data-virtual-peers]'))).toBe(
		'No enabled rule listens on this channel.'
	);
	// The incoming side lists enabled entries whatever the listener's own state.
	expect(peersOf('shared-exit')).toEqual([['lan-entry', '#/stats?rule=lan-entry']]);
});

const ruleStates = () => compact(target.querySelector('[data-kpi="rule-states"]'));
const connectionsTotal = () => compact(target.querySelector('[data-kpi="connections-total"]'));
const sinceSpans = () =>
	Array.from(target.querySelectorAll<HTMLElement>('[data-kpi="connections-total"] time'));
const tooltipText = () => target.querySelector('#tooltip')?.textContent ?? null;
const aggregateTotal = () => sumStats(list(snapshotFixture.rules).map((rule) => rule.stats)).total;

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

test('a card draws its route: a multi-hop listen chain carries a remote entry back here, the exit chain runs on to the target, hops name their role with masked URLs', async () => {
	rules.push(
		{
			name: 'deep-listen',
			listen: {
				host: '0.0.0.0',
				port: 8443,
				way: ['ssh://ops:secret@public.example:22', 'ssh://ops@dmz.example:22']
			},
			forward: { host: '127.0.0.1', port: 3000 }
		},
		{
			name: 'both-ways',
			listen: { host: '0.0.0.0', port: 9000, way: ['ssh://ops@edge.example:22'] },
			forward: { way: ['ssh://ops@exit-us.example:22', 'socks5://mid.example:1080'] }
		}
	);
	await render();
	const steps = (name: string) =>
		Array.from(card(name).querySelectorAll<HTMLElement>('[data-route] > li')).map(
			(step) => step.dataset.routeNode ?? step.dataset.routeSegment
		);
	const hops = (name: string, role: 'listen' | 'forward') =>
		Array.from(card(name).querySelectorAll(`[data-route-segment="${role}"] [data-route-hop]`)).map(
			(hop) => hop.textContent?.trim()
		);
	// A local entry is this machine itself: no listen chain, no separate machine node.
	expect(steps('office')).toEqual(['entry', 'forward', 'target']);
	expect(steps('deep-listen')).toEqual(['entry', 'listen', 'local', 'forward', 'target']);
	expect(steps('both-ways')).toEqual(['entry', 'listen', 'local', 'forward', 'target']);
	expect(compact(card('deep-listen').querySelector('[data-route-node="entry"]'))).toBe(
		'Listens on public.example 0.0.0.0:8443'
	);
	expect(hops('deep-listen', 'listen')).toEqual(['public.example ssh', 'dmz.example ssh']);
	expect(hops('deep-listen', 'forward')).toEqual([]);
	expect(compact(card('deep-listen').querySelector('[data-route-segment="forward"]'))).toBe(
		'Exit chain \u00b7 direct'
	);
	expect(hops('both-ways', 'listen')).toEqual(['edge.example ssh']);
	expect(hops('both-ways', 'forward')).toEqual(['mid.example socks5', 'exit-us.example ssh']);
	expect(compact(card('both-ways').querySelector('[data-route-segment="listen"] p'))).toBe(
		'Listen chain \u00b7 1 hop'
	);
	expect(compact(card('both-ways').querySelector('[data-route-segment="forward"] p'))).toBe(
		'Exit chain \u00b7 2 hops'
	);
	// A listen chain is drawn dashed, an exit chain solid.
	const rail = (name: string, role: string) =>
		card(name).querySelector(`[data-route-segment="${role}"] [aria-hidden="true"] span`)!;
	expect(rail('both-ways', 'listen').classList.contains('border-dashed')).toBe(true);
	expect(rail('both-ways', 'forward').classList.contains('border-dashed')).toBe(false);

	// A hop chip names its role and masked URLs, and opens a card with each proxy server.
	const chip = card('deep-listen').querySelector<HTMLElement>(
		'[data-route-segment="listen"] [data-route-hop] button'
	)!;
	expect(chip.getAttribute('aria-label')).toBe(
		'Hop 1 \u00b7 binds the port\nssh://xxxxx@public.example:22'
	);
	chip.click();
	flushSync();
	const proxy = target.querySelector<HTMLElement>('#inspect')!;
	expect(proxy.dataset.inspect).toBe('proxy');
	expect(compact(proxy.querySelector('[data-inspect-value]'))).toBe('Hop 1 \u00b7 binds the port');
	expect(compact(proxy.querySelector('[data-inspect-server]'))).toBe('ssh public.example:22');
	expect(target.innerHTML).not.toContain('secret');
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

test('the card grid follows its own width, titles wrap to two lines instead of truncating and addresses break only when they must', async () => {
	await render();
	const rulesGrid = grid();
	expect(rulesGrid.className).toContain('grid-cols-[repeat(auto-fill,minmax(');
	expect(rulesGrid.className).not.toMatch(/\b(sm|xl):grid-cols-/);
	let container: HTMLElement | null = rulesGrid;
	while (container && !container.classList.contains('@container'))
		container = container.parentElement;
	expect(container).not.toBeNull();
	expect(container!.closest('main')).not.toBeNull();
	for (const name of names()) {
		const title = card(name!).querySelector<HTMLElement>('header a')!;
		expect(title.classList.contains('line-clamp-2'), name).toBe(true);
		expect(title.classList.contains('break-words'), name).toBe(true);
		expect(title.classList.contains('truncate'), name).toBe(false);
		const addresses = Array.from(
			card(name!).querySelectorAll<HTMLElement>('[data-route-address].font-mono')
		);
		// The entry always, the target unless a proxy client picks it.
		expect(addresses.length, name).toBe(
			rules.find((rule) => rule.name === name)!.forward.port ? 2 : 1
		);
		for (const address of addresses) {
			expect(address.classList.contains('break-all'), name).toBe(false);
			expect(address.classList.contains('[overflow-wrap:anywhere]'), name).toBe(true);
		}
	}
});

const loadingAnnounced = (root: ParentNode) =>
	Array.from(root.querySelectorAll('.sr-only')).some(
		(element) => element.textContent?.trim() === 'Loading...'
	);

test('while the rule list is pending the grid holds three card skeletons behind a busy section; the cards then land in that same grid', async () => {
	let release!: () => void;
	delay.set(
		'GET /apis/configs/rules',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	await render();
	const section = target.querySelector<HTMLElement>('main section[aria-label="Rules"]')!;
	expect(section.getAttribute('aria-busy')).toBe('true');
	expect(loadingAnnounced(section)).toBe(true);
	const before = grid();
	expect(before.querySelectorAll('[data-skeleton-card]')).toHaveLength(3);
	const bars = Array.from(before.querySelectorAll('[data-skeleton]'));
	expect(bars.length).toBeGreaterThan(3);
	expect(bars.every((bar) => bar.getAttribute('aria-hidden') === 'true')).toBe(true);
	expect(bars.every((bar) => bar.textContent === '')).toBe(true);
	expect(before.querySelectorAll('article')).toHaveLength(0);
	release();
	await settle();
	expect(section.getAttribute('aria-busy')).not.toBe('true');
	expect(loadingAnnounced(section)).toBe(false);
	// The same grid element: what lands does not move.
	const after = grid();
	expect(after).toBe(before);
	expect(after.className).toBe(before.className);
	expect(after.querySelectorAll('[data-skeleton], [data-skeleton-card]')).toHaveLength(0);
	expect(cards()).toHaveLength(4);
	expect(after.lastElementChild?.getAttribute('href')).toBe('#/new');
});

// The rate line beside the KPI: a sibling of the `<dl>` inside the same tile.
const kpiTrend = () =>
	target.querySelector<SVGSVGElement>('[data-kpi="rate"] ~ svg[data-sparkline]');
const polylines = (svg: Element | null | undefined) =>
	Array.from(svg?.querySelectorAll('polyline') ?? []).map((line) =>
		line
			.getAttribute('points')!
			.split(' ')
			.map((point) => point.split(',').map(Number) as [number, number])
	);
const officeRate = (up: number) => {
	snapshot.rules![0].stats.rate_up = up;
};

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

// Only the runtime says whether a rule carries the TUN or TPROXY entry: it names the interface or backend, shown under the route.
const TUN_HELP =
	"TUN: a virtual network interface that sends this machine's TCP and UDP traffic through the rule's exit chain.";
const TPROXY_HELP =
	"TPROXY: the system packet filter (pf, iptables or WinDivert, named here) sends this machine's TCP, UDP and DNS through the rule's exit chain.";
const captureRows = (name: string) =>
	Array.from(card(name).querySelectorAll('[data-capture] dt')).map((term) => [
		compact(term),
		compact(term.nextElementSibling)
	]);

for (const scenario of [
	{ entry: 'TUN', fixture: tunStatusFixture, value: 'utun5', field: 'tun', help: TUN_HELP },
	{
		entry: 'TPROXY',
		fixture: tproxyStatusFixture,
		value: 'iptables',
		field: 'tproxy',
		help: TPROXY_HELP
	}
] as const) {
	test(`a card whose status names a ${scenario.entry} ${scenario.field === 'tun' ? 'interface' : 'backend'} shows it under the route with its help; other cards have none, and the row goes when the status drops it`, async () => {
		const index = runtime.rules!.findIndex((entry) => entry.name === scenario.fixture.name);
		runtime.rules![index] = structuredClone(scenario.fixture);
		await render();
		expect(captureRows('office')).toEqual([[scenario.entry, scenario.value]]);
		expect(card('office').querySelector('[data-capture] dd')!.classList.contains('font-mono')).toBe(
			true
		);
		expect(compact(card('office').querySelector('header p'))).toBe('Proxy');
		for (const name of ['mirror', 'db-tunnel', 'lab']) {
			expect(card(name).querySelector('[data-capture]'), name).toBeNull();
		}
		const help = card('office').querySelector('[data-capture] dt [data-help]');
		if (!help) throw new Error(`missing ${scenario.entry} help`);
		help.dispatchEvent(new Event('pointerenter'));
		flushSync();
		expect(tooltipText()).toBe(scenario.help);

		// The next status poll no longer names it: the row is gone.
		delete runtime.rules![index][scenario.field];
		await vi.advanceTimersByTimeAsync(STATUS_INTERVAL_MS);
		await settle();
		expect(card('office').querySelector('[data-capture]')).toBeNull();
	});
}
