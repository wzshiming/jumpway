import { flushSync } from 'svelte';
import { expect, test } from 'vitest';
import type { DNS } from '../lib/types';
import {
	badge,
	button,
	bypassForm,
	click,
	dnsForm,
	field,
	render,
	resetButtons,
	settle,
	shortcut,
	type,
	unloadArmed,
	useSettingsHarness,
	writes
} from '../test/settingsHarness';

// DNS form.

let target: HTMLElement;
let dns: DNS;

useSettingsHarness({
	get target() {
		return target;
	},
	set target(value) {
		target = value;
	},
	get dns() {
		return dns;
	},
	set dns(value) {
		dns = value;
	}
});

test('DNS: stored settings load into their own form, which validates, saves alone and is the only dirty form an unfocused Ctrl+S saves', async () => {
	dns = { servers: ['1.1.1.1:53', 'tls://dns.google'], rule: 'office', idle: 30 };
	await render('#/settings');
	const via = target.querySelector<HTMLSelectElement>('#dns-via')!;
	expect(target.querySelector('#dns-mode')).toBeNull();
	expect(field('dns-servers').value).toBe('1.1.1.1:53\ntls://dns.google');
	expect(via.value).toBe('rule:office');
	// The proxy rules, after the rule carrying the capture and this machine.
	expect([...via.options].map((option) => option.value).slice(0, 3)).toEqual([
		'',
		'direct',
		'rule:office'
	]);
	expect(field('dns-idle').value).toBe('30');
	expect(resetButtons(dnsForm())).toEqual([
		'Reset DNS servers to its default',
		'Reset Ask through to its default',
		'Reset DNS timeout (s) to its default'
	]);
	expect(badge(dnsForm())).toBeNull();
	expect(dnsForm().getAttribute('aria-describedby')).toBe('dns-heading-help');

	type('dns-servers', '1.1.1.1:53\nnonsense');
	expect(badge(dnsForm())).toBe('Unsaved changes');
	expect(badge(bypassForm())).toBeNull();
	expect(unloadArmed()).toBe(true);
	click(button('Save & Apply', dnsForm()));
	await settle();
	expect(writes()).toEqual([]);
	expect(field('dns-servers').getAttribute('aria-invalid')).toBe('true');
	expect(document.activeElement).toBe(field('dns-servers'));

	type('dns-servers', 'udp://8.8.8.8\ntls://dns.google');
	via.value = 'direct';
	via.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	expect(target.querySelector('#dns-servers-error')).toBeNull();
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	const want = { servers: ['udp://8.8.8.8', 'tls://dns.google'], direct: true, idle: 30 };
	expect(writes()).toEqual([{ method: 'PUT', url: '/apis/configs/dns', body: want }]);
	expect(dns).toEqual(want);
	expect(badge(dnsForm())).toBeNull();
	expect(unloadArmed()).toBe(false);
});

test('DNS: the mode udp of an earlier configuration is explained and kept until a setting changes', async () => {
	dns = { mode: 'udp' };
	await render('#/settings');
	expect(dnsForm().textContent).toContain('JumpWay leaves the DNS queries alone');
	type('dns-servers', '8.8.8.8:53');
	expect(dnsForm().textContent).not.toContain('JumpWay leaves the DNS queries alone');
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	expect(dns).toEqual({ servers: ['8.8.8.8:53'] });
});
