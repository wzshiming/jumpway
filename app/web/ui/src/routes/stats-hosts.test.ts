import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { hostsTotals } from '../../e2e/fixtures/api';
import App from '../App.svelte';
import type { Snapshot } from '../lib/types';
import {
	NOW,
	settle,
	poll,
	compact,
	click,
	traffic,
	detailsOf,
	bandOf,
	labels,
	input,
	pageQueries,
	resetGlobals,
	stubApi
} from '../test/statsHarness';

// #/hosts: hop URLs aggregated by hostname, endpoints, focus, search and sort.

let target: HTMLElement;
let app: ReturnType<typeof mount> | null = null;
let snapshot: Snapshot;

const { button, rows, searchBox, sortSelect, hostNames } = pageQueries(() => target);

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
	({ snapshot } = stubApi());
});

afterEach(() => {
	if (app) unmount(app);
	app = null;
	target?.remove();
	resetGlobals();
});

test('#/hosts aggregates hop URLs by hostname with usage links that stay inside statistics', async () => {
	await render('#/hosts');
	expect(document.title).toBe('Proxy Servers \u00b7 JumpWay');
	expect(target.querySelector('main table')).toBeNull();
	const list = rows('main article[data-host]');
	expect(list.map((row) => row.dataset.host)).toEqual(hostsTotals.order);
	const bastion = list[1];
	expect(compact(bastion.querySelector('[data-host-name]'))).toBe('bastion.example');
	// Usage links sit in their own line, never inside the toggle.
	const usage = Array.from(bastion.querySelectorAll('[data-usage] a'));
	expect(usage.map((link) => [link.textContent?.trim(), link.getAttribute('href')])).toEqual([
		['office', '#/stats?rule=office'],
		['mirror', '#/stats?rule=mirror']
	]);
	expect(compact(bastion.querySelector('[data-usage] > span'))).toBe('Used by');
	expect(bastion.querySelectorAll('button a')).toHaveLength(0);
	const endpointCount = bastion.querySelector('[data-endpoints]')!;
	expect(compact(endpointCount.closest('dl'))).toBe('Endpoints 1');
	expect(bastion.querySelector('[data-summary]')).toBeNull();
	// The band is visible while collapsed.
	const block = bastion.querySelector('[data-stats]')!;
	const band = bandOf(block);
	expect(traffic(band)).toEqual([
		'11.8 KB/s',
		'66.6 KB/s',
		hostsTotals.bastionUp,
		'3 s ago',
		'785.3 KB/s',
		hostsTotals.bastionPeakDown,
		hostsTotals.bastionDown,
		'2 s ago'
	]);
	expect(compact(block.querySelector('[data-connections] dd'))).toBe(
		hostsTotals.bastionConnections
	);
	expect(block.querySelector('[data-connections] a')).toBeNull();
	expect(compact(block.querySelector('[data-latency] dd'))).toBe(
		'18.4 ms / ' + hostsTotals.bastionAvgLatency
	);
	expect(compact(block.querySelector('[data-failures] dd'))).toBe('0 / 10');
	// Summed peaks are an upper bound: labelled as a sum, said so on the peak values.
	expect(labels(band).filter((label) => label?.startsWith('peak'))).toEqual(['peak (sum)']);
	const peak = band.querySelector('[data-metric="peak_rate_down"]')!;
	peak.dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(target.querySelector('#tooltip')?.textContent).toBe(
		'Sum of endpoint peaks \u2014 an upper bound'
	);

	click(button('Expand: bastion.example', bastion)!);
	const details = detailsOf(button('Collapse: bastion.example', bastion)!);
	expect(details.querySelector('[data-stats]')).toBeNull();
	const endpoints = Array.from(details.querySelectorAll('[data-endpoint-row]'));
	expect(endpoints).toHaveLength(1);
	expect(compact(endpoints[0].querySelector('[data-endpoint]'))).toBe('ssh://bastion.example:22');
	expect(
		Array.from(endpoints[0].querySelectorAll('[data-use]')).map((chip) => compact(chip))
	).toEqual(['office \u00b7 Exit chain \u00b7 Hop 2', 'mirror \u00b7 Exit chain \u00b7 Hop 1']);
	expect(endpoints[0].querySelector('[data-traffic], [data-latency]')).toBeNull();
	const label = endpoints[0].querySelector('[data-endpoint]')!;
	label.dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(target.querySelector('#tooltip')?.textContent).toBe('ssh://xxxxx@bastion.example:22');

	// edge.example: listen-through use and all dials failed.
	const edge = list[3];
	const edgeBlock = edge.querySelector('[data-stats]')!;
	expect(compact(edgeBlock.querySelector('[data-latency] dd'))).toBe('\u2014 / \u2014');
	expect(compact(edgeBlock.querySelector('[data-failures] dd'))).toBe('3 / 3');
	click(button('Expand: edge.example', edge)!);
	const edgeDetails = detailsOf(button('Collapse: edge.example', edge)!);
	expect(compact(edgeDetails.querySelector('[data-use]'))).toBe(
		'db-tunnel \u00b7 Listen through \u00b7 Hop 1'
	);
	expect(edgeDetails.querySelector('[data-endpoint-row] [data-failures]')).toBeNull();
	// Both stay open independently.
	expect(button('Collapse: bastion.example', bastion)!.getAttribute('aria-expanded')).toBe('true');
});

test('host endpoint breakdown follows one-to-many-to-one changes without collapsing', async () => {
	await render('#/hosts');
	const host = target.querySelector('article[data-host="bastion.example"]')!;
	click(button('Expand: bastion.example', host)!);
	const toggle = button('Collapse: bastion.example', host)!;
	const details = detailsOf(toggle);
	expect(details.querySelectorAll('[data-metric]')).toHaveLength(0);

	const urls = snapshot.rules![0].forward![1].urls!;
	const additional = structuredClone(urls[0]);
	additional.url = 'ssh://ops@bastion.example:2222';
	additional.stats.down = 2048;
	urls.push(additional);
	await poll();
	expect(toggle.getAttribute('aria-expanded')).toBe('true');
	expect(compact(host.querySelector('[data-endpoints]'))).toBe('2');
	const endpoints = Array.from(details.querySelectorAll('[data-endpoint-row]'));
	expect(endpoints).toHaveLength(2);
	expect(endpoints.map((endpoint) => compact(endpoint.querySelector('[data-endpoint]')))).toEqual([
		'ssh://bastion.example:22',
		'ssh://bastion.example:2222'
	]);
	expect(
		endpoints.map((endpoint) => compact(endpoint.querySelector('[data-metric="down"]')))
	).toEqual([hostsTotals.bastionDown, '2.0 KB']);
	for (const endpoint of endpoints) {
		expect(endpoint.querySelectorAll('[data-metric]')).toHaveLength(8);
		expect(
			endpoint.querySelectorAll('[data-connections], [data-latency], [data-failures]')
		).toHaveLength(3);
	}

	urls.pop();
	await poll();
	expect(toggle.getAttribute('aria-expanded')).toBe('true');
	expect(compact(host.querySelector('[data-endpoints]'))).toBe('1');
	expect(details.querySelectorAll('[data-endpoint-row]')).toHaveLength(1);
	expect(details.querySelectorAll('[data-stats], [data-metric]')).toHaveLength(0);
	expect(host.querySelectorAll('[data-metric]')).toHaveLength(8);
});

test('a focused host toggle keeps focus when a poll re-sorts its row; focus elsewhere and a removed host are left alone', async () => {
	await render('#/hosts');
	const order = () => rows('main article[data-host]').map((row) => row.dataset.host);
	expect(order()).toEqual(hostsTotals.order);
	const row = rows('main article[data-host]')[2];
	click(button('Expand: bastion-2.example', row)!);
	const toggle = button('Collapse: bastion-2.example', row)!;
	toggle.focus();
	flushSync();
	expect(document.activeElement).toBe(toggle);
	expect(target.querySelector('#tooltip')?.textContent).toBe('Collapse: bastion-2.example');

	// Its endpoint's download total grows past every other host: the poll moves the row (same element) first.
	snapshot.rules![0].forward![1].urls![1].stats.down = 300_000_000;
	await poll();
	expect(order()).toEqual([
		'bastion-2.example',
		'hop-a.example',
		'bastion.example',
		'edge.example'
	]);
	expect(rows('main article[data-host]')[0]).toBe(row);
	expect(button('Collapse: bastion-2.example', row)).toBe(toggle);
	expect(toggle.getAttribute('aria-expanded')).toBe('true');
	expect(document.activeElement).toBe(toggle);
	expect(target.querySelector('#tooltip')?.textContent).toBe('Collapse: bastion-2.example');

	// Focus outside the rows is not touched by a re-sort.
	const nav = target.querySelector<HTMLAnchorElement>('nav a[href="#/hosts"]')!;
	nav.focus();
	snapshot.rules![0].forward![1].urls![1].stats.down = 25_000_000;
	await poll();
	expect(order()).toEqual(hostsTotals.order);
	expect(document.activeElement).toBe(nav);

	// The host's only URL disappears: its row is gone and focus is not sent to the detached button.
	toggle.focus();
	flushSync();
	expect(document.activeElement).toBe(toggle);
	snapshot.rules![0].forward![1].urls!.splice(1, 1);
	await poll();
	expect(order()).toEqual(['hop-a.example', 'bastion.example', 'edge.example']);
	expect(toggle.isConnected).toBe(false);
	expect(document.activeElement).toBe(document.body);
	expect(target.querySelector('#tooltip')).toBeNull();
});

test('#/hosts without any hop URL shows the empty state and never throws on odd hop strings', async () => {
	for (const rule of snapshot.rules!) {
		rule.listen = null;
		rule.forward = null;
	}
	await render('#/hosts');
	expect(target.querySelector('main')?.textContent).toContain('No proxy hosts.');
	snapshot.rules![0].forward = [
		{
			index: 0,
			parent_index: -1,
			stats: snapshot.rules![0].stats,
			urls: [{ url: 'cmd:ssh -W %h:%p jump', stats: snapshot.rules![0].stats }]
		}
	];
	await poll();
	expect(rows('main article[data-host]').map((row) => row.dataset.host)).toEqual([
		'cmd:ssh -W %h:%p jump'
	]);
});

test('#/hosts has the same controls: the search matches host names and endpoint labels, sorting by host name orders alphabetically and the count line appears while filtering', async () => {
	await render('#/hosts');
	expect(hostNames()).toEqual(hostsTotals.order);
	expect(target.querySelector('[data-host-count]')).toBeNull();
	const search = searchBox();
	input(search, 'bastion');
	expect(hostNames()).toEqual(['bastion.example', 'bastion-2.example']);
	expect(compact(target.querySelector('[data-host-count]'))).toBe('2 of 4 hosts');
	// Endpoint labels are searched: only the exit hop is a SOCKS URL.
	input(search, 'socks5');
	expect(hostNames()).toEqual(['hop-a.example']);
	input(search, 'zzz');
	expect(hostNames()).toEqual([]);
	expect(target.querySelector('main')?.textContent).toContain('No matches');
	expect(target.querySelector('main')?.textContent).not.toContain('No proxy hosts.');
	click(button('Clear search'));
	expect(hostNames()).toEqual(hostsTotals.order);
	expect(target.querySelector('[data-host-count]')).toBeNull();

	const sortBy = sortSelect();
	expect(sortBy.value).toBe('traffic');
	expect(Array.from(sortBy.options).map((option) => option.textContent)).toEqual([
		'Traffic',
		'Host',
		'Current rate',
		'Connections',
		'Failures',
		'Latency'
	]);
	const direction = button('Descending')!;
	input(sortBy, 'host');
	expect(hostNames()).toEqual([
		'hop-a.example',
		'edge.example',
		'bastion.example',
		'bastion-2.example'
	]);
	click(direction);
	expect(direction.getAttribute('aria-label')).toBe('Ascending');
	expect(hostNames()).toEqual([
		'bastion-2.example',
		'bastion.example',
		'edge.example',
		'hop-a.example'
	]);
	click(direction);
	input(sortBy, 'dial_failures');
	expect(hostNames()[0]).toBe('edge.example');
	input(sortBy, 'traffic');
	expect(hostNames()).toEqual(hostsTotals.order);
	click(direction);
	expect(hostNames()).toEqual([...hostsTotals.order].reverse());
});
