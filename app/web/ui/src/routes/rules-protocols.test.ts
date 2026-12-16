import { unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { protocolRulesFixture } from '../../e2e/fixtures/api';
import type { Address, Rule } from '../lib/types';
import {
	LEGACY,
	CIPHERS,
	choose,
	save,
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

// Listen protocols: a checkbox per scheme, shared credentials, one custom row per checked scheme.

let target: HTMLElement;
let app: MountedApp | null = null;
let rules: Rule[];
let webUI: Address;
let calls: Call[];
let fail: ApiState['fail'];
let delay: ApiState['delay'];

const { writes } = callLog(() => calls);
const { field, type, select, toggle, form, badge, inputs, options, mode, checkedTypes, group } =
	rulesDom(() => target);

function stubApi() {
	({ rules, webUI, calls, fail, delay } = freshApi());
	stubFetch(() => ({ rules, webUI, calls, fail, delay }));
}

async function render(hash: string) {
	({ target, app } = await mountApp(hash));
}
const reopen = async (hash: string) => {
	unmount(app!);
	app = null;
	target.remove();
	await render(hash);
};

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

test('a legacy rule checks HTTP, SOCKS5, SOCKS4 and SSH; checking Shadowsocks adds its row with a default cipher; the body lists exactly the checked ones and reopens so', async () => {
	await render('#/rules/lab');
	expect(checkedTypes()).toEqual(['http', 'socks5', 'socks4', 'ssh']);
	expect(
		Array.from(group('Protocols')!.querySelectorAll('label')).map((label) =>
			label.textContent?.trim()
		)
	).toEqual(['HTTP', 'SOCKS5', 'SOCKS4', 'SSH', 'Shadowsocks']);
	expect(group('HTTP')).not.toBeUndefined();
	expect(group('SSH')).not.toBeUndefined();
	expect(group('Shadowsocks')).toBeUndefined();
	expect(field('protocol-http-custom').checked).toBe(false);
	expect(target.querySelector('#protocol-http-username')).toBeNull();
	expect(badge()).toBeNull();

	toggle('protocol-ss', true);
	expect(badge()).toBe('Unsaved changes');
	const cipher = () => target.querySelector<HTMLSelectElement>('#protocol-ss-cipher');
	expect(group('Shadowsocks')!.contains(cipher())).toBe(true);
	expect(cipher()?.className).toBe('input');
	expect(form()!.querySelector('label[for="protocol-ss-cipher"]')?.textContent).toBe('Cipher');
	expect(cipher()?.value).toBe('aes-256-gcm');
	expect(options('protocol-ss-cipher')).toEqual(CIPHERS);
	for (const type of ['http', 'socks5', 'socks4', 'ssh']) toggle(`protocol-${type}`, false);
	expect(checkedTypes()).toEqual(['ss']);
	expect(group('HTTP')).toBeUndefined();
	select('protocol-ss-cipher', 'chacha20-ietf-poly1305');
	await save();
	expect(writes()).toEqual([
		{
			method: 'PUT',
			url: '/apis/configs/rules/lab',
			body: {
				name: 'lab',
				disabled: true,
				listen: {
					host: '127.0.0.1',
					port: 18100,
					username: 'demo',
					password: 'placeholder',
					protocols: [{ type: 'ss', cipher: 'chacha20-ietf-poly1305' }]
				},
				forward: {}
			}
		}
	]);
	expect(badge()).toBeNull();

	await reopen('#/rules/lab');
	expect(checkedTypes()).toEqual(['ss']);
	expect(cipher()?.value).toBe('chacha20-ietf-poly1305');
	expect(field('protocol-ss-custom').checked).toBe(false);
	expect(badge()).toBeNull();
});

test('custom credentials live under the protocol legend: SOCKS4 takes a username only, empty fields inherit, and unchecking custom or the scheme keeps the typed draft but sends nothing', async () => {
	rules.push(...structuredClone(protocolRulesFixture));
	await render('#/rules/mixed');
	expect(checkedTypes()).toEqual(['http', 'socks5']);
	expect(inputs()).toMatchObject({
		'listen-username': 'demo',
		'listen-password': 'placeholder',
		'protocol-http-custom': false,
		'protocol-socks5-custom': true,
		'protocol-socks5-username': 'socks-user',
		'protocol-socks5-password': 'socks-pass'
	});
	expect(field('protocol-socks5-password').type).toBe('password');
	expect(group('SOCKS5')!.querySelector('label[for="protocol-socks5-password"]')?.textContent).toBe(
		'Password'
	);
	expect(form()!.querySelectorAll('label[for$="-password"]')).toHaveLength(2);
	expect(target.querySelector('#protocol-http-username')).toBeNull();

	toggle('protocol-socks4', true);
	toggle('protocol-socks4-custom', true);
	expect(group('SOCKS4')!.querySelector('#protocol-socks4-username')).not.toBeNull();
	expect(target.querySelector('#protocol-socks4-password')).toBeNull();
	type('protocol-socks4-username', 'legacy-user');
	toggle('protocol-http-custom', true);
	type('protocol-http-username', 'web');
	toggle('protocol-http-custom', false);
	expect(target.querySelector('#protocol-http-username')).toBeNull();
	toggle('protocol-socks5', false);
	expect(group('SOCKS5')).toBeUndefined();
	await save();
	expect((writes()[0].body as Rule).listen).toEqual({
		host: '127.0.0.1',
		port: 18201,
		username: 'demo',
		password: 'placeholder',
		protocols: [{ type: 'http' }, { type: 'socks4', username: 'legacy-user' }]
	});

	toggle('protocol-socks5', true);
	expect(field('protocol-socks5-username').value).toBe('socks-user');
	toggle('protocol-http-custom', true);
	expect(field('protocol-http-username').value).toBe('web');
	choose(mode('forward'));
	expect(target.querySelector('#protocol-http')).toBeNull();
	expect(target.querySelector('#listen-username')).toBeNull();
	type('target-port', '5432');
	await save();
	expect((writes()[1].body as Rule).listen).toEqual({ host: '127.0.0.1', port: 18201 });
	choose(mode('proxy'));
	expect(checkedTypes()).toEqual(['http', 'socks5', 'socks4']);
	expect(field('protocol-http-username').value).toBe('web');
	expect(field('protocol-socks5-password').value).toBe('socks-pass');
});

test('#/new refuses an empty protocol selection and a Shadowsocks row without an effective password, focusing and labelling the field to fix', async () => {
	await render('#/new');
	type('rule-name', 'p');
	for (const type of ['http', 'socks5', 'socks4', 'ssh']) toggle(`protocol-${type}`, false);
	await save();
	expect(writes()).toEqual([]);
	expect(field('protocol-http').getAttribute('aria-invalid')).toBe('true');
	expect(document.activeElement).toBe(field('protocol-http'));
	expect(target.querySelector('#protocols-error')?.textContent).toBe(
		'Select at least one protocol.'
	);
	expect(field('protocol-http').getAttribute('aria-describedby')).toBe('protocols-error');
	toggle('protocol-ss', true);
	expect(target.querySelector('#protocols-error')).toBeNull();
	expect(field('protocol-http').hasAttribute('aria-invalid')).toBe(false);

	await save();
	expect(writes()).toEqual([]);
	expect(field('listen-password').getAttribute('aria-invalid')).toBe('true');
	expect(document.activeElement).toBe(field('listen-password'));
	expect(target.querySelector('#listen-password-error')?.textContent).toBe(
		'Shadowsocks needs a password.'
	);
	// The error follows the effective field: a custom row answers for its own password.
	toggle('protocol-ss-custom', true);
	expect(target.querySelector('#listen-password-error')).toBeNull();
	expect(target.querySelector('#protocol-ss-password-error')?.textContent).toBe(
		'Shadowsocks needs a password.'
	);
	type('protocol-ss-password', 'own');
	expect(target.querySelector('#protocol-ss-password-error')).toBeNull();
	await save();
	expect(writes()).toEqual([
		{
			method: 'POST',
			url: '/apis/configs/rules',
			body: {
				name: 'p',
				listen: {
					host: '127.0.0.1',
					port: 0,
					protocols: [{ type: 'ss', password: 'own', cipher: 'aes-256-gcm' }]
				},
				forward: {}
			}
		}
	]);
	expect(location.hash).toBe('#/rules/p');
	expect(field('protocol-ss-password').value).toBe('own');
});

test('a legacy flat cipher reopens as a checked Shadowsocks row, an alias as its own option; saving moves the cipher into the ss entry and forward mode hides but keeps it', async () => {
	rules.find((rule) => rule.name === 'lab')!.listen.cipher = 'AES_256_GCM';
	await render('#/rules/lab');
	expect(checkedTypes()).toEqual(['http', 'socks5', 'socks4', 'ssh', 'ss']);
	const cipher = () => target.querySelector<HTMLSelectElement>('#protocol-ss-cipher')!;
	expect(cipher().value).toBe('AES_256_GCM');
	expect(cipher().selectedOptions[0]?.textContent).toBe('AES_256_GCM');
	expect(options('protocol-ss-cipher')).toEqual(['AES_256_GCM', ...CIPHERS]);
	expect(badge()).toBeNull();
	type('listen-port', '18110');
	await save();
	expect((writes()[0].body as Rule).listen).toEqual({
		host: '127.0.0.1',
		port: 18110,
		username: 'demo',
		password: 'placeholder',
		protocols: [...LEGACY, { type: 'ss', cipher: 'AES_256_GCM' }]
	});
	select('protocol-ss-cipher', 'aes-128-gcm');
	expect(options('protocol-ss-cipher')).toEqual(CIPHERS);

	choose(mode('forward'));
	expect(target.querySelector('#protocol-ss-cipher')).toBeNull();
	type('target-port', '5432');
	await save();
	expect((writes()[1].body as Rule).listen).toEqual({ host: '127.0.0.1', port: 18110 });
	choose(mode('proxy'));
	expect(cipher().value).toBe('aes-128-gcm');
	expect(field('listen-password').value).toBe('placeholder');
	await save();
	expect((writes()[2].body as Rule).listen.protocols).toEqual([
		...LEGACY,
		{ type: 'ss', cipher: 'aes-128-gcm' }
	]);
});
