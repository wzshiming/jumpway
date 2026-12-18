import { describe, expect, test } from 'vitest';
import {
	dnsChanged,
	dnsDraftFrom,
	dnsSnapshot,
	hostsEntriesText,
	isDNSServer,
	isFakeFilterDomain,
	isFakeRange,
	isHostAddress,
	readDNS,
	readHosts,
	VIA_CAPTURE,
	VIA_DIRECT,
	viaRule,
	type DNSDraft,
	type DNSErrors
} from './dnsSettings';
import type { DNS } from './types';

const saved = (draft: DNSDraft, defaults: DNS = {}): DNS => {
	const result = readDNS(draft, defaults);
	if (!result.ok) throw new Error('unexpected errors ' + JSON.stringify(result.errors));
	return result.dns;
};
const errorsOf = (draft: DNSDraft): DNSErrors => {
	const result = readDNS(draft);
	return result.ok ? {} : result.errors;
};
const empty = (): DNSDraft => dnsDraftFrom(null);

describe('global DNS settings', () => {
	test('every stored setting reads back unchanged', () => {
		for (const dns of [
			{},
			{ servers: ['1.1.1.1:53'], idle: 30 },
			{
				servers: ['[2606:4700::1111]:53', 'tcp://dns.example', 'tls://1.1.1.1?sni=one.one.one.one']
			},
			{ servers: ['tls://dns.google'], rule: 'proxy' },
			{ direct: true },
			{ rule: 'proxy', idle: 5 },
			{ fake_ip: { enabled: true } },
			{ fake_ip: { ranges: ['10.200.0.0/16'] } },
			{ fake_ip: { enabled: true, ranges: ['fd00::/64', '10.200.0.0/16'], filter: ['*.corp'] } },
			{ hosts: { 'nas.lan': ['192.168.1.2', 'fd00::2'], '*.dev.example': ['127.0.0.1'] } },
			{ system_hosts: true },
			{ hosts: { 'nas.lan': ['192.168.1.2'] }, system_hosts: true }
		] as DNS[]) {
			expect(saved(dnsDraftFrom(dns)), JSON.stringify(dns)).toEqual(dns);
		}
	});

	test('nothing stored drafts empty fields and saves an empty object', () => {
		for (const stored of [null, undefined, {}]) {
			const draft = dnsDraftFrom(stored);
			expect(draft).toEqual({
				servers: '',
				via: VIA_CAPTURE,
				idle: '',
				fakeIP: '',
				fakeRanges: '',
				fakeFilter: '',
				hosts: '',
				systemHosts: ''
			});
			expect(saved(draft)).toEqual({});
		}
	});

	test('the one server of an earlier configuration, asked over TCP, drafts as tcp:// and saves as servers', () => {
		const draft = dnsDraftFrom({ server: '1.1.1.1:53', idle: 30 });
		expect(draft.servers).toBe('tcp://1.1.1.1:53');
		expect(saved(draft)).toEqual({ servers: ['tcp://1.1.1.1:53'], idle: 30 });
		expect(dnsDraftFrom({ server: '[::1]:53' }).servers).toBe('tcp://[::1]:53');
		expect(dnsDraftFrom({ server: 'ignored:53', servers: ['a:53', 'b:53'] }).servers).toBe(
			'a:53\nb:53'
		);
	});

	test('the way of the queries is the rule carrying the capture, this machine or a proxy rule', () => {
		expect(dnsDraftFrom({ rule: 'direct' }).via).toBe(viaRule('direct'));
		expect(saved({ ...empty(), via: viaRule('direct') })).toEqual({ rule: 'direct' });
		expect(saved({ ...empty(), via: VIA_DIRECT })).toEqual({ direct: true });
		expect(saved({ ...empty(), via: VIA_CAPTURE })).toEqual({});
		expect(dnsChanged({ ...empty(), via: viaRule('p') }).via).toBe(true);
	});

	test('clearing a setting removes its key', () => {
		const draft = dnsDraftFrom({ servers: ['8.8.8.8:53'], direct: true });
		draft.servers = '';
		draft.via = VIA_CAPTURE;
		expect(saved(draft)).toEqual({});
	});

	test('typed values are trimmed, blank lines dropped and the idle sent as a number', () => {
		expect(
			saved({ ...empty(), servers: ' 8.8.8.8:53 \n\n tls://dns.google\r\n', idle: '007' })
		).toEqual({ servers: ['8.8.8.8:53', 'tls://dns.google'], idle: 7 });
	});

	test('every line is checked, and a server listed twice is refused', () => {
		const check = (servers: string) => errorsOf({ ...empty(), servers }).dnsServers ?? null;
		expect(check('1.1.1.1:53\ntls://dns.google')).toBeNull();
		expect(check('1.1.1.1:53\nnonsense')).toBe('dnsServersInvalid');
		expect(check('tls://dns.google\n tls://dns.google')).toBe('dnsServersRepeated');
		expect(errorsOf({ ...empty(), servers: 'x', idle: '-1' })).toEqual({
			dnsServers: 'dnsServersInvalid',
			dnsIdle: 'idleInvalid'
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
		const check = (idle: string) => errorsOf({ ...empty(), idle });
		for (const idle of ['', ' ', '0', '1', '60', '86400', '4294967295']) {
			expect(check(idle), idle).toEqual({});
		}
		for (const idle of ['-1', '1.5', '1e3', 'x', '+5', '0x10', '4294967296']) {
			expect(check(idle), idle).toEqual({ dnsIdle: 'idleInvalid' });
		}
	});

	test('the snapshot tracks every setting, so editing one is dirty and undoing it is clean', () => {
		const stored: DNS = { servers: ['8.8.8.8:53'] };
		const before = dnsSnapshot(dnsDraftFrom(stored));
		for (const edit of [
			(draft: DNSDraft) => (draft.servers = '8.8.4.4:53'),
			(draft: DNSDraft) => (draft.servers = '8.8.8.8:53\ntls://dns.google'),
			(draft: DNSDraft) => (draft.via = VIA_DIRECT),
			(draft: DNSDraft) => (draft.idle = '3'),
			(draft: DNSDraft) => (draft.fakeIP = 'on'),
			(draft: DNSDraft) => (draft.fakeRanges = '10.200.0.0/16'),
			(draft: DNSDraft) => (draft.fakeFilter = '*.corp'),
			(draft: DNSDraft) => (draft.hosts = 'nas.lan 192.168.1.2'),
			(draft: DNSDraft) => (draft.systemHosts = 'on')
		]) {
			const draft = dnsDraftFrom(stored);
			edit(draft);
			expect(dnsSnapshot(draft), edit.toString()).not.toBe(before);
		}
		const undone = dnsDraftFrom(stored);
		undone.via = VIA_DIRECT;
		undone.via = VIA_CAPTURE;
		expect(dnsSnapshot(undone)).toBe(before);
	});
});

describe('fake IP', () => {
	test('the ranges are networks, at most one per family', () => {
		for (const range of [
			'198.19.0.0/16',
			'10.0.0.0/8',
			'fd00:6a77:7761:1::/64',
			'::/0',
			'1.2.3.4/32'
		]) {
			expect(isFakeRange(range), range).toBe(true);
		}
		for (const range of [
			'198.19.0.0',
			'198.19.0.0/33',
			'256.0.0.0/8',
			'fd00::/129',
			'x/8',
			'/8',
			'example.com/16',
			'1.2.3/24',
			'10.0.0.0/ 8'
		]) {
			expect(isFakeRange(range), range).toBe(false);
		}
		const check = (fakeRanges: string) =>
			errorsOf({ ...empty(), fakeRanges }).dnsFakeRanges ?? null;
		expect(check('198.19.0.0/16\nfd00::/64')).toBeNull();
		expect(check('198.19.0.0/16\nnonsense')).toBe('dnsFakeRangesInvalid');
		expect(check('198.19.0.0/16\n10.0.0.0/8')).toBe('dnsFakeRangesFamily');
		expect(check('fd00::/64\nfd01::/64')).toBe('dnsFakeRangesFamily');
	});

	test('the filter holds domains as the rules write them', () => {
		for (const domain of [
			'example.com',
			'*.example.com',
			'time.*.com',
			'localhost',
			'xn--fiqs8s.cn'
		]) {
			expect(isFakeFilterDomain(domain), domain).toBe(true);
		}
		for (const domain of ['a b', 'example.com:443', 'https://example.com', 'a,b', '1.2.3.0/24']) {
			expect(isFakeFilterDomain(domain), domain).toBe(false);
		}
		expect(errorsOf({ ...empty(), fakeFilter: '*.corp\nexample.com:80' })).toEqual({
			dnsFakeFilter: 'dnsFakeFilterInvalid'
		});
	});

	test('the default ranges and filter show unchanged and are not saved; other ones are, on or off', () => {
		const defaults: DNS = {
			fake_ip: { ranges: ['198.19.0.0/16', 'fd00:6a77:7761:1::/64'], filter: ['*.lan', '*.local'] }
		};
		const draft = dnsDraftFrom({ fake_ip: { enabled: true } }, defaults);
		expect(draft.fakeIP).toBe('on');
		expect(draft.fakeRanges).toBe('198.19.0.0/16\nfd00:6a77:7761:1::/64');
		expect(draft.fakeFilter).toBe('*.lan\n*.local');
		const changed = dnsChanged(draft, defaults);
		expect([changed.fakeIP, changed.fakeRanges, changed.fakeFilter]).toEqual([true, false, false]);
		expect(saved(draft, defaults)).toEqual({ fake_ip: { enabled: true } });
		// Emptied lists stand for their defaults.
		expect(saved({ ...draft, fakeRanges: ' \n', fakeFilter: '' }, defaults)).toEqual({
			fake_ip: { enabled: true }
		});
		// Lists of its own are kept while fake IP is off, and nothing is saved once everything is back to the defaults.
		const own = {
			...draft,
			fakeIP: '' as const,
			fakeRanges: ' 10.200.0.0/16 ',
			fakeFilter: '*.lan\n*.corp'
		};
		expect(dnsChanged(own, defaults).fakeRanges).toBe(true);
		expect(saved(own, defaults)).toEqual({
			fake_ip: { ranges: ['10.200.0.0/16'], filter: ['*.lan', '*.corp'] }
		});
		expect(saved({ ...draft, fakeIP: '' }, defaults)).toEqual({});
	});
});

describe('DNS defaults', () => {
	test('the unset idle shows its default, unchanged and not saved', () => {
		const defaults: DNS = { idle: 10 };
		const draft = dnsDraftFrom({}, defaults);
		expect(draft).toEqual({
			servers: '',
			via: VIA_CAPTURE,
			idle: '10',
			fakeIP: '',
			fakeRanges: '',
			fakeFilter: '',
			hosts: '',
			systemHosts: ''
		});
		expect(Object.values(dnsChanged(draft, defaults)).some(Boolean)).toBe(false);
		expect(readDNS(draft, defaults)).toEqual({ ok: true, dns: {} });
		expect(dnsChanged({ ...draft, idle: '30' }, defaults).idle).toBe(true);
		expect(saved({ ...draft, idle: '' }, defaults)).toEqual({});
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

	test('the hosts show a line per domain in order, save as the Go config reads them, and a line that does not read is refused', () => {
		const draft = dnsDraftFrom({
			hosts: { 'nas.lan': ['192.168.1.2', 'fd00::2'], 'a.lan': ['10.0.0.1'] },
			system_hosts: true
		});
		expect(draft.hosts).toBe('a.lan 10.0.0.1\nnas.lan 192.168.1.2 fd00::2');
		expect(draft.systemHosts).toBe('on');
		expect(saved({ ...draft, hosts: '10.0.0.9 b.lan c.lan', systemHosts: '' })).toEqual({
			hosts: { 'b.lan': ['10.0.0.9'], 'c.lan': ['10.0.0.9'] }
		});
		expect(errorsOf({ ...empty(), hosts: 'nas.lan' })).toEqual({ dnsHosts: 'dnsHostsInvalid' });
	});

	test('the same hosts written in another order or form are unchanged', () => {
		const stored: DNS = { hosts: { 'nas.lan': ['192.168.1.2'], 'a.lan': ['10.0.0.1'] } };
		const before = dnsSnapshot(dnsDraftFrom(stored));
		const draft = dnsDraftFrom(stored);
		draft.hosts = '192.168.1.2 nas.lan\n\na.lan 10.0.0.1 # the router';
		expect(dnsSnapshot(draft)).toBe(before);
		expect(dnsChanged(draft).hosts).toBe(true);
		expect(dnsChanged(dnsDraftFrom({})).hosts).toBe(false);
	});
});
