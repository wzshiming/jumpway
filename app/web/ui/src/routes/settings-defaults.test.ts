import { flushSync } from 'svelte';
import { expect, test } from 'vitest';
import type { TUN } from '../lib/types';
import {
	addressForm,
	badge,
	button,
	bypassForm,
	click,
	field,
	render,
	resetButtons,
	settle,
	tunForm,
	type,
	useSettingsHarness,
	writes
} from '../test/settingsHarness';

// Defaults: unset fields show them, and a reset brings them back.

let target: HTMLElement;
let tun: TUN;

useSettingsHarness({
	get target() {
		return target;
	},
	set target(value) {
		target = value;
	},
	get tun() {
		return tun;
	},
	set tun(value) {
		tun = value;
	}
});

test('unset fields show the defaults GET /defaults reports; a changed field offers a reset that brings the default back and leaves the form clean', async () => {
	// The TUN section is shown, the one typed into; the others are read while hidden.
	await render('#/settings/tun');
	expect(field('tun-name').value).toBe('jumpway');
	expect(field('tun-addresses').value).toBe('198.18.0.1/30\nfd00:6a77:7761::1/64');
	expect(field('tun-mtu').value).toBe('1500');
	expect(field('udp-idle').value).toBe('60');
	expect(target.querySelector<HTMLSelectElement>('#tproxy-backend')!.value).toBe('iptables');
	const sections = ['udp', 'dns', 'tun', 'tproxy'];
	for (const section of sections)
		expect(target.querySelector(`[data-settings-panel="${section}"]`)).not.toBeNull();
	expect(
		target.querySelectorAll(
			sections.map((section) => `[data-settings-panel="${section}"] [data-reset]`).join(', ')
		)
	).toHaveLength(0);

	type('tun-mtu', '1400');
	expect(resetButtons(tunForm())).toEqual(['Reset MTU to its default']);
	expect(badge(tunForm())).toBe('Unsaved changes');
	click(button('Reset MTU to its default', tunForm()));
	await settle();
	expect(field('tun-mtu').value).toBe('1500');
	expect(document.activeElement).toBe(field('tun-mtu'));
	expect(resetButtons(tunForm())).toEqual([]);
	expect(badge(tunForm())).toBeNull();

	// The default typed back is no change either, and saving leaves it unset.
	type('tun-name', 'jw');
	click(button('Save & Apply', tunForm()));
	await settle();
	type('tun-name', 'jumpway');
	click(button('Save & Apply', tunForm()));
	await settle();
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/tun', body: { name: 'jw' } },
		{ method: 'PUT', url: '/apis/configs/tun', body: {} }
	]);
	expect(tun).toEqual({});
});

test('the web UI address, the no-proxy lists and the IP location choices reset to their defaults too', async () => {
	await render('#/settings');
	// The fixture keeps the default address; its no-proxy list is its own.
	expect(resetButtons(addressForm())).toEqual([]);
	expect(resetButtons(bypassForm())).toEqual(['Reset Hosts / CIDRs to its default']);
	type('web-ui-port', '1099');
	expect(resetButtons(addressForm())).toEqual(['Reset Port to its default']);
	click(target.querySelector('#web-ui-port')!.closest('.min-w-0')!.querySelector('[data-reset]'));
	expect(field('web-ui-port').value).toBe('1088');
	await settle();
	expect(document.activeElement).toBe(field('web-ui-port'));
	expect(badge(addressForm())).toBeNull();

	click(bypassForm().querySelector('[data-reset]'));
	expect(field('no-proxy-list').value).toBe(
		[
			'127.0.0.0/8',
			'::1',
			'localhost',
			'*.local',
			'10.0.0.0/8',
			'172.16.0.0/12',
			'192.168.0.0/16',
			'169.254.0.0/16',
			'fe80::/10',
			'fc00::/7'
		].join('\n')
	);
	expect(resetButtons(bypassForm())).toEqual([]);
	expect(badge(bypassForm())).toBe('Unsaved changes');

	const ipLocation = target.querySelector('[data-ip-location]')!;
	expect(resetButtons(ipLocation)).toEqual([]);
	const interval = target.querySelector<HTMLSelectElement>('#ip-location-interval')!;
	interval.value = '24h';
	interval.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	expect(resetButtons(ipLocation)).toEqual(['Reset Update interval to its default']);
	click(ipLocation.querySelector('[data-reset]'));
	expect(interval.value).toBe('');
	expect(resetButtons(ipLocation)).toEqual([]);
});
