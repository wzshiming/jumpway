import { describe, expect, test } from 'vitest';
import {
	dnsChanged,
	dnsDraftFrom,
	dnsSnapshot,
	readDNS,
	type DNSDraft,
	type DNSErrors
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

describe('global DNS settings', () => {
	test('every stored setting reads back unchanged, but an explicit tcp mode, which is the default', () => {
		for (const dns of [
			{},
			{ mode: 'udp' },
			{ servers: ['1.1.1.1:53'], idle: 30 },
			{
				servers: ['[2606:4700::1111]:53', 'tls://dns.google', 'tls://1.1.1.1?sni=one.one.one.one']
			},
			{ idle: 5 }
		] as DNS[]) {
			expect(saved(dnsDraftFrom(dns)), JSON.stringify(dns)).toEqual(dns);
		}
		expect(saved(dnsDraftFrom({ mode: 'tcp', idle: 30 }))).toEqual({ idle: 30 });
	});

	test('the one server of an older configuration drafts as the list, and saves as servers', () => {
		const draft = dnsDraftFrom({ server: '1.1.1.1:53', idle: 30 });
		expect(draft.servers).toBe('1.1.1.1:53');
		expect(saved(draft)).toEqual({ servers: ['1.1.1.1:53'], idle: 30 });
		expect(dnsDraftFrom({ server: 'ignored:53', servers: ['a:53', 'b:53'] }).servers).toBe(
			'a:53\nb:53'
		);
	});

	test('nothing stored drafts empty fields and saves an empty object', () => {
		for (const stored of [null, undefined, {}]) {
			const draft = dnsDraftFrom(stored);
			expect(draft).toEqual({ mode: '', servers: '', idle: '' });
			expect(saved(draft)).toEqual({});
		}
	});

	test('a stored zero idle drafts as empty and is not sent', () => {
		const draft = dnsDraftFrom({ idle: 0 });
		expect(draft.idle).toBe('');
		expect(saved(draft)).toEqual({});
	});

	test('clearing a setting removes its key', () => {
		const draft = dnsDraftFrom({ mode: 'tcp', servers: ['ns:53'] });
		draft.servers = '';
		expect(saved(draft)).toEqual({});
		draft.mode = '';
		expect(saved(draft)).toEqual({});
	});

	test('typed values are trimmed and the idle sent as a number', () => {
		expect(
			saved({ mode: '', servers: ' dns.example:853 \n\n tls://dns.google\r\n', idle: '007' })
		).toEqual({
			servers: ['dns.example:853', 'tls://dns.google'],
			idle: 7
		});
	});

	test('mode udp disables servers and idle: they are neither sent nor checked, and their drafts stay', () => {
		const draft = dnsDraftFrom({ mode: 'tcp', servers: ['1.1.1.1:53'], idle: 30 });
		draft.mode = 'udp';
		expect(saved(draft)).toEqual({ mode: 'udp' });
		expect(draft).toEqual({ mode: 'udp', servers: '1.1.1.1:53', idle: '30' });
		draft.servers = 'nonsense';
		draft.idle = '-1';
		expect(errorsOf(draft)).toEqual({});
		draft.mode = 'tcp';
		expect(errorsOf(draft)).toEqual({ dnsServers: 'dnsServersInvalid', dnsIdle: 'idleInvalid' });
	});

	test('a plain server must be host:port with a non-empty host and a port from 1 to 65535', () => {
		const check = (servers: string) =>
			errorsOf({ ...dnsDraftFrom(null), servers }).dnsServers ?? null;
		for (const server of [
			'1.1.1.1:53',
			'dns.example:853',
			'[2606:4700::1111]:53',
			'[::1]:1',
			'h:65535',
			' ns:53 '
		]) {
			expect(check(server), server).toBeNull();
		}
		for (const server of [
			'1.1.1.1',
			':53',
			'[]:53',
			'h:0',
			'h:65536',
			'h:',
			'h:5x',
			'h:+53',
			'h:-1',
			'::1:53',
			'2606:4700::1111',
			'[::1]',
			'[::1]53',
			'a b:53x'
		]) {
			expect(check(server), server).toBe('dnsServersInvalid');
		}
	});

	test('a server with a scheme is tcp:// or tls:// and a host, the port optional, and only TLS takes an sni', () => {
		const check = (servers: string) =>
			errorsOf({ ...dnsDraftFrom(null), servers }).dnsServers ?? null;
		for (const server of [
			'tcp://1.1.1.1',
			'tcp://dns.example:5353',
			'tcp://[2606:4700::1111]',
			'tls://dns.google',
			'tls://1.1.1.1:8853',
			'tls://[2606:4700::1111]:853',
			'tls://1.1.1.1?sni=cloudflare-dns.com',
			'tls://dns.google?'
		]) {
			expect(check(server), server).toBeNull();
		}
		for (const server of [
			'udp://1.1.1.1',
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
			'tcp://dns.google?sni=dns.google'
		]) {
			expect(check(server), server).toBe('dnsServersInvalid');
		}
	});

	test('every line is checked, and a server listed twice is refused', () => {
		const check = (servers: string) =>
			errorsOf({ ...dnsDraftFrom(null), servers }).dnsServers ?? null;
		expect(check('1.1.1.1:53\ntls://dns.google')).toBeNull();
		expect(check('1.1.1.1:53\nnonsense')).toBe('dnsServersInvalid');
		expect(check('tls://dns.google\n tls://dns.google')).toBe('dnsServersRepeated');
	});

	test('the idle must be a whole number of seconds from 0 to 4294967295', () => {
		const check = (idle: string) => errorsOf({ ...dnsDraftFrom(null), idle });
		for (const idle of ['', ' ', '0', '1', '60', '86400', '4294967295']) {
			expect(check(idle), idle).toEqual({});
		}
		for (const idle of ['-1', '1.5', '1e3', 'x', '+5', '0x10', '4294967296', '9007199254740993']) {
			expect(check(idle), idle).toEqual({ dnsIdle: 'idleInvalid' });
		}
	});

	test('the snapshot tracks every setting, so editing one is dirty and undoing it is clean', () => {
		const stored: DNS = { servers: ['ns:53'] };
		const before = dnsSnapshot(dnsDraftFrom(stored));
		for (const edit of [
			(draft: DNSDraft) => (draft.mode = 'udp'),
			(draft: DNSDraft) => (draft.servers = 'ns:54'),
			(draft: DNSDraft) => (draft.servers = 'ns:53\ntls://dns.google'),
			(draft: DNSDraft) => (draft.idle = '3')
		]) {
			const draft = dnsDraftFrom(stored);
			edit(draft);
			expect(dnsSnapshot(draft), edit.toString()).not.toBe(before);
		}
		const undone = dnsDraftFrom(stored);
		undone.mode = 'udp';
		undone.mode = '';
		expect(dnsSnapshot(undone)).toBe(before);
	});
});

describe('DNS defaults', () => {
	test('the unset mode and idle show their defaults, unchanged and not saved', () => {
		const defaults: DNS = { mode: 'tcp', idle: 10 };
		const draft = dnsDraftFrom({}, defaults);
		expect(draft).toEqual({ mode: 'tcp', servers: '', idle: '10' });
		expect(Object.values(dnsChanged(draft, defaults)).some(Boolean)).toBe(false);
		expect(readDNS(draft, defaults)).toEqual({ ok: true, dns: {} });
		expect(dnsChanged({ ...draft, idle: '30' }, defaults).idle).toBe(true);
		expect(readDNS({ ...draft, mode: 'udp' }, defaults)).toEqual({
			ok: true,
			dns: { mode: 'udp' }
		});
	});
});
