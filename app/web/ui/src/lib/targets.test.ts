import { describe, expect, test } from 'vitest';
import { sortHosts, sumStats } from './hosts';
import { aggregateTargetHosts, filterTargetHosts, targetHostname } from './targets';
import type { RuleStats, Stats, Target } from './types';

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
});
