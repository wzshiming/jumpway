import { expect, test } from 'vitest';
import type { DNS } from '../lib/types';
import {
	badge,
	button,
	click,
	dnsForm,
	render,
	settle,
	type,
	useSettingsHarness,
	writes
} from '../test/settingsHarness';

// The other DNS, by name, in the DNS form beside the default one.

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

const rows = () => Array.from(dnsForm().querySelectorAll<HTMLElement>('[data-dns-group]'));
const fieldOf = (row: HTMLElement, name: string) =>
	row.querySelector<HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement>(
		`[id$="-${name}"]`
	)!;
const typeIn = (row: HTMLElement, name: string, value: string) =>
	type(fieldOf(row, name).id, value);
const save = async () => {
	click(button('Save & Apply', dnsForm()));
	await settle();
};

test('DNS: the DNS are one list; a DNS added, saved, then renamed tells its old name; one removed goes', async () => {
	dns = {
		groups: [{ name: 'remote', default: true, servers: ['tls://dns.google'], rule: 'missing' }]
	};
	await render('#/settings/dns');
	const parts = Array.from(dnsForm().querySelectorAll('fieldset fieldset legend')).map((legend) =>
		legend.textContent?.trim()
	);
	expect(parts).toEqual(['DNS list']);
	expect(rows()).toHaveLength(1);
	const [remote] = rows();
	expect(fieldOf(remote, 'name').value).toBe('remote');
	expect(fieldOf(remote, 'servers').value).toBe('tls://dns.google');
	// A rule the DNS names that is no proxy rule now stays selectable.
	expect(fieldOf(remote, 'via').value).toBe('rule:missing');

	click(target.querySelector('#dns-group-add'));
	await settle();
	expect(rows()).toHaveLength(2);
	expect(document.activeElement).toBe(fieldOf(rows()[1], 'name'));
	expect(badge(dnsForm())).toBe('Unsaved changes');
	await save();
	// The new row has no name; it may have no servers.
	expect(writes()).toEqual([]);
	expect(fieldOf(rows()[1], 'name').getAttribute('aria-invalid')).toBe('true');
	expect(fieldOf(rows()[1], 'servers').getAttribute('aria-invalid')).toBeNull();
	expect((fieldOf(rows()[1], 'default') as HTMLInputElement).checked).toBe(false);
	expect(document.activeElement).toBe(fieldOf(rows()[1], 'name'));

	typeIn(rows()[1], 'name', 'remote');
	typeIn(rows()[1], 'servers', '192.168.1.1\n');
	await save();
	expect(writes()).toEqual([]);
	expect(rows()[1].textContent).toContain('Another DNS has this name.');

	typeIn(rows()[1], 'name', 'local');
	const via = fieldOf(rows()[1], 'via') as HTMLSelectElement;
	via.value = 'direct';
	via.dispatchEvent(new Event('change', { bubbles: true }));
	await save();
	expect(writes()).toEqual([
		{
			method: 'PUT',
			url: '/apis/configs/dns',
			body: {
				groups: [
					{ name: 'remote', default: true, servers: ['tls://dns.google'], rule: 'missing' },
					{ name: 'local', servers: ['192.168.1.1'], direct: true }
				]
			}
		}
	]);
	expect(badge(dnsForm())).toBeNull();

	// The DNS saved as local is renamed from local, the name the config now has.
	typeIn(rows()[1], 'name', 'lan');
	click(dnsForm().querySelector(`#${fieldOf(rows()[0], 'name').id.replace(/-name$/, '-remove')}`));
	expect(rows()).toHaveLength(1);
	await save();
	expect(writes().at(-1)).toEqual({
		method: 'PUT',
		url: '/apis/configs/dns',
		body: {
			groups: [{ name: 'lan', servers: ['192.168.1.1'], direct: true }],
			renamed: { local: 'lan' }
		}
	});
	expect(dns).toEqual({
		groups: [{ name: 'lan', servers: ['192.168.1.1'], direct: true }]
	});
});

test('DNS: without any DNS, the form says who answers then', async () => {
	dns = {};
	await render('#/settings/dns');
	expect(rows()).toHaveLength(0);
	expect(dnsForm().querySelector('[data-dns-groups-empty]')?.textContent).toBe(
		'No DNS yet: TUN and TPROXY ask the server each query was sent to, and the rules leave their domains to their proxies.'
	);
});
