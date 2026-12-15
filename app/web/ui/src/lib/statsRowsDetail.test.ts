import { afterEach, describe, expect, test } from 'vitest';
import { i18n } from './i18n.svelte';
import { statsChip, statsWayOf, type StatsRow } from './statsRows';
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
