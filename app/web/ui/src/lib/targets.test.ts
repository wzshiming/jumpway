import { describe, expect, test } from 'vitest';
import { sortHosts, sumStats } from './hosts';
import { aggregateTargetHosts, filterTargetHosts, targetHostname } from './targets';
import type { ObservedTarget, RuleStats, Stats, Target } from './types';

const ZERO = sumStats([]);
const stats = (partial: Partial<Stats>): Stats => ({ ...ZERO, ...partial });

const rule = (name: string, targets: Target[] | null): RuleStats => ({
	name,
	stats: ZERO,
	listen: null,
	forward: null,
	targets,
	connections: null,
	targets_evicted: 0
});

test('targetHostname takes the host of host:port, [v6]:port and bare addresses', () => {
	expect(targetHostname('example.com:443')).toBe('example.com');
	expect(targetHostname('192.0.2.1:53')).toBe('192.0.2.1');
	expect(targetHostname('[2001:db8::1]:443')).toBe('2001:db8::1');
	expect(targetHostname('2001:db8::1')).toBe('2001:db8::1');
	expect(targetHostname('example.com')).toBe('example.com');
	expect(targetHostname('')).toBe('');
});

describe('aggregateTargetHosts', () => {
	const rules = [
		rule('a', [
			{
				network: 'tcp',
				address: 'example.com:443',
				via: 'socks5://u:p@hop:1080',
				stats: stats({ up: 10, down: 90, dials: 1, avg_latency_ms: 20 })
			},
			{ network: 'udp', address: 'example.com:443', via: '', stats: stats({ up: 1 }) },
			{
				network: 'tcp',
				address: '93.184.216.34:80',
				host: 'example.com',
				via: '',
				stats: stats({ down: 5 })
			},
			{ network: 'udp', address: '192.0.2.1:53', via: '', stats: stats({ up: 1, down: 1 }) }
		]),
		rule('b', [
			{
				network: 'tcp',
				address: 'example.com:443',
				via: 'socks5://hop:1080',
				stats: stats({ up: 100, dials: 3, avg_latency_ms: 40 })
			},
			{ address: '[2001:db8::1]:443', via: '', stats: stats({ up: 1000 }) }
		]),
		rule('c', null)
	];

	test('groups by DNS name or address host, merges rules and orders by bytes then name', () => {
		const hosts = aggregateTargetHosts(rules);
		expect(hosts.map((host) => host.host)).toEqual(['2001:db8::1', 'example.com', '192.0.2.1']);
		const example = hosts[1];
		expect(example.rules).toEqual(['a', 'b']);
		expect(example.stats).toEqual({
			...ZERO,
			up: 111,
			down: 95,
			dials: 4,
			avg_latency_ms: 35
		});
		expect(example.endpoints.map((endpoint) => endpoint.key)).toEqual([
			'tcp\nexample.com:443',
			'tcp\n93.184.216.34:80',
			'udp\nexample.com:443'
		]);
		expect(example.endpoints[0].uses).toEqual([
			{ rule: 'a', via: 'socks5://u:p@hop:1080' },
			{ rule: 'b', via: 'socks5://hop:1080' }
		]);
		expect(example.endpoints[0].stats.up).toBe(110);
		expect(hosts[0].endpoints[0]).toMatchObject({
			key: '\n[2001:db8::1]:443',
			network: undefined,
			address: '[2001:db8::1]:443'
		});
	});

	test('is empty without rules or targets', () => {
		expect(aggregateTargetHosts(null)).toEqual([]);
		expect(aggregateTargetHosts([rule('x', null)])).toEqual([]);
	});

	test('filters by host, address or rule and sorts like proxy hosts', () => {
		const hosts = aggregateTargetHosts(rules);
		expect(filterTargetHosts(hosts, '93.184', 'en').map((host) => host.host)).toEqual([
			'example.com'
		]);
		expect(filterTargetHosts(hosts, 'b', 'en').map((host) => host.host)).toEqual([
			'2001:db8::1',
			'example.com'
		]);
		expect(
			sortHosts(hosts, { key: 'host', direction: 'ascending' }, 'en').map((host) => host.host)
		).toEqual(['192.0.2.1', '2001:db8::1', 'example.com']);
	});

	const observed = (partial: Partial<ObservedTarget>): ObservedTarget => ({
		network: 'tcp',
		address: '',
		processes: [],
		connections: 1,
		open: 1,
		first_seen: '2026-01-01T00:00:00Z',
		last_seen: '2026-01-01T00:00:00Z',
		...partial
	});

	test('adds the targets observed reached directly, by DNS name or address host', () => {
		const hosts = aggregateTargetHosts(rules, [
			observed({
				address: '93.184.216.35:443',
				host: 'example.com',
				processes: ['wget', 'curl'],
				connections: 3,
				open: 1,
				last_seen: '2026-01-01T00:00:05Z'
			}),
			observed({
				address: '93.184.216.36:443',
				host: 'example.com',
				processes: ['curl'],
				open: 0,
				last_seen: '2026-01-01T00:00:09Z'
			}),
			observed({ network: 'udp', address: '198.51.100.1:53', processes: null })
		]);
		expect(hosts.map((host) => host.host)).toEqual([
			'2001:db8::1',
			'example.com',
			'192.0.2.1',
			'198.51.100.1'
		]);
		const example = hosts[1];
		expect(example.rules).toEqual(['a', 'b']);
		expect(example.observed).toEqual({
			processes: ['curl', 'wget'],
			connections: 4,
			open: 1,
			lastSeen: '2026-01-01T00:00:09Z'
		});
		// Rule endpoints first by bytes, then observed ones, the latest seen first.
		expect(example.endpoints.map((endpoint) => endpoint.address)).toEqual([
			'example.com:443',
			'93.184.216.34:80',
			'example.com:443',
			'93.184.216.36:443',
			'93.184.216.35:443'
		]);
		expect(example.endpoints[3]).toMatchObject({ uses: [], stats: ZERO });
		expect(hosts[0].observed).toBeUndefined();
		const direct = hosts[3];
		expect(direct.rules).toEqual([]);
		expect(direct.endpoints[0]).toMatchObject({
			key: 'udp\n198.51.100.1:53',
			network: 'udp',
			observed: { processes: [], connections: 1, open: 1 }
		});

		expect(filterTargetHosts(hosts, '', 'en', 'direct').map((host) => host.host)).toEqual([
			'example.com',
			'198.51.100.1'
		]);
		expect(filterTargetHosts(hosts, '', 'en', 'rules').map((host) => host.host)).toEqual([
			'2001:db8::1',
			'example.com',
			'192.0.2.1'
		]);
		expect(filterTargetHosts(hosts, 'wget', 'en').map((host) => host.host)).toEqual([
			'example.com'
		]);
	});

	test('labels an address reached through rules and directly with both', () => {
		const hosts = aggregateTargetHosts(rules, [
			observed({ network: 'udp', address: '192.0.2.1:53', processes: ['dig'], connections: 2 })
		]);
		const host = hosts.find((entry) => entry.host === '192.0.2.1')!;
		expect(host.rules).toEqual(['a']);
		expect(host.endpoints).toHaveLength(1);
		expect(host.endpoints[0]).toMatchObject({
			uses: [{ rule: 'a', via: '' }],
			stats: { up: 1, down: 1 },
			observed: { processes: ['dig'], connections: 2 }
		});
		expect(filterTargetHosts(hosts, '', 'en', 'direct').map((entry) => entry.host)).toEqual([
			'192.0.2.1'
		]);
		expect(filterTargetHosts(hosts, '', 'en', 'rules').map((entry) => entry.host)).toContain(
			'192.0.2.1'
		);
	});

	test('lists observed targets without rules', () => {
		const hosts = aggregateTargetHosts(null, [observed({ address: '[2001:db8::2]:22' })]);
		expect(hosts).toHaveLength(1);
		expect(hosts[0]).toMatchObject({ host: '2001:db8::2', rules: [], stats: ZERO });
	});
});
