import { unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { toasts } from '../lib/toast.svelte';
import type { Address, Rule } from '../lib/types';
import {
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

// Inline validation before any request: required fields, names, the web UI
// address clash, hop URLs and credentials the server would refuse.

let target: HTMLElement;
let app: MountedApp | null = null;
let rules: Rule[];
let webUI: Address;
let calls: Call[];
let fail: ApiState['fail'];
let delay: ApiState['delay'];

const { writes, requested } = callLog(() => calls);
const { field, type, toggle, button, badge, inputs, errorText } = rulesDom(() => target);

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

test('#/new validates before any request and focuses the first invalid field', async () => {
	await render('#/new');
	expect(target.querySelector('h1')?.textContent).toBe('New rule');
	expect(button('Delete')).toBeUndefined();
	expect(inputs()).toMatchObject({
		'rule-name': '',
		'listen-host': '127.0.0.1',
		'listen-port': '0'
	});

	type('listen-username', 'keep-me');
	type('listen-port', '70000');
	choose(target.querySelector<HTMLInputElement>('input[name="mode"][value="forward"]')!);
	expect(target.querySelector('#listen-username')).toBeNull();
	expect(target.querySelector('main')?.textContent).toContain(
		'Credentials apply to proxy rules only'
	);
	expect(target.querySelector('#target-port')).not.toBeNull();
	await save();
	expect(writes()).toEqual([]);
	expect(field('rule-name').getAttribute('aria-invalid')).toBe('true');
	expect(document.activeElement).toBe(field('rule-name'));
	expect(target.querySelector('#rule-name-error')?.textContent).toBe('Rule name is required.');
	expect(target.querySelector('#listen-port-error')?.textContent).toBe(
		'Port must be a whole number between 0 and 65535.'
	);
	expect(target.querySelector('#target-port-error')?.textContent).toBe(
		'Port must be a whole number between 1 and 65535.'
	);

	type('rule-name', ' tunnel ');
	expect(target.querySelector('#rule-name-error')).toBeNull();
	expect(field('rule-name').hasAttribute('aria-invalid')).toBe(false);
	// The credentials draft survives a round trip through forward mode.
	choose(target.querySelector<HTMLInputElement>('input[name="mode"][value="proxy"]')!);
	expect(field('listen-username').value).toBe('keep-me');
});

test('a name that repeats another rule or contains "/" is refused inline before any request', async () => {
	await render('#/rules/mirror');
	type('rule-name', ' office ');
	await save();
	expect(writes()).toEqual([]);
	expect(errorText('rule-name')).toBe('A rule with this name already exists.');
	expect(field('rule-name').getAttribute('aria-invalid')).toBe('true');
	expect(document.activeElement).toBe(field('rule-name'));
	expect(badge()).toBe('Unsaved changes');
	type('rule-name', 'office/2');
	expect(errorText('rule-name')).toBeNull();
	await save();
	expect(writes()).toEqual([]);
	expect(errorText('rule-name')).toBe('Names must not contain "/".');
	// Its own saved name is not a clash, so the rename below goes through.
	type('rule-name', 'mirror');
	type('listen-port', '18097');
	await save();
	expect(writes()).toEqual([]);
	expect(errorText('listen-port')).toBe('Already used by rule "office".');
	expect(document.activeElement).toBe(field('listen-port'));
	type('listen-port', '1088');
	await save();
	expect(writes()).toEqual([]);
	expect(errorText('listen-port')).toBe('Already used by the web UI.');
	type('listen-port', '18098');
	type('rule-name', 'mirror-2');
	await save();
	expect(writes().map((call) => `${call.method} ${call.url}`)).toEqual([
		'PUT /apis/configs/rules/mirror'
	]);
	expect(location.hash).toBe('#/rules/mirror-2');
});

test('the web UI clash reads the configured address, not the bound one; when it cannot be read the server decides', async () => {
	// Configured on the wildcard host, bound (per status) on 127.0.0.1:1088: the server accepts this.
	webUI = { host: '0.0.0.0', port: 1088 };
	await render('#/rules/mirror');
	expect(requested('GET /apis/configs/web-ui')).toBe(1);
	type('listen-port', '1088');
	await save();
	expect(errorText('listen-port')).toBeNull();
	expect(writes().map((call) => `${call.method} ${call.url}`)).toEqual([
		'PUT /apis/configs/rules/mirror'
	]);

	unmount(app!);
	app = null;
	target.remove();
	toasts.clear();
	stubApi();
	fail.set('GET /apis/configs/web-ui', 'boom');
	await render('#/rules/office');
	expect(toasts.list).toEqual([]);
	type('listen-port', '1088');
	await save();
	expect(errorText('listen-port')).toBeNull();
	expect(writes().map((call) => `${call.method} ${call.url}`)).toEqual([
		'PUT /apis/configs/rules/office'
	]);
});

test('a hop URL without a scheme or left blank is marked inline and focused; fixing it clears the mark', async () => {
	await render('#/rules/office');
	const urls = () =>
		Array.from(target.querySelectorAll<HTMLInputElement>('input[id^="exit-url-"]'));
	type(urls()[0].id, '127.0.0.1:1080');
	click(button('Add hop', target.querySelector('#exit-hint')!.parentElement!));
	await settle();
	expect(urls()).toHaveLength(4);
	await save();
	expect(writes()).toEqual([]);
	expect(urls()[0].getAttribute('aria-invalid')).toBe('true');
	expect(urls()[0].getAttribute('aria-describedby')).toBe(urls()[0].id + '-error');
	expect(errorText(urls()[0].id)).toBe('Include the scheme (e.g. socks5://host:1080).');
	expect(document.activeElement).toBe(urls()[0]);
	expect(urls()[1].hasAttribute('aria-invalid')).toBe(false);
	expect(urls()[3].getAttribute('aria-invalid')).toBe('true');
	expect(errorText(urls()[3].id)).toBe('Enter a proxy URL.');
	type(urls()[0].id, 'socks5://127.0.0.1:1080');
	expect(urls()[0].hasAttribute('aria-invalid')).toBe(false);
	expect(errorText(urls()[0].id)).toBeNull();
	expect(errorText(urls()[3].id)).toBe('Enter a proxy URL.');
	type(urls()[3].id, 'ssh://ops@entry.example:22');
	expect(errorText(urls()[3].id)).toBeNull();
	await save();
	expect((writes()[0].body as Rule).forward.way).toEqual([
		{ lb: ['socks5://127.0.0.1:1080'] },
		{ lb: ['ssh://ops@bastion.example:22', 'ssh://ops@bastion-2.example:22'] },
		{ lb: ['ssh://ops@entry.example:22'] }
	]);
});

test('credentials the server would refuse are marked on the field to fix: a ":" in a username, a password no username covers', async () => {
	await render('#/rules/lab');
	type('listen-username', 'us:er');
	toggle('protocol-http-custom', true);
	type('protocol-http-password', 'web-pass');
	await save();
	expect(writes()).toEqual([]);
	expect(errorText('listen-username')).toBe('Usernames must not contain ":".');
	expect(document.activeElement).toBe(field('listen-username'));
	// The HTTP row inherits the shared username, so its own password is covered.
	expect(errorText('protocol-http-password')).toBeNull();
	type('listen-username', '');
	expect(errorText('listen-username')).toBeNull();
	await save();
	expect(writes()).toEqual([]);
	expect(errorText('protocol-http-password')).toBe('Set a username for this password.');
	expect(errorText('listen-password')).toBe('Set a username for this password.');
	expect(document.activeElement).toBe(field('listen-password'));
	// Errors stay on the fields they were found on until the next save reads the whole form.
	type('protocol-http-username', 'web');
	expect(errorText('protocol-http-password')).toBe('Set a username for this password.');
	// Shadowsocks reading the shared password is what lets it stand without a username.
	toggle('protocol-ss', true);
	await save();
	expect(errorText('protocol-http-password')).toBeNull();
	expect(errorText('listen-password')).toBeNull();
	expect((writes()[0].body as Rule).listen).toEqual({
		host: '127.0.0.1',
		port: 18100,
		password: 'placeholder',
		protocols: [
			{ type: 'http', username: 'web', password: 'web-pass' },
			{ type: 'socks5' },
			{ type: 'socks4' },
			{ type: 'ssh' },
			{ type: 'ss', cipher: 'aes-256-gcm' }
		]
	});
});
