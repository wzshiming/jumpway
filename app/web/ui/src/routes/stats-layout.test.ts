import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { hostsTotals } from '../../e2e/fixtures/api';
import App from '../App.svelte';
import {
	NOW,
	settle,
	compact,
	click,
	columnsOf,
	METRIC_COLUMNS,
	detailsOf,
	bandOf,
	labels,
	ownMetricsOf,
	FOUR_LABELS,
	OFFICE_METRICS,
	CURL_METRICS,
	pageQueries,
	resetGlobals,
	stubApi
} from '../test/statsHarness';

// The item layout Statistics, Hosts and Connections share: the collapsed summary and what an
// expansion adds.

let target: HTMLElement;
let app: ReturnType<typeof mount> | null = null;

const { button, rows } = pageQueries(() => target);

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
	stubApi();
});

afterEach(() => {
	if (app) unmount(app);
	app = null;
	target?.remove();
	resetGlobals();
});

test('a collapsed rule shows all eight traffic values with connections, latency and failures; expanding adds the chain and its subordinate statistics only', async () => {
	await render('#/stats');
	const office = rows()[0];
	const toggle = button('Expand: office', office)!;
	expect(toggle.getAttribute('aria-expanded')).toBe('false');
	const band = bandOf(office);
	expect(band.getAttribute('role')).toBe('group');
	expect(band.getAttribute('aria-label')).toBe('Traffic');
	expect(labels(band)).toEqual(FOUR_LABELS);
	expect(columnsOf(band)).toEqual(METRIC_COLUMNS);
	expect(ownMetricsOf(office)).toEqual(OFFICE_METRICS);
	expect(compact(office.querySelector('[data-connections] dd'))).toBe('3 / 120');
	expect(office.querySelector('[data-connections] a')?.getAttribute('href')).toBe(
		'#/connections?rule=office'
	);
	expect(compact(office.querySelector('[data-latency] dd'))).toBe('41.2 ms / 38.7 ms');
	expect(compact(office.querySelector('[data-failures] dd'))).toBe('2 / 118');
	// The band is not part of the toggle.
	expect(band.closest('button')).toBeNull();

	click(toggle);
	const details = detailsOf(toggle);
	expect(details.querySelector('ol[aria-label="Chain"]')).not.toBeNull();
	expect(ownMetricsOf(office)).toEqual(OFFICE_METRICS);
	// Every value and count inside the expansion belongs to a hop, one of its URLs or a target.
	const stray = Array.from(
		details.querySelectorAll('[data-metric], [data-connections], [data-latency], [data-failures]')
	).filter((element) => !element.closest('[data-hop-stats], [data-url], [data-target]'));
	expect(stray).toEqual([]);
	expect(details.querySelectorAll('[data-hop-stats] [data-metric]')).toHaveLength(16);
	expect(details.querySelectorAll('[data-target] [data-metric]')).toHaveLength(24);
});

test('a single-endpoint host keeps its statistics only in the collapsed summary', async () => {
	await render('#/hosts');
	const bastion = rows('main article[data-host]')[1];
	expect(compact(bastion.querySelector('[data-endpoints]'))).toBe('1');
	const band = bandOf(bastion);
	expect(labels(band)).toEqual(
		FOUR_LABELS.map((label) => (label === 'peak' ? 'peak (sum)' : label))
	);
	const expected = {
		rate_up: '11.8 KB/s',
		peak_rate_up: '66.6 KB/s',
		up: hostsTotals.bastionUp,
		last_up: '3 s ago',
		rate_down: '785.3 KB/s',
		peak_rate_down: hostsTotals.bastionPeakDown,
		down: hostsTotals.bastionDown,
		last_down: '2 s ago'
	};
	expect(ownMetricsOf(bastion)).toEqual(expected);
	expect(compact(bastion.querySelector('[data-connections] dd'))).toBe(
		hostsTotals.bastionConnections
	);
	expect(compact(bastion.querySelector('[data-latency] dd'))).toBe(
		'18.4 ms / ' + hostsTotals.bastionAvgLatency
	);
	expect(compact(bastion.querySelector('[data-failures] dd'))).toBe('0 / 10');

	const toggle = button('Expand: bastion.example', bastion)!;
	click(toggle);
	const details = detailsOf(toggle);
	expect(ownMetricsOf(bastion)).toEqual(expected);
	expect(details.querySelectorAll('[data-endpoint-row]')).toHaveLength(1);
	expect(details.querySelector('[data-endpoint]')?.textContent?.trim()).toBe(
		'ssh://bastion.example:22'
	);
	expect(details.querySelectorAll('[data-use]').length).toBeGreaterThan(0);
	expect(
		details.querySelectorAll('[data-traffic], [data-connections], [data-latency], [data-failures]')
	).toHaveLength(0);
	expect(bastion.querySelectorAll('[data-metric]')).toHaveLength(8);
});

test('a collapsed connection is the same kind of item as a rule or host at the desktop layout: target, rule, full client address, process, duration and all eight traffic values; its expansion holds the start time and path only', async () => {
	await render('#/connections');
	expect(target.querySelector('main table, main thead')).toBeNull();
	const curl = rows('main [data-connection]')[2];
	expect(curl.tagName).toBe('ARTICLE');
	expect(compact(curl.querySelector('[data-client]'))).toBe('127.0.0.1:18094 curl 4242');
	expect(compact(curl.querySelector('[data-duration]'))).toBe('1 min 30 s');
	expect(ownMetricsOf(curl)).toEqual(CURL_METRICS);
	expect(curl.querySelector('[data-connections], [data-latency], [data-failures]')).toBeNull();

	const toggle = button('Expand: example.com:443', curl)!;
	click(toggle);
	const details = detailsOf(toggle);
	expect(details.querySelectorAll('[data-metric], [data-traffic]')).toHaveLength(0);
	expect(labels(details)).toEqual(['Started', 'Path']);
	expect(details.textContent).not.toContain('18094');
	expect(ownMetricsOf(curl)).toEqual(CURL_METRICS);
});
