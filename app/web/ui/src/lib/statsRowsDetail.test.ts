import { afterEach, describe, expect, test } from 'vitest';
import { i18n } from './i18n.svelte';
import { statsChip, statsForwardOf, statsWayOf, type StatsRow } from './statsRows';
import type { Hop, Rule, RuleStatus, Stats } from './types';

afterEach(() => {
	i18n.dispose();
	localStorage.clear();
});

const ZERO: Stats = {
	up: 0,
	down: 0,
	rate_up: 0,
	rate_down: 0,
	peak_rate_up: 0,
	peak_rate_down: 0,
	active: 0,
	total: 0,
	dials: 0,
	dial_failures: 0,
	latency_ms: 0,
	avg_latency_ms: 0
};

const rule = (disabled?: boolean): Rule => ({
	name: 'r',
	listen: { host: '', port: 0 },
	forward: {},
	...(disabled === undefined ? {} : { disabled })
});

const runtime = (running: boolean, attempt?: number): RuleStatus => ({
	name: 'r',
	address: '127.0.0.1:1080',
	remote: false,
	running,
	...(attempt === undefined ? {} : { attempt })
});

const row = (fields: Partial<StatsRow>): StatsRow => ({
	name: 'r',
	rule: null,
	runtime: null,
	entry: null,
	...fields
});

const hop = (index: number, urls: string[]): Hop => ({
	index,
	parent_index: index - 1,
	stats: ZERO,
	urls: urls.map((url) => ({ url, stats: ZERO }))
});

describe('statsChip', () => {
	test('a disabled rule is disabled, whatever the runtime says', () => {
		expect(statsChip(row({ rule: rule(true), runtime: runtime(true) }))).toEqual({
			state: 'disabled',
			label: 'Disabled'
		});
	});

	test('without a runtime entry the state is unknown', () => {
		expect(statsChip(row({ rule: rule() }))).toEqual({ state: 'unknown', label: 'Status unknown' });
		expect(statsChip(row({}))).toEqual({ state: 'unknown', label: 'Status unknown' });
	});

	test('the runtime entry decides between running, retrying and stopped', () => {
		expect(statsChip(row({ rule: rule(false), runtime: runtime(true) }))).toEqual({
			state: 'running',
			label: 'Running'
		});
		expect(statsChip(row({ runtime: runtime(false, 3) }))).toEqual({
			state: 'retrying',
			label: 'Retrying (3)'
		});
		expect(statsChip(row({ runtime: runtime(false) }))).toEqual({
			state: 'stopped',
			label: 'Stopped'
		});
	});

	test('the label follows the language', () => {
		i18n.setLanguage('zh');
		expect(statsChip(row({ rule: rule(true) })).label).not.toBe('Disabled');
	});
});

describe('statsWayOf', () => {
	test('hops the server has seen win, ordered by index', () => {
		const seen = [hop(1, ['socks5://b:1']), hop(0, ['http://a:1', 'http://a:2'])];
		expect(statsWayOf(seen, ['ignored://x'])).toEqual([
			{ lb: ['http://a:1', 'http://a:2'] },
			{ lb: ['socks5://b:1'] }
		]);
		// The given array is left in its order.
		expect(seen.map((entry) => entry.index)).toEqual([1, 0]);
	});

	test('a hop without URLs stays as an empty hop', () => {
		expect(statsWayOf([{ ...hop(0, []), urls: null }], null)).toEqual([{ lb: [] }]);
	});

	test('without seen hops the configured way is normalized', () => {
		expect(statsWayOf(null, ['http://a:1|http://a:2', { lb: ['socks5://b:1'] }])).toEqual([
			{ lb: ['http://a:1', 'http://a:2'] },
			{ lb: ['socks5://b:1'] }
		]);
		expect(statsWayOf([], undefined)).toEqual([]);
	});
});

describe('statsForwardOf', () => {
	// gate is the way of the rule; tokyo and osaka are of the ways of its routes, numbered after it.
	const forward = {
		way: ['http://gate:1'],
		routes: [
			{ match: { geoip: ['cn'] }, action: 'direct' },
			{
				match: { geoip: ['jp'] },
				way: ['http://tokyo:1'],
				routes: [{ match: { port: ['22'] }, way: ['ssh://osaka:22'] }]
			}
		]
	};

	test('the hops of the ways of the routes are told apart from those of the way they fork, each with its route', () => {
		const seen = [
			hop(2, ['ssh://osaka:22']),
			hop(0, ['http://gate:1']),
			hop(1, ['http://tokyo:1'])
		];
		const { way, branches } = statsForwardOf(seen, forward);
		expect(way).toEqual([{ lb: ['http://gate:1'] }]);
		expect(branches.map((branch) => [branch.hop.index, branch.route])).toEqual([
			[1, '2'],
			[2, '2.1']
		]);
		// A way without hops of its own forks at this machine: every hop is of a route.
		const bare = statsForwardOf([hop(0, ['http://gate:1'])], {
			routes: [{ way: ['http://gate:1'] }]
		});
		expect(bare.way).toEqual([]);
		expect(bare.branches.map((branch) => [branch.hop.index, branch.route])).toEqual([[0, '1']]);
	});

	test('a way that does not fork, and a rule the configuration no longer has, keep their hops in one way', () => {
		const seen = [hop(0, ['http://a:1']), hop(1, ['http://b:1'])];
		for (const known of [{ way: ['http://a:1', 'http://b:1'] }, { routes: [] }, null, undefined]) {
			expect(statsForwardOf(seen, known)).toEqual({
				way: [{ lb: ['http://a:1'] }, { lb: ['http://b:1'] }],
				branches: []
			});
		}
		// Before the server has seen a hop, the configured way stands in.
		expect(statsForwardOf(null, forward)).toEqual({
			way: [{ lb: ['http://gate:1'] }],
			branches: []
		});
	});
});
