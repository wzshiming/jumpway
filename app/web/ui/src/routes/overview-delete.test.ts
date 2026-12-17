import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { rulesFixture, snapshotFixture, statusFixture } from '../../e2e/fixtures/api';
import App from '../App.svelte';
import { SAVED_PREFIX } from '../lib/api';
import { router } from '../lib/router.svelte';
import { toasts } from '../lib/toast.svelte';
import { trend } from '../lib/trend.svelte';
import type { Rule, Snapshot, Status } from '../lib/types';
import {
	type Call,
	callCounters,
	click,
	compact,
	overviewQueries,
	settle,
	stubOverviewApi
} from '../test/overviewHarness';

// The overview's rule cards delete a rule against a method-aware in-memory /apis stub, and late answers cannot undo it.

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
const { answer, cards, chip, confirmDialog, deleteButton, kpi, names, toastTexts, toggle } =
	overviewQueries(() => target);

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

test('Delete asks by name; Cancel sends nothing, confirming removes the card, re-reads the list and status, and counts it out of the KPI even while the status still lists it', async () => {
	await render();
	expect(kpi('rules')).toBe('2 Running');
	deleteButton('office').focus();
	click(deleteButton('office'));
	await settle();
	expect(confirmDialog()?.textContent).toContain('Delete rule "office"?');
	answer(0);
	await settle();
	expect(confirmDialog()).toBeNull();
	expect(writes()).toEqual([]);
	expect(names()).toEqual(['office', 'mirror', 'db-tunnel', 'lab']);
	expect(deleteButton('office').disabled).toBe(false);
	// Cancelled from the keyboard, focus is back on Delete, not on the page.
	expect(document.activeElement).toBe(deleteButton('office'));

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

test('leaving the overview while the delete question is open closes it unanswered: nothing is deleted or said', async () => {
	await render();
	click(deleteButton('lab'));
	await settle();
	const question = confirmDialog()!;
	expect(question.textContent).toContain('Delete rule "lab"?');
	// A browser Back is not blocked by a page-level question; the overview unmounts under it, and
	// the question goes with it rather than staying up over the next page.
	await router.navigate('#/hosts');
	await settle();
	expect(location.hash).toBe('#/hosts');
	expect(target.querySelector('main h1')?.textContent).toBe('Proxy Servers');
	expect(question.open).toBe(false);
	expect(confirmDialog()).toBeNull();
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
