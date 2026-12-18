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
	render,
	requested,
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

// The row of the DNS called name, and a field of it, by the end of its id.
const row = (name: string) => dnsForm().querySelector<HTMLElement>(`[data-dns-group="${name}"]`)!;
const rowField = (name: string, suffix: string) =>
	row(name).querySelector<HTMLInputElement & HTMLTextAreaElement & HTMLSelectElement>(
		`[id$="-${suffix}"]`
	)!;
const choose = (element: HTMLSelectElement, value: string) => {
	element.value = value;
	element.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
};

test('DNS: stored DNS load into their own form, which validates, saves alone and is the only dirty form an unfocused Ctrl+S saves', async () => {
	dns = {
		groups: [
			{
				name: 'main',
				default: true,
				servers: ['1.1.1.1:53', 'tls://dns.google'],
				rule: 'office',
				idle: 30
			}
		]
	};
	await render('#/settings');
	const via = rowField('main', 'via');
	expect(target.querySelector('#dns-mode')).toBeNull();
	expect(rowField('main', 'servers').value).toBe('1.1.1.1:53\ntls://dns.google');
	expect(rowField('main', 'default').checked).toBe(true);
	expect(via.value).toBe('rule:office');
	// The proxy rules, after the rule that uses the DNS and this machine.
	expect([...via.options].map((option) => option.value).slice(0, 3)).toEqual([
		'',
		'direct',
		'rule:office'
	]);
	expect(rowField('main', 'idle').value).toBe('30');
	// The fake ranges and filter show once fake IP is on.
	expect(target.querySelector('#dns-fake-ranges')).toBeNull();
	expect(badge(dnsForm())).toBeNull();
	expect(dnsForm().getAttribute('aria-describedby')).toBe('dns-heading-help');

	type(rowField('main', 'servers').id, '1.1.1.1:53\nnonsense');
	expect(badge(dnsForm())).toBe('Unsaved changes');
	expect(badge(bypassForm())).toBeNull();
	expect(unloadArmed()).toBe(true);
	click(button('Save & Apply', dnsForm()));
	await settle();
	expect(writes()).toEqual([]);
	expect(rowField('main', 'servers').getAttribute('aria-invalid')).toBe('true');
	expect(document.activeElement).toBe(rowField('main', 'servers'));

	type(rowField('main', 'servers').id, 'udp://8.8.8.8\ntls://dns.google');
	choose(via, 'direct');
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	const want = {
		groups: [
			{
				name: 'main',
				default: true,
				servers: ['udp://8.8.8.8', 'tls://dns.google'],
				direct: true,
				idle: 30
			}
		]
	};
	expect(writes()).toEqual([{ method: 'PUT', url: '/apis/configs/dns', body: want }]);
	expect(dns).toEqual(want);
	expect(badge(dnsForm())).toBeNull();
	expect(unloadArmed()).toBe(false);
});

test('DNS: one DNS at most is the default, turned on by its switch', async () => {
	dns = {
		groups: [
			{ name: 'a', default: true, servers: ['1.1.1.1'] },
			{ name: 'b', servers: ['8.8.8.8'] }
		]
	};
	await render(settingsRoute('dns'));
	click(rowField('b', 'default'));
	expect([rowField('a', 'default').checked, rowField('b', 'default').checked]).toEqual([
		false,
		true
	]);
	click(rowField('b', 'default'));
	expect([rowField('a', 'default').checked, rowField('b', 'default').checked]).toEqual([
		false,
		false
	]);
	click(rowField('b', 'default'));
	await shortcut();
	expect(writes().at(-1)?.body).toEqual({
		groups: [
			{ name: 'a', servers: ['1.1.1.1'] },
			{ name: 'b', default: true, servers: ['8.8.8.8'] }
		]
	});
	expect(badge(dnsForm())).toBeNull();
});

test('DNS: the hosts and the system hosts file of a DNS load, refuse a line that does not read, and save as the Go config reads them', async () => {
	dns = {
		groups: [
			{
				name: 'lan',
				servers: [],
				hosts: { 'nas.lan': ['192.168.1.2', 'fd00::2'] },
				system_hosts: true
			}
		]
	};
	await render('#/settings');
	const systemHosts = rowField('lan', 'system-hosts');
	expect(rowField('lan', 'hosts').value).toBe('nas.lan 192.168.1.2 fd00::2');
	expect(systemHosts.value).toBe('on');

	type(rowField('lan', 'hosts').id, 'nas.lan');
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	expect(writes()).toEqual([]);
	expect(row('lan').textContent).toContain(
		'Enter each domain on its own line followed by its IP addresses, such as nas.lan 192.168.1.2, or a line of a hosts file, such as 192.168.1.2 nas.lan.'
	);

	type(rowField('lan', 'hosts').id, '192.168.1.3 nas.lan printer.lan\n*.dev.example 127.0.0.1');
	choose(systemHosts, '');
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	const want = {
		groups: [
			{
				name: 'lan',
				servers: [],
				hosts: {
					'nas.lan': ['192.168.1.3'],
					'printer.lan': ['192.168.1.3'],
					'*.dev.example': ['127.0.0.1']
				}
			}
		]
	};
	expect(writes()).toEqual([{ method: 'PUT', url: '/apis/configs/dns', body: want }]);
	expect(dns).toEqual(want);
	// The text stays as typed, and reads as what was saved.
	expect(badge(dnsForm())).toBeNull();
});

test('DNS: the system hosts file shows what it holds while a DNS answers by it and its section shows, and tells why it cannot be read', async () => {
	dns = { groups: [{ name: 'lan', servers: ['1.1.1.1'] }] };
	const reads = () => requested('GET /apis/configs/system-hosts');
	const preview = () => target.querySelector('[data-system-hosts]');
	const entries = () => preview()?.querySelector('[data-system-hosts-entries]')?.textContent;
	const heading = () => preview()?.querySelector('h3')?.textContent?.trim();
	await render(settingsRoute('dns'));
	expect(preview()).toBeNull();
	expect(reads()).toBe(0);

	const systemHosts = rowField('lan', 'system-hosts');
	choose(systemHosts, 'on');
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
	choose(systemHosts, '');
	expect(preview()).toBeNull();
	expect(reads()).toBe(4);
});
