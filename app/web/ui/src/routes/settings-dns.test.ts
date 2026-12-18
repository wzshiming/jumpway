import { flushSync } from 'svelte';
import { expect, test } from 'vitest';
import { router } from '../lib/router.svelte';
import { settingsRoute } from '../lib/routes';
import type { DNS } from '../lib/types';
import {
	badge,
	button,
	bypassForm,
	click,
	dnsForm,
	field,
	render,
	requested,
	resetButtons,
	settings,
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

test('DNS: the system hosts file shows what it holds while it is on and its section shows, and tells why it cannot be read', async () => {
	const reads = () => requested('GET /apis/configs/system-hosts');
	const preview = () => target.querySelector('[data-system-hosts]');
	const entries = () => preview()?.querySelector('[data-system-hosts-entries]')?.textContent;
	const heading = () => preview()?.querySelector('h3')?.textContent?.trim();
	await render(settingsRoute('dns'));
	expect(preview()).toBeNull();
	expect(reads()).toBe(0);

	const systemHosts = target.querySelector<HTMLSelectElement>('#dns-system-hosts')!;
	systemHosts.value = 'on';
	systemHosts.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	await settle();
	expect(reads()).toBe(1);
	expect(heading()).toBe('/etc/hosts: 3 domains');
	expect(entries()).toBe('localhost 127.0.0.1 ::1\nip6-localhost ::1\nnas.lan 192.168.1.2');

	// A bounded answer says how many it shows.
	settings.systemHosts = {
		path: '/etc/hosts',
		entries: [{ domain: 'localhost', addresses: ['127.0.0.1'] }],
		total: 1200
	};
	click(button('Read again', preview()!));
	await settle();
	expect(heading()).toBe('/etc/hosts: 1200 domains');
	expect(entries()).toBe('localhost 127.0.0.1');
	expect(preview()?.textContent).toContain('The first 1 shown.');

	// A file that cannot be read says why, in place of what it holds.
	settings.systemHosts = {
		path: '/etc/hosts',
		entries: null,
		total: 0,
		error: 'open /etc/hosts: permission denied'
	};
	click(button('Read again', preview()!));
	await settle();
	expect(reads()).toBe(3);
	expect(heading()).toBe('/etc/hosts');
	expect(entries()).toBeUndefined();
	expect(preview()?.querySelector('[role="alert"]')?.textContent?.trim()).toBe(
		'Cannot read the file, so it answers nothing: open /etc/hosts: permission denied'
	);

	// Not read behind another section, read again as its section shows.
	await router.navigate(settingsRoute('udp'));
	await settle();
	expect(reads()).toBe(3);
	settings.systemHosts = { path: '/etc/hosts', entries: [], total: 0 };
	await router.navigate(settingsRoute('dns'));
	await settle();
	expect(reads()).toBe(4);
	expect(entries()).toBe('None.');

	// Off hides it.
	systemHosts.value = '';
	systemHosts.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	expect(preview()).toBeNull();
	expect(reads()).toBe(4);
});
