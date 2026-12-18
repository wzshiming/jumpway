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
	// The fake ranges and filter show once fake IP is on.
	expect(target.querySelector('#dns-fake-ranges')).toBeNull();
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

test('DNS: fake IP shows its ranges and filter filled with the defaults, saves what differs from them and keeps them while off', async () => {
	dns = { fake_ip: { enabled: true, filter: ['*.corp'] } };
	await render('#/settings');
	const fakeIP = target.querySelector<HTMLSelectElement>('#dns-fake-ip')!;
	expect(fakeIP.value).toBe('on');
	expect(field('dns-fake-ranges').value).toBe('198.19.0.0/16\nfd00:6a77:7761:1::/64');
	expect(field('dns-fake-filter').value).toBe('*.corp');
	expect(resetButtons(dnsForm())).toEqual([
		'Reset Fake IP to its default',
		'Reset Domains with real addresses to its default'
	]);

	type('dns-fake-ranges', '198.19.0.0/16\n10.0.0.0/8');
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	expect(writes()).toEqual([]);
	expect(target.querySelector('#dns-fake-ranges-error')?.textContent).toBe(
		'Enter at most one range per IP family.'
	);

	type('dns-fake-ranges', '10.200.0.0/16');
	fakeIP.value = '';
	fakeIP.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	// Lists of its own stay shown, and saved, while fake IP is off.
	expect(target.querySelector('#dns-fake-ranges')).not.toBeNull();
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	const want = { fake_ip: { ranges: ['10.200.0.0/16'], filter: ['*.corp'] } };
	expect(writes()).toEqual([{ method: 'PUT', url: '/apis/configs/dns', body: want }]);
	expect(dns).toEqual(want);
});

test('DNS: the hosts and the system hosts file load, refuse a line that does not read, and save as the Go config reads them', async () => {
	dns = { hosts: { 'nas.lan': ['192.168.1.2', 'fd00::2'] }, system_hosts: true };
	await render('#/settings');
	const systemHosts = target.querySelector<HTMLSelectElement>('#dns-system-hosts')!;
	expect(field('dns-hosts').value).toBe('nas.lan 192.168.1.2 fd00::2');
	expect(systemHosts.value).toBe('on');
	expect(resetButtons(dnsForm())).toEqual([
		'Reset Hosts to its default',
		'Reset System hosts file to its default'
	]);

	type('dns-hosts', 'nas.lan');
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	expect(writes()).toEqual([]);
	expect(target.querySelector('#dns-hosts-error')?.textContent).toBe(
		'Enter each domain on its own line followed by its IP addresses, such as nas.lan 192.168.1.2, or a line of a hosts file, such as 192.168.1.2 nas.lan.'
	);

	type('dns-hosts', '192.168.1.3 nas.lan printer.lan\n*.dev.example 127.0.0.1');
	systemHosts.value = '';
	systemHosts.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	const want = {
		hosts: {
			'nas.lan': ['192.168.1.3'],
			'printer.lan': ['192.168.1.3'],
			'*.dev.example': ['127.0.0.1']
		}
	};
	expect(writes()).toEqual([{ method: 'PUT', url: '/apis/configs/dns', body: want }]);
	expect(dns).toEqual(want);
	// The text stays as typed, and reads as what was saved.
	expect(badge(dnsForm())).toBeNull();
});
