import { flushSync } from 'svelte';
import { expect, test } from 'vitest';
import { changedSwitches, optionSets, compatibilitySwitches } from '../lib/compatibility';
import type { CompatibilityOption } from '../lib/types';
import {
	button,
	click,
	compatibilityForm,
	render,
	settle,
	unloadArmed,
	useSettingsHarness,
	writes
} from '../test/settingsHarness';

// Compatibility: a switch per option, saving only the switches that changed.

let target: HTMLElement;
let compatibility: CompatibilityOption[];
let fail: Map<string, string>;

useSettingsHarness({
	get target() {
		return target;
	},
	set target(value) {
		target = value;
	},
	get compatibility() {
		return compatibility;
	},
	set compatibility(value) {
		compatibility = value;
	},
	get fail() {
		return fail;
	},
	set fail(value) {
		fail = value;
	}
});

const compact = (element: Element | null | undefined) =>
	element?.textContent?.replace(/\s+/g, ' ').trim() ?? null;
const tailscale = () => target.querySelector<HTMLInputElement>('#compatibility-tailscale')!;
const toggle = (input: HTMLInputElement) => {
	input.click();
	flushSync();
};

test('the switches are what the compatibility send, and only a change is written', () => {
	const listed: CompatibilityOption[] = [
		{ name: 'a', default: false, enabled: true, tunnel: false },
		{ name: 'b', default: true, enabled: true, tunnel: false }
	];
	const saved = compatibilitySwitches(listed);
	expect(saved).toEqual({ a: true, b: true });
	expect(changedSwitches(saved, { a: true, b: true })).toEqual({});
	expect(changedSwitches(saved, { a: false, b: true })).toEqual({ a: false });
	expect(
		optionSets({ ...listed[0], sets: { z: ['10.0.0.0/8'], y: ['192.0.2.0/24', '2001:db8::/32'] } })
	).toBe('@y = 192.0.2.0/24, 2001:db8::/32; @z = 10.0.0.0/8');
});

test('Compatibility: each option is a switch that says what it adds, and saving turns it on', async () => {
	await render('#/settings/compatibility');
	const panel = target.querySelector<HTMLElement>('[data-settings-panel="compatibility"]')!;
	expect(panel.hidden).toBe(false);
	expect(compact(target.querySelector('h1'))).toBe('Compatibility');
	const row = compatibilityForm().querySelector('[data-option="tailscale"]')!;
	expect(compact(row.querySelector('label'))).toBe('Tailscale');
	expect(compact(row)).toContain('Off by default');
	expect(compact(row)).toContain('First in the default TUN rules: pass->@tailscale');
	expect(compact(row)).toContain('Sets: @tailscale = 100.64.0.0/10, fd7a:115c:a1e0::/48');
	expect(compact(row)).toContain('Its VPN tunnels leave the capture.');
	expect(tailscale().checked).toBe(false);
	expect(tailscale().getAttribute('aria-describedby')).toBe('compatibility-tailscale-help');

	toggle(tailscale());
	expect(unloadArmed()).toBe(true);
	click(button('Save & Apply', compatibilityForm()));
	await settle();
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/compatibility', body: { tailscale: true } }
	]);
	expect(compatibility[0].enabled).toBe(true);
	expect(unloadArmed()).toBe(false);

	// Off again: the switch back to its saved state leaves nothing to save; turned off, it is written.
	toggle(tailscale());
	toggle(tailscale());
	expect(unloadArmed()).toBe(false);
	toggle(tailscale());
	click(button('Save & Apply', compatibilityForm()));
	await settle();
	expect(writes().at(-1)).toEqual({
		method: 'PUT',
		url: '/apis/configs/compatibility',
		body: { tailscale: false }
	});
	expect(compatibility[0].enabled).toBe(false);
});

test('Compatibility: a refused save keeps the switch and says why', async () => {
	fail.set(
		'PUT /apis/configs/compatibility',
		'tun.rules after the rules of the compatibility [tailscale]: no rule captures or rejects any traffic'
	);
	await render('#/settings/compatibility');
	toggle(tailscale());
	click(button('Save & Apply', compatibilityForm()));
	await settle();
	expect(tailscale().checked).toBe(true);
	expect(compact(compatibilityForm().querySelector('[role="alert"]'))).toContain(
		'no rule captures or rejects any traffic'
	);
	expect(unloadArmed()).toBe(true);
});

test('Compatibility: an unknown option shows its name and what it adds', async () => {
	compatibility = [
		{ name: 'other', default: true, enabled: true, tproxy_rules: ['pass->@other'], tunnel: false }
	];
	await render('#/settings/compatibility');
	const row = compatibilityForm().querySelector('[data-option="other"]')!;
	expect(compact(row.querySelector('label'))).toBe('other');
	expect(compact(row)).toContain('On by default');
	expect(compact(row)).toContain('First in the default TPROXY rules: pass->@other');
	expect(target.querySelector<HTMLInputElement>('#compatibility-other')!.checked).toBe(true);
});
