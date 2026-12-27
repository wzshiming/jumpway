import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { countryName, describeLocation, flagOf, hostOf, ipOf, portOf, sourceGroups } from './geo';
import { GEO_FAILED_RETRY_MS, GEO_PENDING_MAX_MS, GEO_PENDING_RETRY_MS, geo } from './geo.svelte';
import type { GeoLocation } from './types';

describe('ipOf', () => {
	test.each([
		['1.2.3.4', '1.2.3.4'],
		['1.2.3.4:443', '1.2.3.4'],
		['[2001:db8::1]:443', '2001:db8::1'],
		['[2001:db8::1]', '2001:db8::1'],
		['2001:db8::1', '2001:db8::1'],
		['::ffff:1.2.3.4', '::ffff:1.2.3.4'],
		['[fe80::1%en0]:22', 'fe80::1%en0'],
		['example.com:443', null],
		['example.com', null],
		['1.2.3.256', null],
		['1.2.3', null],
		['', null],
		[undefined, null]
	])('%s', (address, want) => expect(ipOf(address)).toBe(want));
});

describe('hostOf', () => {
	test.each([
		['1.2.3.4:80', '1.2.3.4'],
		['[::1]:22', '::1'],
		['Example.COM:443', 'example.com'],
		['example.com.', 'example.com'],
		['localhost', 'localhost'],
		['_dmarc.example.com', '_dmarc.example.com'],
		['virtual://exit', null],
		['user@host', null],
		['-bad.example', null],
		['a..b', null],
		['1.2.3.999', null],
		['', null],
		[null, null]
	])('%s', (address, want) => expect(hostOf(address)).toBe(want));
});

test('describeLocation names non-public scopes and where a domain resolved', () => {
	expect(describeLocation({ status: 'local', scope: 'loopback', ip: '127.0.0.1' }, 'en')).toBe(
		'This machine (127.0.0.0/8, ::1)'
	);
	expect(describeLocation({ status: 'local', scope: 'private' }, 'en')).toBe(
		'Private network address (10/8, 172.16/12, 192.168/16, fc00::/7)'
	);
	expect(
		describeLocation(
			{
				status: 'found',
				scope: 'public',
				country: 'US',
				asn: 15133,
				ip: '93.184.215.14',
				resolved: ['93.184.215.14', '2606:2800::1']
			},
			'en'
		)
	).toBe(
		'Resolved on this machine: 93.184.215.14, 2606:2800::1 · United States · AS15133 · a proxy may resolve it differently'
	);
	// Resolved while the databases still download: the addresses alone.
	expect(describeLocation({ status: 'pending', ip: '1.1.1.1', resolved: ['1.1.1.1'] }, 'en')).toBe(
		'Resolved on this machine: 1.1.1.1 · a proxy may resolve it differently'
	);
	expect(describeLocation({ status: 'disabled' }, 'en')).toBe('');
});

test('describeLocation names the domains of an IP and says why a lookup failed', () => {
	expect(
		describeLocation(
			{
				status: 'found',
				scope: 'public',
				country: 'US',
				ip: '140.82.113.4',
				names: ['github.com', 'lb-140-82-113-4-iad.github.com']
			},
			'en'
		)
	).toBe('Domain names: github.com, lb-140-82-113-4-iad.github.com · United States');
	expect(
		describeLocation(
			{ status: 'failed', scope: 'public', ip: '1.1.1.1', error: 'connection reset' },
			'en'
		)
	).toBe('IP location failed: connection reset');
	expect(describeLocation({ status: 'failed', scope: 'public', ip: '1.1.1.1' }, 'en')).toBe(
		'IP location failed'
	);
});

test('portOf finds the port of host, IPv4 and bracketed IPv6 addresses, and none in a bare IPv6 one', () => {
	expect(portOf('example.com:443')).toBe('443');
	expect(portOf('1.2.3.4:80')).toBe('80');
	expect(portOf('[2001:db8::1]:53')).toBe('53');
	expect(portOf('2001:db8::1')).toBe('');
	expect(portOf('example.com')).toBe('');
	expect(portOf(null)).toBe('');
});

test('flagOf builds regional indicators and rejects anything but two capitals', () => {
	expect(flagOf('JP')).toBe('\u{1F1EF}\u{1F1F5}');
	expect(flagOf('jp')).toBe('');
	expect(flagOf('')).toBe('');
});

test('describeLocation names the country and the autonomous system', () => {
	const found: GeoLocation = { status: 'found', country: 'US', asn: 15169, org: 'Google LLC' };
	expect(describeLocation(found, 'en')).toBe('United States · AS15169 Google LLC');
	expect(describeLocation(found, 'zh')).toBe('美国 · AS15169 Google LLC');
	expect(describeLocation({ status: 'found', asn: 64500 }, 'en')).toBe('AS64500');
	expect(describeLocation({ status: 'found' }, 'en')).toBe('');
	expect(describeLocation({ status: 'pending' }, 'en')).toBe('');
	expect(describeLocation(undefined, 'en')).toBe('');
	expect(countryName('XX', 'en')).toBe('XX');
});

test('sourceGroups groups names by provider in the order given', () => {
	expect(sourceGroups(['iptoasn-ip2asn-asn', 'sapics-origin-asn', 'sapics-dbip-asn', 'x'])).toEqual(
		[
			{ provider: 'iptoasn', sources: ['iptoasn-ip2asn-asn'] },
			{ provider: 'sapics', sources: ['sapics-origin-asn', 'sapics-dbip-asn'] },
			{ provider: 'x', sources: ['x'] }
		]
	);
});

describe('geo store', () => {
	let bodies: string[][];
	let answer: (ip: string) => GeoLocation | undefined;

	beforeEach(() => {
		vi.useFakeTimers();
		geo.reset();
		bodies = [];
		answer = () => ({ status: 'found', country: 'US' });
		vi.stubGlobal(
			'fetch',
			vi.fn(async (_url: string, init: RequestInit) => {
				const { addresses } = JSON.parse(String(init.body)) as { addresses: string[] };
				bodies.push(addresses);
				const locations: Record<string, GeoLocation> = {};
				for (const ip of addresses) {
					const location = answer(ip);
					if (location) locations[ip] = location;
				}
				return new Response(JSON.stringify({ locations }), { status: 200 });
			})
		);
	});

	afterEach(() => {
		vi.useRealTimers();
		vi.unstubAllGlobals();
	});

	const settle = () => vi.advanceTimersByTimeAsync(0);

	test('batches the addresses and domain names of one tick, skipping URLs', async () => {
		expect(geo.of('8.8.8.8:53')).toBeUndefined();
		geo.of('[2001:db8::1]:443');
		geo.of('8.8.8.8:443');
		geo.of('Example.COM:443');
		geo.of('virtual://exit');
		await settle();
		expect(bodies).toEqual([['8.8.8.8', '2001:db8::1', 'example.com']]);
		expect(geo.of('8.8.8.8')).toEqual({ status: 'found', country: 'US' });
		await vi.advanceTimersByTimeAsync(GEO_FAILED_RETRY_MS);
		geo.of('8.8.8.8');
		await settle();
		expect(bodies).toHaveLength(1);
	});

	test('asks again while the server answers pending', async () => {
		answer = () => ({ status: 'pending' });
		geo.of('1.1.1.1');
		await settle();
		expect(geo.of('1.1.1.1')).toEqual({ status: 'pending' });
		answer = () => ({ status: 'found', country: 'AU' });
		await vi.advanceTimersByTimeAsync(GEO_PENDING_RETRY_MS);
		expect(bodies).toEqual([['1.1.1.1'], ['1.1.1.1']]);
		expect(geo.of('1.1.1.1')).toEqual({ status: 'found', country: 'AU' });
	});

	test('asks ever less often while the answers stay pending, and anew after a reset', async () => {
		answer = () => ({ status: 'pending' });
		geo.of('1.1.1.1');
		await settle();
		// After 1.5, 4.5, 10.5 seconds and then every ten.
		await vi.advanceTimersByTimeAsync(10_500);
		expect(bodies).toHaveLength(4);
		await vi.advanceTimersByTimeAsync(10 * GEO_PENDING_MAX_MS);
		expect(bodies).toHaveLength(14);

		geo.reset();
		geo.of('1.1.1.1');
		await settle();
		await vi.advanceTimersByTimeAsync(GEO_PENDING_RETRY_MS);
		expect(bodies).toHaveLength(16);
	});

	test('an address that was answered is asked for soon again once it is pending', async () => {
		answer = () => ({ status: 'pending' });
		geo.of('1.1.1.1');
		await vi.advanceTimersByTimeAsync(3 * GEO_PENDING_RETRY_MS - 1);
		expect(bodies).toHaveLength(2);
		answer = () => ({ status: 'failed' });
		await vi.advanceTimersByTimeAsync(1);
		answer = () => ({ status: 'pending' });
		await vi.advanceTimersByTimeAsync(GEO_FAILED_RETRY_MS);
		expect(bodies).toHaveLength(4);
		await vi.advanceTimersByTimeAsync(GEO_PENDING_RETRY_MS);
		expect(bodies).toHaveLength(5);
	});

	test('shows a found answer at once and asks again while its names are pending', async () => {
		answer = () => ({ status: 'found', country: 'US', names_pending: true });
		geo.of('140.82.113.4');
		await settle();
		expect(geo.of('140.82.113.4')).toEqual({ status: 'found', country: 'US', names_pending: true });
		answer = () => ({ status: 'found', country: 'US', names: ['github.com'] });
		await vi.advanceTimersByTimeAsync(GEO_PENDING_RETRY_MS);
		expect(bodies).toEqual([['140.82.113.4'], ['140.82.113.4']]);
		expect(geo.of('140.82.113.4')?.names).toEqual(['github.com']);
	});

	test('waits a minute after a failure', async () => {
		answer = () => ({ status: 'failed' });
		geo.of('9.9.9.9');
		await settle();
		await vi.advanceTimersByTimeAsync(GEO_FAILED_RETRY_MS - 1);
		geo.of('9.9.9.9');
		await settle();
		expect(bodies).toHaveLength(1);
		await vi.advanceTimersByTimeAsync(1);
		expect(bodies).toHaveLength(2);
	});

	test('a disabled answer is kept like a found one until reset', async () => {
		answer = () => ({ status: 'disabled' });
		geo.of('8.8.4.4');
		await settle();
		await vi.advanceTimersByTimeAsync(GEO_FAILED_RETRY_MS);
		expect(geo.of('8.8.4.4')).toEqual({ status: 'disabled' });
		await settle();
		expect(bodies).toHaveLength(1);
		geo.reset();
		answer = () => ({ status: 'found', country: 'US' });
		geo.of('8.8.4.4');
		await settle();
		expect(geo.of('8.8.4.4')).toEqual({ status: 'found', country: 'US' });
	});

	test('drops the answers and retries of lookups asked before a reset', async () => {
		let release!: () => void;
		const held = new Promise<void>((resolve) => (release = resolve));
		const respond = vi.mocked(fetch).getMockImplementation()!;
		vi.mocked(fetch).mockImplementationOnce(async (...args) => {
			await held;
			return respond(...args);
		});
		answer = () => ({ status: 'found', country: 'US' });
		geo.of('8.8.8.8');
		await settle();
		geo.reset();
		release();
		await settle();
		expect(geo.of('8.8.8.8')).toBeUndefined();
		await settle();
		expect(bodies).toHaveLength(2);

		answer = () => ({ status: 'pending' });
		geo.of('1.1.1.1');
		await settle();
		geo.reset();
		await vi.advanceTimersByTimeAsync(GEO_PENDING_RETRY_MS);
		expect(bodies.filter((body) => body.includes('1.1.1.1'))).toHaveLength(1);
	});

	test('does not ask again for addresses the server leaves out', async () => {
		answer = () => undefined;
		geo.of('203.0.113.1');
		await settle();
		await vi.advanceTimersByTimeAsync(GEO_FAILED_RETRY_MS * 2);
		geo.of('203.0.113.1');
		await settle();
		expect(bodies).toHaveLength(1);
	});
});
