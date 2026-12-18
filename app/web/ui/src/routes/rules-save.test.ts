import { flushSync, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { SAVED_PREFIX } from '../lib/api';
import { router } from '../lib/router.svelte';
import { toasts } from '../lib/toast.svelte';
import type { Address, Rule } from '../lib/types';
import {
	LEGACY,
	RELOAD_FAILED,
	click,
	choose,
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

// Saving, renaming and deleting a rule from the editor, including the "saved, but"
// answers that apply the change and still warn.

let target: HTMLElement;
let app: MountedApp | null = null;
let rules: Rule[];
let webUI: Address;
let calls: Call[];
let fail: ApiState['fail'];
let delay: ApiState['delay'];

const { writes, requested } = callLog(() => calls);
const { type, button, form, confirmDialog, badge, inputs, chain, ruleNames } = rulesDom(
	() => target
);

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

test('editing a loaded rule marks it dirty; Ctrl+S sends the serialized rule and clears the badge', async () => {
	await render('#/rules/office');
	expect(target.querySelector('h1')?.textContent).toBe('office');
	expect(inputs()).toMatchObject({
		'rule-name': 'office',
		'listen-host': '127.0.0.1',
		'listen-port': '18097',
		'listen-username': '',
		'listen-password': ''
	});
	expect(chain()).toEqual([
		'Clients',
		'This machine 127.0.0.1:18097',
		'Hop 2 \u00b7 entry node \u00b7 dialed from this machine ssh://bastion.example:22 ssh://bastion-2.example:22',
		'Hop 1 \u00b7 exit node socks5://hop-a.example:1080',
		'Target any host:port'
	]);
	expect(badge()).toBeNull();
	expect(button('Delete')).not.toBeUndefined();

	type('listen-port', '18197');
	expect(badge()).toBe('Unsaved changes');
	type('listen-port', '18097');
	expect(badge()).toBeNull();
	type('listen-username', 'demo');
	type('listen-password', 'placeholder');
	expect(badge()).toBe('Unsaved changes');

	await save();
	expect(writes()).toEqual([
		{
			method: 'PUT',
			url: '/apis/configs/rules/office',
			body: {
				name: 'office',
				listen: {
					host: '127.0.0.1',
					port: 18097,
					username: 'demo',
					password: 'placeholder',
					protocols: LEGACY
				},
				forward: {
					way: [
						{ lb: ['socks5://demo:placeholder@hop-a.example:1080'] },
						{ lb: ['ssh://ops@bastion.example:22', 'ssh://ops@bastion-2.example:22'] }
					]
				}
			}
		}
	]);
	expect(badge()).toBeNull();
	expect(location.hash).toBe('#/rules/office');
	expect(inputs()).toMatchObject({ 'listen-username': 'demo', 'listen-password': 'placeholder' });
	expect(toasts.list.map((toast) => toast.message)).toEqual(['Saved and applied.']);
	expect(requested('GET /apis/configs/status')).toBe(2);
});

test('#/new POSTs a forward rule once valid and the page moves to the saved route', async () => {
	await render('#/new');
	type('rule-name', ' tunnel ');
	type('listen-port', '18101');
	choose(target.querySelector<HTMLInputElement>('input[name="mode"][value="forward"]')!);
	type('target-host', '10.0.0.9');
	type('target-port', '5432');
	const enabled = form()!.querySelector<HTMLInputElement>('input[type="checkbox"]')!;
	enabled.checked = false;
	enabled.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	expect(
		target.querySelector('main [data-way-line]')?.textContent?.replace(/\s+/g, ' ').trim()
	).toBe('This machine direct Target 10.0.0.9:5432');

	click(button('Save & Apply'));
	await settle();
	expect(writes()).toEqual([
		{
			method: 'POST',
			url: '/apis/configs/rules',
			body: {
				name: 'tunnel',
				disabled: true,
				listen: { host: '127.0.0.1', port: 18101 },
				forward: { host: '10.0.0.9', port: 5432 }
			}
		}
	]);
	expect(location.hash).toBe('#/rules/tunnel');
	expect(requested('GET /apis/configs/rules/tunnel')).toBe(1);
	expect(target.querySelector('h1')?.textContent).toBe('tunnel');
	expect(inputs()).toMatchObject({ 'rule-name': 'tunnel', 'target-port': '5432' });
	expect(badge()).toBeNull();
});

test('a rename PUTs to the old name and moves to the new route; a 400 keeps the form dirty', async () => {
	await render('#/rules/mirror');
	fail.set(
		'PUT /apis/configs/rules/mirror',
		'reload failed: listen tcp 127.0.0.1:18197: bind: address already in use'
	);
	type('rule-name', 'mirror-2');
	type('listen-port', '18197');
	await save();
	expect(location.hash).toBe('#/rules/mirror');
	expect(badge()).toBe('Unsaved changes');
	const banner = target.querySelector('main [role="alert"]')!;
	expect(banner.textContent).toContain('address already in use');
	expect(inputs()).toMatchObject({ 'rule-name': 'mirror-2', 'listen-port': '18197' });

	fail.clear();
	type('listen-port', '18098');
	await save();
	expect(writes().map((call) => `${call.method} ${call.url}`)).toEqual([
		'PUT /apis/configs/rules/mirror',
		'PUT /apis/configs/rules/mirror'
	]);
	expect((writes()[1].body as Rule).name).toBe('mirror-2');
	expect(location.hash).toBe('#/rules/mirror-2');
	expect(target.querySelector('h1')?.textContent).toBe('mirror-2');
	expect(target.querySelector('main [role="alert"]')).toBeNull();
});

test('"saved, but" is persisted: the form is clean, a warning stays, and the retry is a PUT', async () => {
	await render('#/new');
	fail.set(
		'POST /apis/configs/rules',
		SAVED_PREFIX + 'reload failed: listen tcp 127.0.0.1:18102: bind: address already in use'
	);
	type('rule-name', 'clash');
	type('listen-port', '18102');
	await save();
	expect(requested('POST /apis/configs/rules')).toBe(1);
	expect(toasts.list.map((toast) => [toast.kind, toast.message])).toEqual([
		[
			'warning',
			'saved, but reload failed: listen tcp 127.0.0.1:18102: bind: address already in use'
		]
	]);
	expect(location.hash).toBe('#/rules/clash');
	expect(badge()).toBeNull();
	// Still there after the page reloaded the saved rule.
	expect(toasts.list).toHaveLength(1);

	type('listen-port', '18103');
	await save();
	expect(requested('POST /apis/configs/rules')).toBe(1);
	expect(requested('PUT /apis/configs/rules/clash')).toBe(1);
	expect(rules.find((rule) => rule.name === 'clash')?.listen.port).toBe(18103);
});

test('deleting from the editor asks once, marks the form clean and returns to the overview', async () => {
	await render('#/rules/lab');
	type('rule-name', 'lab-2');
	click(button('Delete'));
	await settle();
	const question = confirmDialog()!;
	expect(question.textContent).toContain('Delete rule "lab"?');
	// Ctrl+S under the question does not save the form behind it.
	document.dispatchEvent(
		new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true })
	);
	await settle();
	expect(writes()).toEqual([]);
	click(button('Delete', question));
	await settle();
	expect(writes()).toEqual([{ method: 'DELETE', url: '/apis/configs/rules/lab', body: undefined }]);
	expect(confirmDialog()).toBeNull();
	expect(location.hash).toBe('#/');
	expect(target.querySelector('h1')?.textContent).toBe('Rules');
	expect(ruleNames()).toEqual(['office', 'mirror', 'db-tunnel']);
	expect(toasts.list.map((toast) => toast.message)).toEqual(['Rule deleted.']);
});

test('editor delete: an ordinary 400 keeps the dirty form; "saved, but" cleans it and returns to the overview', async () => {
	await render('#/rules/lab');
	const unload = () => {
		const event = new Event('beforeunload', { cancelable: true });
		window.dispatchEvent(event);
		return event.defaultPrevented;
	};
	type('rule-name', 'lab-2');
	fail.set('DELETE /apis/configs/rules/lab', 'rule "lab" is in use');
	click(button('Delete'));
	await settle();
	click(button('Delete', confirmDialog()!));
	await settle();
	expect(location.hash).toBe('#/rules/lab');
	expect(badge()).toBe('Unsaved changes');
	expect(target.querySelector('main [role="alert"]')?.textContent).toContain(
		'rule "lab" is in use'
	);
	expect(inputs()).toMatchObject({ 'rule-name': 'lab-2' });
	expect(unload()).toBe(true);
	expect(toasts.list).toEqual([]);
	expect(requested('GET /apis/configs/status')).toBe(1);

	fail.set('DELETE /apis/configs/rules/lab', RELOAD_FAILED);
	click(button('Delete'));
	await settle();
	click(button('Delete', confirmDialog()!));
	await settle();
	expect(writes().map((call) => `${call.method} ${call.url}`)).toEqual([
		'DELETE /apis/configs/rules/lab',
		'DELETE /apis/configs/rules/lab'
	]);
	expect(confirmDialog()).toBeNull();
	expect(location.hash).toBe('#/');
	expect(target.querySelector('h1')?.textContent).toBe('Rules');
	expect(ruleNames()).toEqual(['office', 'mirror', 'db-tunnel']);
	expect(toasts.list.map((toast) => [toast.kind, toast.message])).toEqual([
		['warning', RELOAD_FAILED]
	]);
	expect(unload()).toBe(false);
	expect(requested('GET /apis/configs/status')).toBe(2);
});

test('a save without an answer may have been applied: the banner says so and the draft stays', async () => {
	await render('#/new');
	const answer = vi.mocked(fetch).getMockImplementation()!;
	vi.mocked(fetch).mockImplementation(async (url, init) => {
		if (init?.method !== 'POST') return answer(url, init);
		calls.push({ method: 'POST', url: String(url), body: JSON.parse(String(init.body)) });
		throw new TypeError('Failed to fetch');
	});
	type('rule-name', 'lost');
	type('listen-port', '18110');
	await save();
	expect(requested('POST /apis/configs/rules')).toBe(1);
	const banner = target.querySelector('main [role="alert"]')!;
	expect(banner.textContent).toContain(
		'The request did not complete. The change may or may not have been applied.'
	);
	expect(location.hash).toBe('#/new');
	expect(badge()).toBe('Unsaved changes');
});

test('leaving the editor while its delete question is open closes it unanswered: nothing is deleted', async () => {
	await render('#/rules/lab');
	click(button('Delete'));
	await settle();
	expect(confirmDialog()?.textContent).toContain('Delete rule "lab"?');
	// Back or Forward while the question is open.
	expect(await router.navigate('#/stats')).toBe(true);
	await settle();
	expect(confirmDialog()).toBeNull();
	expect(writes()).toEqual([]);
	expect(location.hash).toBe('#/stats');
	expect(rules.some((rule) => rule.name === 'lab')).toBe(true);
});
