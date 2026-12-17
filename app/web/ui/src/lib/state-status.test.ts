import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { rulesFixture, statsOf, statusFixture, summaryOf } from '../../e2e/fixtures/api';
import { tick } from '../test/libHarness';
import { disconnectConnection, resetStats, stats, statsSummary } from './stats.svelte';
import { cardState, countRuleStates, ruleState, runtimeState, status } from './status.svelte';
import { trend } from './trend.svelte';
import type { RuleStats, RuleStatus, Snapshot, Stats } from './types';
import { toasts } from './toast.svelte';

beforeEach(() => {
	vi.useFakeTimers();
});

afterEach(() => {
	delete (document as { visibilityState?: unknown }).visibilityState;
	vi.useRealTimers();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
	toasts.clear();
	trend.reset();
	localStorage.clear();
});

describe('status and stats stores', () => {
	test('status polls /apis/configs/status every 10 s and derives runtime states', async () => {
		const fetchMock = vi.fn((url: string) =>
			Promise.resolve(
				new Response(
					JSON.stringify({
						address: '127.0.0.1:1088',
						running: true,
						rules: [
							{ name: 'a', address: ':1', remote: false, running: true },
							{ name: 'b', address: ':2', remote: true, running: false, attempt: 3 },
							{ name: 'c', address: ':3', remote: false, running: false }
						]
					}),
					{ status: 200, headers: { 'X-Url': url } }
				)
			)
		);
		vi.stubGlobal('fetch', fetchMock);
		expect(runtimeState()).toBe('unknown');
		const unsubscribe = status.subscribe();
		await tick();
		expect(fetchMock.mock.calls[0][0]).toBe('/apis/configs/status');
		expect(runtimeState()).toBe('running');
		expect(status.data?.rules?.map(ruleState)).toEqual(['running', 'retrying', 'stopped']);
		await vi.advanceTimersByTimeAsync(9_999);
		expect(fetchMock).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(1);
		expect(fetchMock).toHaveBeenCalledTimes(2);
		unsubscribe();
	});

	test('runtimeState is unknown while JumpWay is unreachable', async () => {
		vi.stubGlobal(
			'fetch',
			vi.fn(() => Promise.reject(new TypeError('Failed to fetch')))
		);
		const unsubscribe = status.subscribe();
		await tick();
		expect(status.error).toMatchObject({ unreachable: true });
		expect(runtimeState()).toBe('unknown');
		unsubscribe();
	});

	const runtime = (partial: Partial<RuleStatus>): RuleStatus => ({
		name: 'x',
		address: ':1',
		remote: false,
		running: false,
		...partial
	});

	test('cardState: disabled wins over the runtime, no runtime is unknown, otherwise the rule state', () => {
		expect(cardState({ disabled: true }, runtime({ running: true }))).toBe('disabled');
		expect(cardState({ disabled: true }, null)).toBe('disabled');
		expect(cardState({}, null)).toBe('unknown');
		expect(cardState({ disabled: false }, runtime({ running: true }))).toBe('running');
		expect(cardState({}, runtime({ running: false, attempt: 2 }))).toBe('retrying');
		expect(cardState({}, runtime({ running: false }))).toBe('stopped');
		expect(cardState({}, runtime({ running: false, attempt: 0 }))).toBe('stopped');
	});

	test('countRuleStates counts every configured rule once by its card state', () => {
		expect(countRuleStates(rulesFixture, statusFixture.rules)).toEqual({
			total: 4,
			running: 2,
			retrying: 1,
			stopped: 0,
			unknown: 0,
			disabled: 1
		});
	});

	test('countRuleStates falls back to the runtime list while the rules are unknown', () => {
		// lab is listed running:false without an attempt: as an enabled rule it counts as stopped.
		expect(countRuleStates(null, statusFixture.rules)).toEqual({
			total: 4,
			running: 2,
			retrying: 1,
			stopped: 1,
			unknown: 0,
			disabled: 0
		});
		const zeros = { total: 0, running: 0, retrying: 0, stopped: 0, unknown: 0, disabled: 0 };
		expect(countRuleStates(null, null)).toEqual(zeros);
		expect(countRuleStates(null, undefined)).toEqual(zeros);
		expect(countRuleStates([], statusFixture.rules)).toEqual(zeros);
	});

	test('countRuleStates ignores status entries of rules that are no longer configured', () => {
		const withoutOffice = rulesFixture.filter((rule) => rule.name !== 'office');
		expect(countRuleStates(withoutOffice, statusFixture.rules)).toEqual({
			total: 3,
			running: 1,
			retrying: 1,
			stopped: 0,
			unknown: 0,
			disabled: 1
		});
	});

	test('countRuleStates: an enabled rule missing from the status is unknown; without a status all enabled rules are', () => {
		const withoutMirror = statusFixture.rules!.filter((entry) => entry.name !== 'mirror');
		expect(countRuleStates(rulesFixture, withoutMirror)).toEqual({
			total: 4,
			running: 1,
			retrying: 1,
			stopped: 0,
			unknown: 1,
			disabled: 1
		});
		expect(countRuleStates(rulesFixture, null)).toEqual({
			total: 4,
			running: 0,
			retrying: 0,
			stopped: 0,
			unknown: 3,
			disabled: 1
		});
	});

	test('status and stats back off while unreachable: 10 → 20 s and 1 → 2 s', async () => {
		const fetchMock = vi.fn(() => Promise.reject(new TypeError('Failed to fetch')));
		vi.stubGlobal('fetch', fetchMock);
		const unsubscribe = status.subscribe();
		await tick();
		expect(status.failures).toBe(1);
		await vi.advanceTimersByTimeAsync(19_999);
		expect(fetchMock).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(1);
		expect(fetchMock).toHaveBeenCalledTimes(2);
		unsubscribe();

		fetchMock.mockClear();
		const unsubscribeStats = stats.subscribe();
		await tick();
		expect(stats.failures).toBe(1);
		await vi.advanceTimersByTimeAsync(1999);
		expect(fetchMock).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(1);
		expect(fetchMock).toHaveBeenCalledTimes(2);
		unsubscribeStats();
	});

	test('stats polls /apis/stats every second; reset and disconnect refresh afterwards', async () => {
		const calls: [string, string | undefined][] = [];
		vi.stubGlobal(
			'fetch',
			vi.fn((url: string, init: RequestInit) => {
				calls.push([init.method ?? 'GET', url]);
				return Promise.resolve(
					new Response(JSON.stringify({ since: 's', rules: null }), { status: 200 })
				);
			})
		);
		const unsubscribe = stats.subscribe();
		await tick();
		expect(calls).toEqual([['GET', '/apis/stats']]);
		await vi.advanceTimersByTimeAsync(1000);
		expect(calls).toHaveLength(2);
		calls.length = 0;
		await resetStats();
		expect(calls).toEqual([
			['DELETE', '/apis/stats'],
			['GET', '/apis/stats']
		]);
		calls.length = 0;
		await disconnectConnection(42);
		expect(calls).toEqual([
			['DELETE', '/apis/stats/connections/42'],
			['GET', '/apis/stats']
		]);
		unsubscribe();
	});

	test('the summary polls /apis/stats/summary every second; reset and disconnect refresh it too', async () => {
		const calls: [string, string | undefined][] = [];
		vi.stubGlobal(
			'fetch',
			vi.fn((url: string, init: RequestInit) => {
				calls.push([init.method ?? 'GET', url]);
				return Promise.resolve(
					new Response(JSON.stringify({ since: 's', rules: null }), { status: 200 })
				);
			})
		);
		const unsubscribe = statsSummary.subscribe();
		await tick();
		expect(calls).toEqual([['GET', '/apis/stats/summary']]);
		await vi.advanceTimersByTimeAsync(1000);
		expect(calls).toHaveLength(2);
		calls.length = 0;
		await resetStats();
		expect(calls).toEqual([
			['DELETE', '/apis/stats'],
			['GET', '/apis/stats/summary']
		]);
		calls.length = 0;
		await disconnectConnection(42);
		expect(calls).toEqual([
			['DELETE', '/apis/stats/connections/42'],
			['GET', '/apis/stats/summary']
		]);
		unsubscribe();
	});

	test('summaries sample the trend unless snapshots are polled as well', async () => {
		const snapshot: Snapshot = {
			since: 'since-1',
			rules: [
				{
					name: 'office',
					stats: statsOf({ rate_up: 1 }),
					listen: null,
					forward: null,
					targets: null,
					connections: [
						{
							id: 7,
							target: 'example.com:443',
							via: 'direct',
							path: null,
							started: '2026-01-01T00:00:00Z',
							stats: statsOf({ rate_up: 2 })
						}
					],
					targets_evicted: 0
				}
			]
		};
		vi.stubGlobal(
			'fetch',
			vi.fn((url: string) =>
				Promise.resolve(
					new Response(JSON.stringify(url === '/apis/stats' ? snapshot : summaryOf(snapshot)), {
						status: 200
					})
				)
			)
		);
		const unsubscribeSummary = statsSummary.subscribe();
		await tick();
		expect(trend.of('office')).toEqual([{ up: 1, down: 0 }]);
		// A statistics page opens beside the rule details: its snapshots alone sample the trend.
		await vi.advanceTimersByTimeAsync(600);
		const unsubscribeStats = stats.subscribe();
		await tick();
		expect(trend.of('office')).toHaveLength(2);
		expect(trend.ofConnection(7)).toEqual([{ up: 2, down: 0 }]);
		await vi.advanceTimersByTimeAsync(3000);
		expect(trend.of('office')).toHaveLength(5);
		expect(trend.ofConnection(7)).toHaveLength(4);
		unsubscribeStats();
		// The summary right after the last snapshot is no new sample; the one after it is.
		await vi.advanceTimersByTimeAsync(2000);
		expect(trend.of('office')).toHaveLength(6);
		expect(trend.ofConnection(7)).toEqual([]);
		unsubscribeSummary();
	});

	test('every accepted stats snapshot adds one rate sample per rule and in total to the trend', async () => {
		const rule = (name: string, partial: Partial<Stats>): RuleStats => ({
			name,
			stats: statsOf(partial),
			listen: null,
			forward: null,
			targets: null,
			connections: null,
			targets_evicted: 0
		});
		const snapshots: Snapshot[] = [
			{
				since: 'since-1',
				rules: [
					rule('office', { rate_up: 10, rate_down: 100 }),
					rule('lab', { rate_up: 1, rate_down: 2 })
				]
			},
			{
				since: 'since-1',
				rules: [
					rule('office', { rate_up: 20, rate_down: 200 }),
					rule('lab', { rate_up: 3, rate_down: 4 })
				]
			}
		];
		let served = 0;
		vi.stubGlobal(
			'fetch',
			vi.fn(() =>
				Promise.resolve(
					new Response(JSON.stringify(snapshots[Math.min(served++, snapshots.length - 1)]), {
						status: 200
					})
				)
			)
		);
		const unsubscribe = stats.subscribe();
		await tick();
		expect(stats.data).toEqual(snapshots[0]);
		expect(trend.total).toEqual([{ up: 11, down: 102 }]);
		await vi.advanceTimersByTimeAsync(1000);
		expect(stats.data).toEqual(snapshots[1]);
		expect(trend.of('office')).toEqual([
			{ up: 10, down: 100 },
			{ up: 20, down: 200 }
		]);
		expect(trend.of('lab')).toEqual([
			{ up: 1, down: 2 },
			{ up: 3, down: 4 }
		]);
		expect(trend.total).toEqual([
			{ up: 11, down: 102 },
			{ up: 23, down: 204 }
		]);
		unsubscribe();
	});
});
