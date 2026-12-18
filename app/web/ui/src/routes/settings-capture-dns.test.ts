import { flushSync } from 'svelte';
import { expect, test } from 'vitest';
import type { DNS, TPROXY, TUN } from '../lib/types';
import {
	badge,
	button,
	click,
	dnsForm,
	render,
	settle,
	tproxyForm,
	tunForm,
	type,
	useSettingsHarness,
	writes
} from '../test/settingsHarness';

// The DNS the TUN and TPROXY entries answer their queries by, chosen on their own pages.

let target: HTMLElement;
let dns: DNS;
let tun: TUN;
let tproxy: TPROXY;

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
	},
	get tun() {
		return tun;
	},
	set tun(value) {
		tun = value;
	},
	get tproxy() {
		return tproxy;
	},
	set tproxy(value) {
		tproxy = value;
	}
});

const select = (id: string) => target.querySelector<HTMLSelectElement>('#' + id)!;
const choices = (id: string) =>
	Array.from(select(id).options).map((option) => option.textContent?.trim());
const choose = (id: string, value: string) => {
	select(id).value = value;
	select(id).dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
};

test('TUN and TPROXY: each answers by the DNS chosen on its page, and follows a DNS renamed on the DNS page', async () => {
	dns = {
		groups: [
			{ name: 'main', default: true, servers: ['1.1.1.1'] },
			{ name: 'lan', servers: ['192.168.1.1'] }
		]
	};
	tun = { dns: 'lan' };
	tproxy = {};
	await render('#/settings/tun');
	expect(choices('tun-dns')).toEqual(['Default DNS (main)', 'main', 'lan']);
	expect(select('tun-dns').value).toBe('lan');
	expect(choices('tproxy-dns')).toEqual(['Default DNS (main)', 'main', 'lan']);
	expect(select('tproxy-dns').value).toBe('');
	// The DNS page has no choice of its own for the captured queries.
	expect(dnsForm().querySelector('#dns-capture')).toBeNull();

	choose('tproxy-dns', 'lan');
	expect(badge(tproxyForm())).toBe('Unsaved changes');
	click(button('Save & Apply', tproxyForm()));
	await settle();
	expect(writes().at(-1)).toEqual({
		method: 'PUT',
		url: '/apis/configs/tproxy',
		body: { dns: 'lan' }
	});

	// Renamed on the DNS page, the DNS stays the one the entries answer by, which is no edit of theirs.
	const name = dnsForm().querySelector<HTMLInputElement>(
		'[data-dns-group="lan"] input[id$="-name"]'
	)!;
	type(name.id, 'home');
	click(button('Save & Apply', dnsForm()));
	await settle();
	expect(writes().at(-1)?.body).toMatchObject({ renamed: { lan: 'home' } });
	expect(choices('tun-dns')).toEqual(['Default DNS (main)', 'main', 'home']);
	expect(select('tun-dns').value).toBe('home');
	expect(select('tproxy-dns').value).toBe('home');
	expect(badge(tunForm())).toBeNull();
	expect(badge(tproxyForm())).toBeNull();

	// Back to the default DNS, the TUN names none.
	choose('tun-dns', '');
	click(button('Save & Apply', tunForm()));
	await settle();
	expect(writes().at(-1)).toEqual({ method: 'PUT', url: '/apis/configs/tun', body: {} });
});

test('TUN and TPROXY: without a default DNS, the entries choosing none ask the server each query was sent to', async () => {
	dns = { groups: [{ name: 'lan', servers: ['192.168.1.1'] }] };
	tun = {};
	tproxy = {};
	await render('#/settings/tun');
	expect(choices('tun-dns')).toEqual(['The server each query was sent to', 'lan']);
	expect(choices('tproxy-dns')).toEqual(['The server each query was sent to', 'lan']);

	// The default switched on the DNS page names the choice of the entries choosing none.
	click(dnsForm().querySelector<HTMLInputElement>('[data-dns-group="lan"] input[id$="-default"]'));
	click(button('Save & Apply', dnsForm()));
	await settle();
	expect(writes().at(-1)?.body).toEqual({
		groups: [{ name: 'lan', default: true, servers: ['192.168.1.1'] }]
	});
	expect(choices('tun-dns')).toEqual(['Default DNS (lan)', 'lan']);
	expect(choices('tproxy-dns')).toEqual(['Default DNS (lan)', 'lan']);
});
