import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import App from '../App.svelte';
import { stats } from '../lib/stats.svelte';
import { toasts } from '../lib/toast.svelte';
import type { Snapshot } from '../lib/types';
import {
	type Call,
	NOW,
	settle,
	poll,
	compact,
	click,
	traffic,
	detailsOf,
	bandOf,
	pageQueries,
	resetGlobals,
	stubApi
} from '../test/statsHarness';

// Reset, failing polls and when the snapshot poller runs.

let target: HTMLElement;
let app: ReturnType<typeof mount> | null = null;
let calls: Call[];
let snapshot: Snapshot;
let fail: Map<string, string>;
let down: Set<string>;

const { button, confirmDialog, rows } = pageQueries(() => target);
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
	({ calls, snapshot, fail, down } = stubApi());
});

afterEach(() => {
	if (app) unmount(app);
	app = null;
	target?.remove();
	resetGlobals();
});

test('reset asks first, DELETEs /apis/stats, toasts and re-reads the snapshot', async () => {
	await render('#/stats');
	const office = rows()[0];
	click(button('Expand: office', office)!);
	const details = detailsOf(button('Collapse: office', office)!);
	const band = bandOf(office);
	expect(traffic(band)[2]).toBe('5.0 MB');
	click(button('Reset statistics'));
	await settle();
	const dialog = confirmDialog()!;
	expect(dialog.textContent).toContain('Reset statistics for all rules?');
	click(dialog.querySelectorAll('button')[0]);
	await settle();
	expect(requested('DELETE /apis/stats')).toBe(0);

	click(button('Reset statistics'));
	await settle();
	snapshot.rules![0].stats.up = 0;
	click(button('Confirm', confirmDialog()!));
	await settle();
	expect(requested('DELETE /apis/stats')).toBe(1);
	expect(requested('GET /apis/stats')).toBe(2);
	expect(toasts.list.map((toast) => [toast.kind, toast.message])).toEqual([
		['success', 'Statistics reset.']
	]);
	// The expansion survives the re-read; the band shows the zeroed counter without reopening.
	expect(detailsOf(button('Collapse: office', office)!)).toBe(details);
	expect(bandOf(office)).toBe(band);
	expect(traffic(band)[2]).toBe('0 B');

	fail.set('DELETE /apis/stats', 'stats: locked');
	click(button('Reset statistics'));
	await settle();
	click(button('Confirm', confirmDialog()!));
	await settle();
	expect(toasts.list.map((toast) => toast.kind)).toEqual(['success', 'error']);
	expect(toasts.list[1].message).toBe('stats: locked');
});

test('a failing poll keeps the last snapshot on screen behind a retry banner; the config error is redacted', async () => {
	await render('#/stats');
	expect(rows()).toHaveLength(4);
	down.add('GET /apis/stats');
	await poll();
	const banner = target.querySelector('main [role="alert"]')!;
	expect(banner.textContent).toContain('Cannot reach JumpWay.');
	expect(rows()).toHaveLength(4);
	expect(compact(rows()[0].querySelector('[data-metric="rate_up"]'))).toBe('12.0 KB/s');
	down.clear();
	click(banner.querySelector('button')!);
	await settle();
	expect(target.querySelector('main [role="alert"]')).toBeNull();

	if (app) unmount(app);
	app = null;
	target.remove();
	fail.set(
		'GET /apis/configs/rules',
		'rules[0].forward.way[0]: invalid proxy URL "socks5://demo:secret@bad:port": parse error'
	);
	await render('#/stats');
	const configBanner = target.querySelector('main [role="alert"]')!;
	expect(configBanner.textContent).toContain('socks5://xxxxx@bad:port');
	expect(target.innerHTML).not.toContain('demo:secret');
	// The snapshot alone still lists the rules it knows.
	expect(rows().map((row) => row.dataset.rule)).toEqual(['office', 'mirror', 'db-tunnel']);
	fail.clear();
	click(configBanner.querySelector('button')!);
	await settle();
	expect(target.querySelector('main [role="alert"]')).toBeNull();
	expect(rows()).toHaveLength(4);
});

test('stats polling runs only while a stats page is mounted and visible', async () => {
	await render('#/stats');
	expect(requested('GET /apis/stats')).toBe(1);
	await poll();
	expect(requested('GET /apis/stats')).toBe(2);
	click(target.querySelector('nav a[href="#/settings/web-ui"]')!);
	await settle();
	expect(stats.active).toBe(false);
	await poll();
	await poll();
	expect(requested('GET /apis/stats')).toBe(2);
	click(target.querySelector('nav a[href="#/hosts"]')!);
	await settle();
	expect(stats.active).toBe(true);
	expect(requested('GET /apis/stats')).toBe(3);
	expect(target.querySelector('h1')?.textContent).toBe('Proxy Servers');
});
