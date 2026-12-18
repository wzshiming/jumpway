import { describe, expect, test } from 'vitest';
import {
	dnsDraftFrom,
	dnsSnapshot,
	hostsEntriesText,
	isDNSServer,
	isHostAddress,
	newDNSGroupDraft,
	readDNS,
	readHosts,
	VIA_DIRECT,
	VIA_OWN,
	viaRule,
	type DNSDraft,
	type DNSErrors,
	type DNSGroupDraft,
	type DNSGroupErrors
} from './dnsSettings';
import type { DNS } from './types';

const saved = (draft: DNSDraft): DNS => {
	const result = readDNS(draft);
	if (!result.ok) throw new Error('unexpected errors ' + JSON.stringify(result.errors));
	return result.dns;
};
const errorsOf = (draft: DNSDraft): DNSErrors => {
	const result = readDNS(draft);
	return result.ok ? {} : result.errors;
};
const empty = (): DNSDraft => dnsDraftFrom(null);
// The draft of one DNS row, named d, of fields, and the errors that row reads with.
const withRow = (fields: Partial<DNSGroupDraft>): DNSDraft => ({
	...empty(),
	groups: [{ ...newDNSGroupDraft(), name: 'd', ...fields }]
});
const rowErrors = (fields: Partial<DNSGroupDraft>): DNSGroupErrors => {
	const draft = withRow(fields);
	return errorsOf(draft).dnsGroups?.[draft.groups[0].id] ?? {};
};

describe('the DNS', () => {
	test('every stored setting reads back unchanged', () => {
		for (const dns of [
			{},
			{ groups: [{ name: 'd', default: true, servers: ['1.1.1.1:53'], idle: 30 }] },
			{
				groups: [
					{
						name: 'remote',
						servers: [
							'[2606:4700::1111]:53',
							'tcp://dns.example',
							'tls://1.1.1.1?sni=one.one.one.one'
						]
					},
					{ name: 'lan', servers: ['192.168.1.1'], direct: true },
					{ name: 'via', servers: ['tls://dns.google'], rule: 'proxy' }
				]
			}
		] satisfies DNS[]) {
			expect(saved(dnsDraftFrom(dns)), JSON.stringify(dns)).toEqual(dns);
		}
	});

	test('nothing stored drafts no DNS and saves an empty object', () => {
		for (const stored of [null, undefined, {}]) {
			const draft = dnsDraftFrom(stored);
			expect(draft).toEqual({ groups: [] });
			expect(saved(draft)).toEqual({});
		}
	});

	test('a DNS without servers asks the server each captured query was sent to', () => {
		expect(saved(withRow({ isDefault: true }))).toEqual({
			groups: [{ name: 'd', default: true, servers: [] }]
		});
	});

	test('the way of the queries is the rule that uses the DNS, this machine or a proxy rule', () => {
		expect(saved(withRow({ servers: '1.1.1.1', via: VIA_OWN })).groups?.[0]).toEqual({
			name: 'd',
			servers: ['1.1.1.1']
		});
		expect(saved(withRow({ servers: '1.1.1.1', via: VIA_DIRECT })).groups?.[0].direct).toBe(true);
		expect(saved(withRow({ servers: '1.1.1.1', via: viaRule('lab') })).groups?.[0].rule).toBe(
			'lab'
		);
	});

	test('typed servers are trimmed, blank lines dropped and the idle sent as a number', () => {
		expect(saved(withRow({ servers: ' 1.1.1.1:53 \n\n tls://dns.google', idle: ' 30 ' }))).toEqual({
			groups: [{ name: 'd', servers: ['1.1.1.1:53', 'tls://dns.google'], idle: 30 }]
		});
	});

	test('every line is checked, and a server listed twice is refused', () => {
		expect(rowErrors({ servers: '1.1.1.1:53\ntls://dns.google' })).toEqual({});
		expect(rowErrors({ servers: '1.1.1.1:53\nnonsense' })).toEqual({
			servers: 'dnsServersInvalid'
		});
		expect(rowErrors({ servers: 'tls://dns.google\n tls://dns.google' })).toEqual({
			servers: 'dnsServersRepeated'
		});
	});

	test('the servers are written as the Go config reads them', () => {
		for (const server of [
			'1.1.1.1:53',
			'1.1.1.1',
			'[2606:4700::1111]:53',
			'[2606:4700::1111]',
			'[::1]:1',
			'udp://1.1.1.1',
			'udp://[2606:4700::1111]:5353',
			'tcp://1.1.1.1',
			'tcp://dns.example:5353',
			'tcp://[2606:4700::1111]',
			'tls://dns.google',
			'tls://1.1.1.1:8853',
			'tls://[2606:4700::1111]:853',
			'tls://1.1.1.1?sni=cloudflare-dns.com',
			'tls://dns.google?'
		]) {
			expect(isDNSServer(server), server).toBe(true);
		}
		for (const server of [
			'dns.example',
			'dns.example:53',
			':53',
			'[]:53',
			'h:0',
			'1.1.1.1:65536',
			'1.1.1.1:',
			'1.1.1.1:5x',
			'::1:53',
			'2606:4700::1111',
			'[1.1.1.1]',
			'udp://dns.example',
			'quic://1.1.1.1',
			'https://dns.google/dns-query',
			'TLS://dns.google',
			'tls://',
			'tls://2606:4700::1111',
			'tls://[1.1.1.1]',
			'tls://[::1',
			'tls://dns.google:',
			'tls://dns.google:0',
			'tls://dns.google/path',
			'tls://user@dns.google',
			'tls://dns.google?sni=',
			'tls://dns.google?sni=a&sni=b',
			'tls://dns.google?insecure=1',
			'tcp://dns.google?sni=dns.google',
			'udp://1.1.1.1?sni=x'
		]) {
			expect(isDNSServer(server), server).toBe(false);
		}
	});

	test('the idle must be a whole number of seconds from 0 to 4294967295', () => {
		for (const idle of ['', ' ', '0', '1', '60', '86400', '4294967295']) {
			expect(rowErrors({ idle }), idle).toEqual({});
		}
		for (const idle of ['-1', '1.5', '1e3', 'x', '+5', '0x10', '4294967296']) {
			expect(rowErrors({ idle }), idle).toEqual({ idle: 'idleInvalid' });
		}
	});

	test('the snapshot tracks every DNS, so editing one is dirty and undoing it is clean', () => {
		const stored: DNS = { groups: [{ name: 'd', default: true, servers: ['1.1.1.1'] }] };
		const before = dnsSnapshot(dnsDraftFrom(stored));
		const draft = dnsDraftFrom(stored);
		draft.groups[0].isDefault = false;
		expect(dnsSnapshot(draft)).not.toBe(before);
		draft.groups[0].isDefault = true;
		draft.groups[0].servers = ' 1.1.1.1 \n';
		expect(dnsSnapshot(draft)).toBe(before);
	});
});

describe('hosts', () => {
	test('a line is a domain and its addresses, or a line of a hosts file, and a domain gathers those of its lines', () => {
		expect(
			readHosts(
				[
					'nas.lan 192.168.1.2 fd00::2',
					'  # a comment',
					'192.168.1.3 NAS.lan. printer.lan # the printer',
					'*.dev.example\t127.0.0.1',
					'nas.lan 192.168.1.2'
				].join('\n')
			)
		).toEqual({
			'nas.lan': ['192.168.1.2', 'fd00::2', '192.168.1.3'],
			'printer.lan': ['192.168.1.3'],
			'*.dev.example': ['127.0.0.1']
		});
		expect(readHosts('')).toEqual({});
		for (const line of [
			'nas.lan',
			'192.168.1.2',
			'192.168.1.2 192.168.1.3',
			'nas/lan 192.168.1.2',
			'nas.lan fe80::1%eth0',
			'nas.lan 192.168.1.256'
		]) {
			expect(readHosts(line), line).toBeNull();
		}
	});

	test('the entries of the system hosts file show a line per domain in the order of the file', () => {
		expect(
			hostsEntriesText([
				{ domain: 'nas.lan', addresses: ['192.168.1.2', 'fd00::2'] },
				{ domain: 'a.lan', addresses: ['10.0.0.1'] },
				{ domain: 'none.lan', addresses: null }
			])
		).toBe('nas.lan 192.168.1.2 fd00::2\na.lan 10.0.0.1\nnone.lan');
		expect(hostsEntriesText(null)).toBe('');
		expect(hostsEntriesText([])).toBe('');
	});

	test('an address is IPv4 or IPv6 without a zone', () => {
		for (const address of ['192.0.2.1', '0.0.0.0', '::1', '2001:db8::1', '::ffff:192.0.2.1'])
			expect(isHostAddress(address), address).toBe(true);
		for (const address of ['192.0.2', '192.0.2.256', 'fe80::1%eth0', 'nas.lan', '1.2.3.4/32'])
			expect(isHostAddress(address), address).toBe(false);
	});

	test('the hosts of a DNS show a line per domain in order, save as the Go config reads them, and a line that does not read is refused', () => {
		const draft = dnsDraftFrom({
			groups: [
				{
					name: 'd',
					servers: ['1.1.1.1'],
					hosts: { 'nas.lan': ['192.168.1.2', 'fd00::2'], 'a.lan': ['10.0.0.1'] },
					system_hosts: true
				}
			]
		});
		const [row] = draft.groups;
		expect(row.hosts).toBe('a.lan 10.0.0.1\nnas.lan 192.168.1.2 fd00::2');
		expect(row.systemHosts).toBe('on');
		row.hosts = '10.0.0.9 b.lan c.lan';
		row.systemHosts = '';
		expect(saved(draft).groups?.[0]).toEqual({
			name: 'd',
			servers: ['1.1.1.1'],
			hosts: { 'b.lan': ['10.0.0.9'], 'c.lan': ['10.0.0.9'] }
		});
		expect(rowErrors({ hosts: 'nas.lan' })).toEqual({ hosts: 'dnsHostsInvalid' });
	});

	test('the same hosts written in another order or form are unchanged', () => {
		const stored: DNS = {
			groups: [
				{ name: 'd', servers: [], hosts: { 'nas.lan': ['192.168.1.2'], 'a.lan': ['10.0.0.1'] } }
			]
		};
		const before = dnsSnapshot(dnsDraftFrom(stored));
		const draft = dnsDraftFrom(stored);
		draft.groups[0].hosts = '192.168.1.2 nas.lan\n\na.lan 10.0.0.1 # the router';
		expect(dnsSnapshot(draft)).toBe(before);
	});
});
