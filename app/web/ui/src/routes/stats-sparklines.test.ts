import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { hostsTotals, statsOf } from '../../e2e/fixtures/api';
import App from '../App.svelte';
import type { Snapshot } from '../lib/types';
import {
	type Call,
	NOW,
	settle,
	poll,
	compact,
	click,
	columnsOf,
	METRIC_COLUMNS,
	detailsOf,
	bandOf,
	labels,
	FOUR_LABELS,
	pointsOf,
	pageQueries,
	resetGlobals,
	stubApi
} from '../test/statsHarness';

// The rate line under each item's "now" column.

let target: HTMLElement;
let app: ReturnType<typeof mount> | null = null;
let calls: Call[];
let snapshot: Snapshot;

const { button, confirmDialog, rows, sparklines, lineOf } = pageQueries(() => target);
const requested = (entry: string) =>
	calls.filter((call) => `${call.method} ${call.url}` === entry).length;

async function render(hash: string) {
	history.replaceState(null, '', '/' + hash);
	target = document.body.appendChild(document.createElement('div'));
	app = mount(App, { target });
	flushSync();
	await settle();
}

beforeEach(() => {
	vi.useFakeTimers();
	vi.setSystemTime(NOW);
	({ calls, snapshot } = stubApi());
});

afterEach(() => {
	if (app) unmount(app);
	app = null;
	target?.remove();
	resetGlobals();
});

test('every rule, host, endpoint and connection draws one rate line under its "now" column once two snapshots are in; the expanded rule chain and its targets carry none', async () => {
	// No fixture host has two endpoints (bastion.example's uses share one URL), so give it a second.
	snapshot.rules![0].forward![1].urls!.push({
		url: 'ssh://ops@bastion.example:2222',
		stats: statsOf({ rate_up: 1_024, rate_down: 2_048 })
	});
	await render('#/stats');
	expect(rows()).toHaveLength(4);
	const first = sparklines();
	expect(first).toHaveLength(4);
	expect(first.map((svg) => svg.getAttribute('data-samples'))).toEqual(['1', '1', '1', '0']);
	expect(first.every((svg) => svg.querySelectorAll('polyline').length === 0)).toBe(true);
	snapshot.rules![0].stats.rate_up = 24_576;
	await poll();
	snapshot.rules![0].stats.rate_up = 49_152;
	await poll();
	const lines = sparklines();
	expect(lines).toEqual(first);
	for (const row of rows()) {
		const name = row.dataset.rule!;
		const line = lineOf(row, name);
		if (name === 'lab') {
			expect(line.getAttribute('data-samples'), name).toBe('0');
			expect(pointsOf(line), name).toEqual([]);
		} else {
			expect(line.getAttribute('data-samples'), name).toBe('3');
			expect(pointsOf(line), name).toEqual([3, 3]);
		}
	}
	// The band still reads as before: labels, columns and the arrows' spans.
	const office = rows()[0];
	expect(labels(bandOf(office))).toEqual(FOUR_LABELS);
	expect(columnsOf(bandOf(office))).toEqual(METRIC_COLUMNS);
	expect(compact(office.querySelector('[data-metric="rate_up"]'))).toBe('48.0 KB/s');
	const toggle = button('Expand: office', office)!;
	click(toggle);
	const details = detailsOf(toggle);
	expect(details.querySelectorAll('[data-traffic]').length).toBeGreaterThan(3);
	expect(sparklines(details)).toEqual([]);
	// The hop and target bands keep their plain values: no slot, no line.
	expect(details.querySelectorAll('[data-metric].min-w-\\[11ch\\]')).toHaveLength(0);
	expect(sparklines(office)).toHaveLength(1);

	// Every fixture host has stats (edge.example's rates are zero), so each series holds the three
	// accepted snapshots; the refresh on arriving here is within the minimum step and adds none.
	click(target.querySelector('nav a[href="#/hosts"]')!);
	await settle();
	const hosts = rows('main article[data-host]');
	expect(hosts.map((row) => row.dataset.host)).toEqual(hostsTotals.order);
	for (const row of hosts) {
		const name = row.dataset.host!;
		const line = lineOf(row, name);
		expect(line.getAttribute('data-samples'), name).toBe('3');
		expect(pointsOf(line), name).toEqual([3, 3]);
	}
	// Two endpoints draw a line each in their compact bands while the host keeps its own; a single
	// endpoint has no band and so no line.
	const bastion = hosts[1];
	const bastionToggle = button('Expand: bastion.example', bastion)!;
	click(bastionToggle);
	const endpoints = Array.from(detailsOf(bastionToggle).querySelectorAll('[data-endpoint-row]'));
	expect(endpoints.map((row) => compact(row.querySelector('[data-endpoint]')))).toEqual([
		'ssh://bastion.example:22',
		'ssh://bastion.example:2222'
	]);
	for (const row of endpoints) {
		const name = compact(row.querySelector('[data-endpoint]'))!;
		const line = lineOf(row, name);
		expect(line.getAttribute('data-samples'), name).toBe('3');
		expect(pointsOf(line), name).toEqual([3, 3]);
	}
	// :2222 downloads twice its upload: its upload line runs mid-height, the host's sum would not.
	expect(endpoints[1].querySelector('polyline')?.getAttribute('points')).toBe(
		'115,12 117,12 119,12'
	);
	expect(sparklines(bastion)).toHaveLength(3);
	expect(sparklines(bandOf(bastion))).toHaveLength(1);
	const hopA = hosts[0];
	const hopAToggle = button('Expand: hop-a.example', hopA)!;
	click(hopAToggle);
	expect(detailsOf(hopAToggle).querySelectorAll('[data-endpoint-row]')).toHaveLength(1);
	expect(sparklines(detailsOf(hopAToggle))).toEqual([]);
	expect(sparklines(hopA)).toHaveLength(1);

	// Connection 103 has stats with zero rates, so it is recorded like the others.
	click(target.querySelector('nav a[href="#/connections"]')!);
	await settle();
	const connections = rows('main [data-connection]');
	expect(connections.map((row) => row.dataset.connection)).toEqual(['103', '102', '101', '201']);
	for (const row of connections) {
		const name = row.dataset.connection!;
		const line = lineOf(row, name);
		expect(line.getAttribute('data-samples'), name).toBe('3');
		expect(pointsOf(line), name).toEqual([3, 3]);
	}
	// 103 moves nothing, so its lines lie on the baseline; its rule's series would not.
	expect(connections[0].querySelector('polyline')?.getAttribute('points')).toBe(
		'115,23 117,23 119,23'
	);
	const curl = connections[2];
	const curlToggle = button('Expand: example.com:443', curl)!;
	click(curlToggle);
	expect(sparklines(detailsOf(curlToggle))).toEqual([]);
	expect(detailsOf(curlToggle).querySelector('[data-connection-facts]')).not.toBeNull();
	expect(sparklines(curl)).toHaveLength(1);
});

test('a reset starts the rate lines over: the re-read snapshot with its new `since` is their only sample', async () => {
	await render('#/stats');
	await poll();
	await poll();
	const office = rows()[0];
	const line = sparklines(office)[0];
	expect(line.getAttribute('data-samples')).toBe('3');
	expect(pointsOf(line)).toEqual([3, 3]);
	click(button('Reset statistics'));
	await settle();
	snapshot.since = '2026-09-19T09:00:02Z';
	click(button('Confirm', confirmDialog()!));
	await settle();
	expect(requested('DELETE /apis/stats')).toBe(1);
	expect(requested('GET /apis/stats')).toBe(4);
	const after = sparklines(office)[0];
	expect(after).toBe(line);
	expect(after.getAttribute('data-samples')).toBe('1');
	expect(pointsOf(after)).toEqual([]);
	expect(sparklines().map((svg) => svg.getAttribute('data-samples'))).toEqual(['1', '1', '1', '0']);
	await poll();
	expect(after.getAttribute('data-samples')).toBe('2');
	expect(pointsOf(after)).toEqual([2, 2]);
	// The host and connection lines started over with it.
	click(target.querySelector('nav a[href="#/hosts"]')!);
	await settle();
	expect(sparklines(rows('main article[data-host]')[0])[0]?.getAttribute('data-samples')).toBe('2');
	click(target.querySelector('nav a[href="#/connections"]')!);
	await settle();
	expect(sparklines(rows('main [data-connection]')[0])[0]?.getAttribute('data-samples')).toBe('2');
});
