import { flushSync } from 'svelte';
import { expect, test } from 'vitest';
import type { FakeIP } from '../lib/types';
import {
	badge,
	dnsForm,
	fakeIPForm,
	field,
	render,
	resetButtons,
	shortcut,
	tproxyForm,
	tunForm,
	type,
	useSettingsHarness,
	writes
} from '../test/settingsHarness';

// The fake IP, a section of its own, which the TUN and the TPROXY entry answer by.

let target: HTMLElement;
let fakeIP: FakeIP;

useSettingsHarness({
	get target() {
		return target;
	},
	set target(value) {
		target = value;
	},
	get fakeIP() {
		return fakeIP;
	},
	set fakeIP(value) {
		fakeIP = value;
	}
});

const choose = (id: string, value: string) => {
	const select = target.querySelector<HTMLSelectElement>('#' + id)!;
	select.value = value;
	select.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
};

test('fake IP shows its ranges and filter filled with the defaults, saves what differs from them and keeps them while off', async () => {
	fakeIP = { enabled: true, filter: ['*.corp'] };
	await render('#/settings/fake-ip');
	expect(field('fake-ip-enabled').value).toBe('on');
	expect(field('fake-ip-ranges').value).toBe('198.19.0.0/16\nfd00:6a77:7761:1::/64');
	expect(field('fake-ip-filter').value).toBe('*.corp');
	expect(resetButtons(fakeIPForm())).toEqual([
		'Reset Fake addresses to its default',
		'Reset Domains with real addresses to its default'
	]);
	// Neither DNS nor the entries have fake IP fields of their own.
	for (const form of [dnsForm(), tunForm(), tproxyForm()])
		expect(form.querySelector('[id*="fake"]')).toBeNull();

	type('fake-ip-ranges', '198.19.0.0/16\n10.0.0.0/8');
	expect(badge(fakeIPForm())).toBe('Unsaved changes');
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	expect(writes()).toEqual([]);
	expect(target.querySelector('#fake-ip-ranges-error')?.textContent).toBe(
		'Enter at most one range per IP family.'
	);

	type('fake-ip-ranges', '10.200.0.0/16');
	choose('fake-ip-enabled', '');
	// Lists of its own stay shown, and saved, while fake IP is off.
	expect(target.querySelector('#fake-ip-ranges')).not.toBeNull();
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	const want = { ranges: ['10.200.0.0/16'], filter: ['*.corp'] };
	expect(writes()).toEqual([{ method: 'PUT', url: '/apis/configs/fake-ip', body: want }]);
	expect(fakeIP).toEqual(want);
	expect(badge(fakeIPForm())).toBeNull();
});

test('off with the default lists, only the switch shows', async () => {
	fakeIP = {};
	await render('#/settings/fake-ip');
	expect(field('fake-ip-enabled').value).toBe('');
	expect(target.querySelector('#fake-ip-ranges')).toBeNull();
	choose('fake-ip-enabled', 'on');
	expect(field('fake-ip-ranges').value).toBe('198.19.0.0/16\nfd00:6a77:7761:1::/64');
	await shortcut();
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/fake-ip', body: { enabled: true } }
	]);
});
