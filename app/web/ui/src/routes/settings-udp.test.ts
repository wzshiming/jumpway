import { flushSync } from 'svelte';
import { expect, test } from 'vitest';
import type { UDP } from '../lib/types';
import {
	badge,
	button,
	click,
	dnsForm,
	field,
	render,
	settle,
	shortcut,
	type,
	udpForm,
	unloadArmed,
	useSettingsHarness,
	writes
} from '../test/settingsHarness';

// UDP form.

let target: HTMLElement;
let udp: UDP;

useSettingsHarness({
	get target() {
		return target;
	},
	set target(value) {
		target = value;
	},
	get udp() {
		return udp;
	},
	set udp(value) {
		udp = value;
	}
});

test('UDP: stored settings load into their own form, which validates the idle, saves alone and is the only dirty form an unfocused Ctrl+S saves', async () => {
	udp = { nat: 'symmetric', idle: 120 };
	await render('#/settings');
	const mode = target.querySelector<HTMLSelectElement>('#udp-mode')!;
	const nat = target.querySelector<HTMLSelectElement>('#udp-nat')!;
	expect(mode.value).toBe('');
	expect(nat.value).toBe('symmetric');
	expect(field('udp-idle').value).toBe('120');
	expect(badge(udpForm())).toBeNull();
	expect(udpForm().getAttribute('aria-describedby')).toBe('udp-heading-help');

	type('udp-idle', 'x');
	expect(badge(udpForm())).toBe('Unsaved changes');
	expect(badge(dnsForm())).toBeNull();
	expect(unloadArmed()).toBe(true);
	click(button('Save & Apply', udpForm()));
	await settle();
	expect(writes()).toEqual([]);
	expect(field('udp-idle').getAttribute('aria-invalid')).toBe('true');
	expect(document.activeElement).toBe(field('udp-idle'));

	type('udp-idle', '');
	mode.value = 'direct';
	mode.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/udp', body: { mode: 'direct', nat: 'symmetric' } }
	]);
	expect(udp).toEqual({ mode: 'direct', nat: 'symmetric' });
	expect(badge(udpForm())).toBeNull();
	expect(unloadArmed()).toBe(false);
});
