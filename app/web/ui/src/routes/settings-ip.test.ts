import { flushSync } from 'svelte';
import { expect, test } from 'vitest';
import type { IP } from '../lib/types';
import {
	badge,
	button,
	click,
	dnsForm,
	ipForm,
	render,
	resetButtons,
	settle,
	unloadArmed,
	useSettingsHarness,
	writes
} from '../test/settingsHarness';

// IP: the family the other forms follow, and its own form.

let target: HTMLElement;
let ip: IP;

useSettingsHarness({
	get target() {
		return target;
	},
	set target(value) {
		target = value;
	},
	get ip() {
		return ip;
	},
	set ip(value) {
		ip = value;
	}
});

const compact = (element: Element | null | undefined) =>
	element?.textContent?.replace(/\s+/g, ' ').trim() ?? null;

test('UDP, DNS, fake IP, TUN and TPROXY say when they follow an IP settings that keeps one family', async () => {
	ip = { disable_ipv6: true } as IP;
	await render('#/settings/dns');
	const notes = () =>
		Array.from(target.querySelectorAll<HTMLElement>('[data-family-note]')).map(
			(note) => note.closest<HTMLElement>('[data-settings-panel]')!.dataset.settingsPanel
		);
	expect(notes()).toEqual(['udp', 'dns', 'fake-ip', 'tun', 'tproxy']);
	const note = target.querySelector<HTMLElement>('[data-settings-panel="dns"] [data-family-note]')!;
	expect(compact(note)).toBe('Only IPv4 is used here, following the IP settings.');
	expect(note.querySelector('a')?.getAttribute('href')).toBe('#/settings/ip');
});

test('IP: the stored family loads into its own form, which saves alone the flag disabling the other family', async () => {
	ip = { disable_ipv6: true };
	await render('#/settings');
	const family = target.querySelector<HTMLSelectElement>('#ip-family')!;
	expect(family.value).toBe('ipv4');
	expect(resetButtons(ipForm())).toEqual(['Reset IP families to its default']);
	expect(badge(ipForm())).toBeNull();
	expect(ipForm().getAttribute('aria-describedby')).toBe('ip-heading-help');

	family.value = 'ipv6';
	family.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	expect(badge(ipForm())).toBe('Unsaved changes');
	expect(badge(dnsForm())).toBeNull();
	expect(unloadArmed()).toBe(true);
	click(button('Save & Apply', ipForm()));
	await settle();
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/ip', body: { disable_ipv4: true } }
	]);
	expect(ip).toEqual({ disable_ipv4: true });
	expect(badge(ipForm())).toBeNull();
	expect(unloadArmed()).toBe(false);

	click(button('Reset IP families to its default', ipForm()));
	await settle();
	expect(family.value).toBe('');
	click(button('Save & Apply', ipForm()));
	await settle();
	expect(ip).toEqual({});
});
