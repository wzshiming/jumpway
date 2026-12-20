import { expect, test } from 'vitest';
import {
	activeRule,
	bandwidthLevel,
	formatMbps,
	uploadSize,
	formatMs,
	latencyLevel,
	latencyOf,
	runPool,
	takersOf,
	viaEntries
} from './diagnostics';
import type { Mode, Status } from './types';

test('the ways list directly first, then the rules, the nodes and the other processes', () => {
	expect(viaEntries({ rules: ['office'], nodes: ['hk'] }).map((entry) => entry.key)).toEqual([
		'direct',
		'rule:office',
		'node:hk',
		'process'
	]);
	expect(viaEntries(null).map((entry) => entry.via)).toEqual([{}, { process: true }]);
	expect(viaEntries({ rules: null, nodes: null })[0].via).toEqual({});
});

test('a latency is the time to the first byte, graded, and none for a failure', () => {
	expect(latencyOf({ via: {}, url: '', total: 120, first_byte: 80 })).toBe(80);
	expect(latencyOf({ via: {}, url: '', total: 120 })).toBe(120);
	expect(latencyOf({ via: {}, url: '', total: 120, error: 'refused' })).toBeNull();
	expect(latencyLevel({ via: {}, url: '', total: 299 })).toBe('good');
	expect(latencyLevel({ via: {}, url: '', total: 300 })).toBe('fair');
	expect(latencyLevel({ via: {}, url: '', total: 800 })).toBe('poor');
	expect(latencyLevel(undefined)).toBe('failed');
	expect([formatMs(3.14159), formatMs(123.6), formatMs(null)]).toEqual(['3.1', '124', '']);
});

test('runPool runs every item, never more than the limit at once', async () => {
	let active = 0;
	let most = 0;
	const done: number[] = [];
	await runPool([1, 2, 3, 4, 5], 2, async (item) => {
		active++;
		most = Math.max(most, active);
		await new Promise((resolve) => setTimeout(resolve, 1));
		done.push(item);
		active--;
	});
	expect(done.sort()).toEqual([1, 2, 3, 4, 5]);
	expect(most).toBe(2);
});

test('bandwidth is graded and formatted, and an upload moves a fifth of the download', () => {
	const of = (mbps: number, error?: string) => ({
		via: {},
		direction: 'download' as const,
		bytes: 1,
		seconds: 1,
		mbps,
		error
	});
	expect([of(80), of(20), of(5), of(0), of(80, 'x')].map(bandwidthLevel)).toEqual([
		'good',
		'fair',
		'poor',
		'failed',
		'failed'
	]);
	expect([formatMbps(123.4), formatMbps(42.37), formatMbps(3.456)]).toEqual([
		'123',
		'42.4',
		'3.46'
	]);
	expect(uploadSize(50 << 20)).toBe(10 << 20);
	expect(uploadSize(1 << 20)).toBe(1 << 20);
});

test('what takes the traffic of the other processes: the transparent proxy while it runs, and the system proxy', () => {
	const off = { supported: true, rule: '', rules: [] };
	const status: Status = {
		address: '',
		running: true,
		modes: {
			system_proxy: { ...off, rule: 'home' },
			transparent_proxy: { ...off, rule: 'office' }
		},
		// The transparent proxy is chosen, but does not run yet: it takes nothing.
		rules: [{ name: 'office', address: '', remote: false, running: true }]
	};
	expect(takersOf(status)).toEqual([{ mode: 'system_proxy', rule: 'home' }]);
	status.rules![0].tun = 'jumpway0';
	const both = [
		{ mode: 'transparent_proxy', rule: 'office' },
		{ mode: 'system_proxy', rule: 'home' }
	];
	expect(takersOf(status)).toEqual(both);
	// With both of its entries, as with TPROXY alone, it is one.
	status.rules![0].tproxy = 'iptables';
	expect(takersOf(status)).toEqual(both);
	status.rules![0].tun = undefined;
	expect(takersOf(status)).toEqual(both);
	expect(takersOf(null)).toEqual([]);
});

test('the rule in use is the capture’s, else the system proxy’s', () => {
	const mode = (rule?: string): Mode => ({ supported: true, rule, rules: [] });
	expect(activeRule({ system_proxy: mode('web'), transparent_proxy: mode('office') })).toBe(
		'office'
	);
	expect(activeRule({ system_proxy: mode('web'), transparent_proxy: mode() })).toBe('web');
	expect(activeRule(undefined)).toBe('');
});
