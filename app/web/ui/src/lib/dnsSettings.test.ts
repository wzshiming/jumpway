import { describe, expect, test } from 'vitest';
import {
	dnsChanged,
	dnsDraftFrom,
	dnsSnapshot,
	isDNSServer,
	readDNS,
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
			{ mode: 'udp' },
			{ mode: 'udp', servers: ['tcp://1.1.1.1'], direct: true, idle: 5 },
			{ mode: 'pass' }
		] as DNS[]) {
			expect(saved(dnsDraftFrom(dns)), JSON.stringify(dns)).toEqual(dns);
		}
	});

	test('nothing stored drafts empty fields and saves an empty object', () => {
		for (const stored of [null, undefined, {}]) {
			const draft = dnsDraftFrom(stored);
			expect(draft).toEqual({ mode: '', servers: '', via: VIA_CAPTURE, idle: '' });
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

	test('the mode tcp is the default, which drafts and saves as no mode', () => {
		const draft = dnsDraftFrom({ mode: 'tcp', idle: 30 });
		expect(draft.mode).toBe('');
		expect(dnsChanged(draft).mode).toBe(false);
		expect(saved(draft)).toEqual({ idle: 30 });
		expect(dnsSnapshot(draft)).toBe(dnsSnapshot(dnsDraftFrom({ idle: 30 })));
	});

	test('the mode udp is saved with the other settings, which it keeps', () => {
		const draft = dnsDraftFrom({ servers: ['tls://dns.google'], rule: 'proxy' });
		const before = dnsSnapshot(draft);
		draft.mode = 'udp';
		expect(dnsChanged(draft).mode).toBe(true);
		expect(dnsSnapshot(draft)).not.toBe(before);
		expect(saved(draft)).toEqual({ mode: 'udp', servers: ['tls://dns.google'], rule: 'proxy' });
		draft.mode = '';
		expect(dnsSnapshot(draft)).toBe(before);
	});

	test('the mode pass saves alone, the other fields neither checked nor saved, and kept for another mode', () => {
		const draft = dnsDraftFrom({ servers: ['8.8.8.8:53'], direct: true, idle: 5 });
		draft.mode = 'pass';
		expect(saved(draft)).toEqual({ mode: 'pass' });
		draft.servers = 'nonsense';
		draft.idle = 'x';
		expect(saved(draft)).toEqual({ mode: 'pass' });
		// They make no difference to what would be saved.
		expect(dnsSnapshot(draft)).toBe(dnsSnapshot(dnsDraftFrom({ mode: 'pass' })));
		draft.mode = 'udp';
		expect(errorsOf(draft)).toEqual({ dnsServers: 'dnsServersInvalid', dnsIdle: 'idleInvalid' });
		draft.servers = '8.8.8.8:53';
		draft.idle = '5';
		expect(saved(draft)).toEqual({ mode: 'udp', servers: ['8.8.8.8:53'], direct: true, idle: 5 });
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
			(draft: DNSDraft) => (draft.mode = 'udp'),
			(draft: DNSDraft) => (draft.mode = 'pass')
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

describe('DNS defaults', () => {
	test('the unset idle shows its default, unchanged and not saved', () => {
		const defaults: DNS = { idle: 10 };
		const draft = dnsDraftFrom({}, defaults);
		expect(draft).toEqual({ mode: '', servers: '', via: VIA_CAPTURE, idle: '10' });
		expect(Object.values(dnsChanged(draft, defaults)).some(Boolean)).toBe(false);
		expect(readDNS(draft, defaults)).toEqual({ ok: true, dns: {} });
		expect(dnsChanged({ ...draft, idle: '30' }, defaults).idle).toBe(true);
		expect(saved({ ...draft, idle: '' }, defaults)).toEqual({});
	});
});
