import { unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { toasts } from '../lib/toast.svelte';
import type { Address, Rule } from '../lib/types';
import {
	click,
	save,
	settle,
	callLog,
	freshApi,
	mountApp,
	resetApp,
	rulesDom,
	stubFetch,
	type ApiState,
	type Call,
	type MountedApp
} from '../test/rulesHarness';

// Leaving the editor: Cancel, in-app navigation and beforeunload ask only while
// the form is dirty.

let target: HTMLElement;
let app: MountedApp | null = null;
let rules: Rule[];
let webUI: Address;
let calls: Call[];
let fail: ApiState['fail'];
let delay: ApiState['delay'];

const { writes } = callLog(() => calls);
const { type, button, form, confirmDialog, badge, inputs, ruleNames } = rulesDom(() => target);

function stubApi() {
	({ rules, webUI, calls, fail, delay } = freshApi());
	stubFetch(() => ({ rules, webUI, calls, fail, delay }));
}

async function render(hash: string) {
	({ target, app } = await mountApp(hash));
}

beforeEach(() => {
	vi.useFakeTimers();
	stubApi();
});

afterEach(() => {
	if (app) unmount(app);
	app = null;
	target?.remove();
	resetApp();
});

test('Cancel on a clean editor returns to the overview at once; #/new keeps Cancel too', async () => {
	await render('#/rules/office');
	click(button('Cancel', form()!));
	await settle();
	expect(confirmDialog()).toBeNull();
	expect(location.hash).toBe('#/');
	expect(target.querySelector('h1')?.textContent).toBe('Rules');
	expect(writes()).toEqual([]);

	click(target.querySelector('main section[aria-label="Rules"] a[href="#/new"]'));
	await settle();
	expect(target.querySelector('h1')?.textContent).toBe('New rule');
	expect(button('Cancel', form()!)?.type).toBe('button');
	expect(button('Delete')).toBeUndefined();
});

test('Cancel on a dirty draft asks: declining keeps every input, discarding returns home without a request', async () => {
	await render('#/new');
	type('rule-name', 'draft');
	type('listen-port', '18104');
	click(button('Cancel', form()!));
	await settle();
	const question = confirmDialog()!;
	expect(question.textContent).toContain('Discard unsaved changes?');
	// A question without a title is named by itself.
	const name = question.getAttribute('aria-labelledby');
	expect(name && document.getElementById(name)?.textContent?.trim()).toBe(
		'Discard unsaved changes?'
	);
	expect(question.hasAttribute('aria-describedby')).toBe(false);
	click(question.querySelectorAll('button')[0]);
	await settle();
	expect(confirmDialog()).toBeNull();
	expect(location.hash).toBe('#/new');
	expect(inputs()).toMatchObject({ 'rule-name': 'draft', 'listen-port': '18104' });
	expect(badge()).toBe('Unsaved changes');

	click(button('Cancel', form()!));
	await settle();
	click(confirmDialog()!.querySelectorAll('button')[1]);
	await settle();
	expect(location.hash).toBe('#/');
	expect(target.querySelector('h1')?.textContent).toBe('Rules');
	expect(ruleNames()).toEqual(['office', 'mirror', 'db-tunnel', 'lab']);
	expect(writes()).toEqual([]);
	expect(toasts.list).toEqual([]);
});

test('after a rejected save the form is still dirty, so Cancel asks before leaving and sends nothing more', async () => {
	await render('#/rules/mirror');
	fail.set(
		'PUT /apis/configs/rules/mirror',
		'reload failed: listen tcp 127.0.0.1:18197: bind: address already in use'
	);
	type('listen-port', '18197');
	await save();
	expect(target.querySelector('main [role="alert"]')?.textContent).toContain('already in use');
	click(button('Cancel', form()!));
	await settle();
	expect(confirmDialog()?.textContent).toContain('Discard unsaved changes?');
	click(confirmDialog()!.querySelectorAll('button')[1]);
	await settle();
	expect(location.hash).toBe('#/');
	expect(writes().map((call) => `${call.method} ${call.url}`)).toEqual([
		'PUT /apis/configs/rules/mirror'
	]);
	expect(rules.find((rule) => rule.name === 'mirror')?.listen.port).toBe(18098);
});

test('a dirty editor asks before in-app navigation and arms beforeunload only while dirty', async () => {
	await render('#/rules/lab');
	const unload = () => {
		const event = new Event('beforeunload', { cancelable: true });
		window.dispatchEvent(event);
		return event.defaultPrevented;
	};
	expect(unload()).toBe(false);
	type('rule-name', 'lab-2');
	expect(unload()).toBe(true);

	click(target.querySelector('nav a[href="#/hosts"]'));
	await settle();
	const question = confirmDialog()!;
	expect(question.textContent).toContain('Discard unsaved changes?');
	click(question.querySelectorAll('button')[0]);
	await settle();
	expect(location.hash).toBe('#/rules/lab');
	expect(inputs()).toMatchObject({ 'rule-name': 'lab-2' });

	click(target.querySelector('nav a[href="#/hosts"]'));
	await settle();
	click(confirmDialog()!.querySelectorAll('button')[1]);
	await settle();
	expect(location.hash).toBe('#/hosts');
	expect(unload()).toBe(false);
	expect(writes()).toEqual([]);
});
