import { expect, test, vi } from 'vitest';
import { status } from '../lib/status.svelte';
import { toasts } from '../lib/toast.svelte';
import type { Address, NoProxy } from '../lib/types';
import {
	addressForm,
	alerts,
	badge,
	button,
	click,
	field,
	MOVED,
	notice,
	render,
	requested,
	settle,
	shortcut,
	stubApi,
	teardown,
	type,
	UNCONFIRMED,
	UNCONFIRMED_AT,
	UNKNOWN,
	useSettingsHarness,
	writes
} from '../test/settingsHarness';

// Web UI address: validation, moved and unconfirmed listeners, and lost answers.

let target: HTMLElement;
let webUI: Address;
let statusAddress: string;
let statusRunning: boolean;
let down: Set<string>;
let lost: Set<string>;
let delay: Map<string, Promise<void>>;
let stopOnMove: boolean;
let bindFails: boolean;

useSettingsHarness({
	get target() {
		return target;
	},
	set target(value) {
		target = value;
	},
	get webUI() {
		return webUI;
	},
	set webUI(value) {
		webUI = value;
	},
	get statusAddress() {
		return statusAddress;
	},
	set statusAddress(value) {
		statusAddress = value;
	},
	get statusRunning() {
		return statusRunning;
	},
	set statusRunning(value) {
		statusRunning = value;
	},
	get down() {
		return down;
	},
	set down(value) {
		down = value;
	},
	get lost() {
		return lost;
	},
	set lost(value) {
		lost = value;
	},
	get delay() {
		return delay;
	},
	set delay(value) {
		delay = value;
	},
	get stopOnMove() {
		return stopOnMove;
	},
	set stopOnMove(value) {
		stopOnMove = value;
	},
	get bindFails() {
		return bindFails;
	},
	set bindFails(value) {
		bindFails = value;
	}
});

test('port 70000 is rejected before any request; an unfocused Ctrl+S saves the only dirty form', async () => {
	await render('#/settings');
	type('web-ui-port', '70000');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(writes()).toEqual([]);
	expect(field('web-ui-port').getAttribute('aria-invalid')).toBe('true');
	expect(document.activeElement).toBe(field('web-ui-port'));
	expect(target.querySelector('#web-ui-port-error')?.textContent).toBe(
		'Port must be a whole number between 0 and 65535.'
	);
	type('web-ui-port', '1088');
	expect(target.querySelector('#web-ui-port-error')).toBeNull();
	expect(badge(addressForm())).toBeNull();

	type('no-proxy-env', 'NO_PROXY');
	(document.activeElement as HTMLElement | null)?.blur();
	expect(document.activeElement).toBe(document.body);
	await shortcut();
	expect(writes().map((call) => `${call.method} ${call.url}`)).toEqual([
		'PUT /apis/configs/no-proxy'
	]);
	expect((writes()[0].body as NoProxy).from_env).toEqual(['NO_PROXY']);
});

test('a changed port shows a persistent moved link keeping ?lang= and the hash; status failures do not replace it', async () => {
	await render('?lang=en#/settings');
	stopOnMove = true;
	type('web-ui-port', '1099');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/web-ui', body: { host: '127.0.0.1', port: 1099 } }
	]);
	expect(badge(addressForm())).toBeNull();
	expect(toasts.list.map((toast) => toast.message)).toEqual(['Saved and applied.']);
	expect(alerts()).toEqual(['The web UI has moved to 127.0.0.1:1099']);
	const link = notice()!.querySelector('a')!;
	expect(link.getAttribute('href')).toBe('http://127.0.0.1:1099/?lang=en#/settings');
	expect(target.querySelector('main')?.textContent).not.toContain('Cannot reach JumpWay.');

	// The old listener is gone: polls keep failing (the first one backed off to 20 s), the notice
	// stays and no generic banner replaces it.
	await vi.advanceTimersByTimeAsync(20_000);
	expect(requested('GET /apis/configs/status')).toBeGreaterThanOrEqual(3);
	expect(alerts()).toEqual(['The web UI has moved to 127.0.0.1:1099']);
	expect(target.querySelector('[data-state="unknown"]')).not.toBeNull();

	click(target.querySelector('nav a[href="#/yaml"]'));
	await settle();
	expect(location.hash).toBe('#/yaml');
	expect(alerts()).toEqual(['The web UI has moved to 127.0.0.1:1099']);
});

test('port 0 takes the new address from the status reply, or reports it unknown when none arrives', async () => {
	await render('#/settings');
	type('web-ui-port', '0');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(writes()[0].body).toEqual({ host: '127.0.0.1', port: 0 });
	expect(alerts()).toEqual(['The web UI has moved to 127.0.0.1:43210']);
	expect(notice()!.querySelector('a')?.getAttribute('href')).toBe(
		'http://127.0.0.1:43210/#/settings'
	);
	teardown();

	stubApi();
	stopOnMove = true;
	await render('#/settings');
	type('web-ui-port', '0');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(alerts()).toEqual([UNKNOWN]);
	expect(notice()!.querySelector('a')).toBeNull();
	expect(target.querySelector('main')?.textContent).not.toContain('Cannot reach JumpWay.');
});

test('a port whose bind fails is saved but never moved: the candidate stays unconfirmed while the listener is gone or stopped, and a running answer confirms it', async () => {
	await render('#/settings');
	bindFails = true;
	down.add('GET /apis/configs/status');
	type('web-ui-port', '1099');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(writes()[0].body).toEqual({ host: '127.0.0.1', port: 1099 });
	expect(toasts.list.map((toast) => [toast.kind, toast.message])).toEqual([
		['warning', 'saved, but web_ui: listen tcp 127.0.0.1:1099: bind: address already in use']
	]);
	expect(badge(addressForm())).toBeNull();
	// The reload failed and nothing answers: the requested address is a candidate, not a move.
	expect(alerts()).toEqual([UNCONFIRMED_AT]);
	const href = () => notice()!.querySelector('a')?.getAttribute('href');
	expect(href()).toBe('http://127.0.0.1:1099/#/settings');

	// A listener answers here again but reports the web UI stopped: still unconfirmed. The poll
	// after the refused refresh is backed off to 20 s.
	down.clear();
	await vi.advanceTimersByTimeAsync(20_000);
	expect(status.data).toMatchObject({ address: '127.0.0.1:1099', running: false });
	expect(alerts()).toEqual([UNCONFIRMED_AT]);
	expect(href()).toBe('http://127.0.0.1:1099/#/settings');

	// Fixed from the tray: the web UI runs at the requested address.
	statusRunning = true;
	await vi.advanceTimersByTimeAsync(10_000);
	expect(alerts()).toEqual([MOVED]);
	expect(href()).toBe('http://127.0.0.1:1099/#/settings');
});

test('a status answer reporting the web UI stopped demotes a moved claim to unconfirmed; a running one restores it', async () => {
	await render('#/settings');
	stopOnMove = true;
	type('web-ui-port', '1099');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(alerts()).toEqual([MOVED]);

	down.clear();
	statusRunning = false;
	// The poll after the refused refresh is backed off to 20 s.
	await vi.advanceTimersByTimeAsync(20_000);
	expect(alerts()).toEqual([UNCONFIRMED_AT]);
	expect(notice()!.querySelector('a')?.getAttribute('href')).toBe(
		'http://127.0.0.1:1099/#/settings'
	);

	statusRunning = true;
	await vi.advanceTimersByTimeAsync(10_000);
	expect(alerts()).toEqual([MOVED]);
});

test('port 0 whose bind fails is saved but unconfirmed, never linked as :0; the notice clears once a listener answers here again', async () => {
	await render('#/settings');
	bindFails = true;
	type('web-ui-port', '0');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(writes()[0].body).toEqual({ host: '127.0.0.1', port: 0 });
	expect(toasts.list.map((toast) => [toast.kind, toast.message])).toEqual([
		['warning', 'saved, but web_ui: listen tcp 127.0.0.1:0: bind: address already in use']
	]);
	expect(badge(addressForm())).toBeNull();
	expect(alerts()).toEqual([UNCONFIRMED]);
	expect(notice()!.querySelector('a')).toBeNull();
	expect(target.querySelector('main a[href*=":0/"]')).toBeNull();

	// The polls keep answering the unbound address; nothing to link to yet.
	await vi.advanceTimersByTimeAsync(10_000);
	expect(alerts()).toEqual([UNCONFIRMED]);
	expect(target.querySelector('main a[href*=":0/"]')).toBeNull();

	// Fixed from the tray: the listener is back on this origin.
	statusAddress = location.host;
	statusRunning = true;
	await vi.advanceTimersByTimeAsync(10_000);
	expect(alerts()).toEqual([]);
});

test('a host the URL parser would repair into another site is never linked, whatever the backend does with it', async () => {
	await render('#/settings');
	type('web-ui-host', '//other.example');
	type('web-ui-port', '1099');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(writes()[0].body).toEqual({ host: '//other.example', port: 1099 });
	expect(alerts()).toEqual([UNKNOWN]);
	expect(target.querySelector('main a[href*="other.example"]')).toBeNull();
	expect(notice()!.querySelector('a')).toBeNull();
});

test('a network failure never claims saved: the address draft stays dirty and a candidate link says where the page may be', async () => {
	await render('#/settings');
	down.add('PUT /apis/configs/web-ui');
	type('web-ui-port', '1099');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(requested('PUT /apis/configs/web-ui')).toBe(1);
	expect(toasts.list).toEqual([]);
	expect(badge(addressForm())).toBe('Unsaved changes');
	expect(field('web-ui-port').value).toBe('1099');
	expect(alerts()).toEqual([
		'The request did not complete. The change may or may not have been applied. If it was applied, the web UI is now at 127.0.0.1:1099'
	]);
	expect(notice()!.querySelector('a')?.getAttribute('href')).toBe(
		'http://127.0.0.1:1099/#/settings'
	);

	// The old listener answers the next poll, so the write did not move anything.
	await vi.advanceTimersByTimeAsync(10_000);
	expect(alerts()).toEqual([]);
	expect(badge(addressForm())).toBe('Unsaved changes');

	down.clear();
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(requested('PUT /apis/configs/web-ui')).toBe(2);
	expect(badge(addressForm())).toBeNull();
	expect(alerts()).toEqual(['The web UI has moved to 127.0.0.1:1099']);
});

test('a status answer requested before the write cannot dismiss the candidate link, even when it arrives after the lost answer', async () => {
	let release!: () => void;
	delay.set('GET /apis/configs/status', new Promise<void>((resolve) => (release = resolve)));
	await render('#/settings');
	expect(requested('GET /apis/configs/status')).toBe(1);
	expect(status.loading).toBe(true);

	// The write lands and closes the old listener, but its answer is lost on the way back.
	stopOnMove = true;
	lost.add('PUT /apis/configs/web-ui');
	type('web-ui-port', '1099');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(webUI).toEqual({ host: '127.0.0.1', port: 1099 });
	expect(badge(addressForm())).toBe('Unsaved changes');
	const maybe =
		'The request did not complete. The change may or may not have been applied. If it was applied, the web UI is now at 127.0.0.1:1099';
	expect(alerts()).toEqual([maybe]);
	const href = () => notice()!.querySelector('a')?.getAttribute('href');
	expect(href()).toBe('http://127.0.0.1:1099/#/settings');

	// The poll that started before the save answers now: it only describes the old listener.
	release();
	await settle();
	expect(status.loading).toBe(false);
	expect(status.data?.address).toBe(location.host);
	expect(alerts()).toEqual([maybe]);
	expect(href()).toBe('http://127.0.0.1:1099/#/settings');

	// Later polls fail: the old listener is gone, and the link is the only way to the new one.
	await vi.advanceTimersByTimeAsync(10_000);
	expect(requested('GET /apis/configs/status')).toBe(2);
	expect(alerts()[0]).toBe(maybe);
	expect(href()).toBe('http://127.0.0.1:1099/#/settings');
});
