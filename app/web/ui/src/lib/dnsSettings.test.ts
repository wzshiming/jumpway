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
			{ server: '1.1.1.1:53', idle: 30 },
			{ server: '[2606:4700::1111]:53' },
			{ idle: 5 },
			{ disable_ipv4: true },
			{ server: '1.1.1.1:53', disable_ipv6: true }
		] as DNS[]) {
			expect(saved(dnsDraftFrom(dns)), JSON.stringify(dns)).toEqual(dns);
		}
		expect(saved(dnsDraftFrom({ mode: 'tcp', idle: 30 }))).toEqual({ idle: 30 });
	});

	test('nothing stored drafts empty fields and saves an empty object', () => {
		for (const stored of [null, undefined, {}]) {
			const draft = dnsDraftFrom(stored);
			expect(draft).toEqual({ mode: '', server: '', idle: '', family: '' });
			expect(saved(draft)).toEqual({});
		}
	});

	test('a stored zero idle drafts as empty and is not sent', () => {
		const draft = dnsDraftFrom({ idle: 0 });
		expect(draft.idle).toBe('');
		expect(saved(draft)).toEqual({});
	});

	test('clearing a setting removes its key', () => {
		const draft = dnsDraftFrom({ mode: 'tcp', server: 'ns:53' });
		draft.server = '';
		expect(saved(draft)).toEqual({});
		draft.mode = '';
		expect(saved(draft)).toEqual({});
	});

	test('typed values are trimmed and the idle sent as a number', () => {
		expect(saved({ mode: '', server: ' dns.example:853 ', idle: '007', family: '' })).toEqual({
			server: 'dns.example:853',
			idle: 7
		});
	});

	test('mode udp disables server and idle: they are neither sent nor checked, and their drafts stay', () => {
		const draft = dnsDraftFrom({ mode: 'tcp', server: '1.1.1.1:53', idle: 30 });
		draft.mode = 'udp';
		expect(saved(draft)).toEqual({ mode: 'udp' });
		expect(draft).toEqual({ mode: 'udp', server: '1.1.1.1:53', idle: '30', family: '' });
		draft.server = 'nonsense';
		draft.idle = '-1';
		expect(errorsOf(draft)).toEqual({});
		draft.mode = 'tcp';
		expect(errorsOf(draft)).toEqual({ dnsServer: 'dnsServerInvalid', dnsIdle: 'idleInvalid' });
	});

	test('the server must be host:port with a non-empty host and a port from 1 to 65535', () => {
		const check = (server: string) => errorsOf({ ...dnsDraftFrom(null), server }).dnsServer ?? null;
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
			expect(check(server), server).toBe('dnsServerInvalid');
		}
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
		const stored: DNS = { server: 'ns:53' };
		const before = dnsSnapshot(dnsDraftFrom(stored));
		for (const edit of [
			(draft: DNSDraft) => (draft.mode = 'udp'),
			(draft: DNSDraft) => (draft.server = 'ns:54'),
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

	test('the family keeps one IP family by disabling the other, and only in DNS over TCP', () => {
		const draft = dnsDraftFrom({});
		draft.family = 'ipv4';
		expect(saved(draft)).toEqual({ disable_ipv6: true });
		draft.family = 'ipv6';
		expect(saved(draft)).toEqual({ disable_ipv4: true });
		draft.mode = 'udp';
		expect(saved(draft)).toEqual({ mode: 'udp' });
		expect(draft.family).toBe('ipv6');
		draft.mode = 'tcp';
		expect(saved(draft)).toEqual({ disable_ipv4: true });
	});

	test('stored flags draft as the family they keep; both or neither keep both', () => {
		expect(dnsDraftFrom({ disable_ipv6: true }).family).toBe('ipv4');
		expect(dnsDraftFrom({ disable_ipv4: true }).family).toBe('ipv6');
		expect(dnsDraftFrom({ disable_ipv4: false, disable_ipv6: false }).family).toBe('');
		expect(dnsDraftFrom({ disable_ipv4: true, disable_ipv6: true }).family).toBe('');
	});
});

describe('DNS defaults', () => {
	test('the unset mode and idle show their defaults, unchanged and not saved', () => {
		const defaults: DNS = { mode: 'tcp', idle: 10 };
		const draft = dnsDraftFrom({}, defaults);
		expect(draft).toEqual({ mode: 'tcp', server: '', idle: '10', family: '' });
		expect(Object.values(dnsChanged(draft, defaults)).some(Boolean)).toBe(false);
		expect(readDNS(draft, defaults)).toEqual({ ok: true, dns: {} });
		expect(dnsChanged({ ...draft, idle: '30' }, defaults).idle).toBe(true);
		expect(readDNS({ ...draft, mode: 'udp' }, defaults)).toEqual({
			ok: true,
			dns: { mode: 'udp' }
		});
	});
});
