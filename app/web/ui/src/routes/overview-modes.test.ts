import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { rulesFixture, snapshotFixture, statusFixture } from '../../e2e/fixtures/api';
import App from '../App.svelte';
import { toasts } from '../lib/toast.svelte';
import { trend } from '../lib/trend.svelte';
import type { Rule, Snapshot, Status } from '../lib/types';
import {
	type Call,
	compact,
	overviewQueries,
	settle,
	stubOverviewApi
} from '../test/overviewHarness';

// The proxy modes on the overview and in the sidebar: what the tray shows and switches, the same.

let target: HTMLElement;
let app: ReturnType<typeof mount> | null = null;
let rules: Rule[];
let runtime: Status;
let snapshot: Snapshot;
let calls: Call[];
let fail: Map<string, string>;

function stubApi() {
	rules = structuredClone(rulesFixture);
	runtime = structuredClone(statusFixture);
	runtime.modes = {
		system_proxy: { supported: true, rule: 'office', rules: ['office', 'lab'] },
		tun: { supported: true, rules: ['office', 'mirror', 'lab'] },
		tproxy: { supported: true, rule: 'lab', rules: ['office', 'mirror', 'lab'] }
	};
	snapshot = structuredClone(snapshotFixture);
	calls = [];
	fail = new Map();
	stubOverviewApi(() => ({
		rules,
		runtime,
		snapshot,
		calls,
		fail,
		delay: new Map(),
		lost: new Set()
	}));
}

const { toastTexts } = overviewQueries(() => target);
const panel = () => target.querySelector<HTMLElement>('main [data-modes]');
const mode = (name: string) => panel()!.querySelector<HTMLElement>(`[data-mode="${name}"]`)!;
const select = (name: string) => mode(name).querySelector('select')!;
const state = (name: string) => [
	mode(name).dataset.state,
	compact(mode(name).querySelector('[data-mode-state]'))
];
const sidebarModes = () =>
	Array.from(target.querySelectorAll('aside [data-runtime-modes] > div')).map(compact);

async function choose(name: string, rule: string) {
	const element = select(name);
	element.value = rule;
	element.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	await settle();
	flushSync();
}

async function render(path = '/') {
	history.replaceState(null, '', path);
	target = document.body.appendChild(document.createElement('div'));
	app = mount(App, { target });
	flushSync();
	await settle();
	flushSync();
}

beforeEach(() => {
	vi.useFakeTimers();
	stubApi();
});

afterEach(() => {
	if (app) unmount(app);
	app = null;
	target?.remove();
	toasts.clear();
	trend.reset();
	vi.useRealTimers();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
	localStorage.clear();
	document.documentElement.lang = 'en';
	document.body.innerHTML = '';
});

test('each mode shows the rule it runs from and how it is doing, here and in the sidebar', async () => {
	await render();
	expect(
		Array.from(panel()!.querySelectorAll('[data-mode]')).map((element) =>
			element.getAttribute('data-mode')
		)
	).toEqual(['system-proxy', 'tun', 'tproxy']);
	expect([select('system-proxy').value, select('tun').value, select('tproxy').value]).toEqual([
		'office',
		'',
		'lab'
	]);
	expect(Array.from(select('system-proxy').options).map((option) => option.textContent)).toEqual([
		'Off',
		'office',
		'lab'
	]);
	expect(state('system-proxy')).toEqual(['on', 'On 127.0.0.1:18097']);
	expect(state('tun')).toEqual(['off', 'Off']);
	// Selected, but the packet filter does not run yet.
	expect(state('tproxy')).toEqual(['starting', 'Starting']);
	expect(sidebarModes()).toEqual(['System proxy office', 'TUN Off', 'TPROXY lab']);
});

test('switching a mode goes through JumpWay, which turns the other capture off', async () => {
	await render();
	await choose('tun', 'office');
	expect(calls.filter((call) => call.method === 'PUT')).toEqual([
		{ method: 'PUT', url: '/apis/configs/modes/tun', body: { rule: 'office' } }
	]);
	expect([select('tun').value, select('tproxy').value]).toEqual(['office', '']);
	expect(state('tun')).toEqual(['starting', 'Starting']);

	// Once up, the TUN names its interface, as the tray's entry does.
	runtime.rules![0] = { ...runtime.rules![0], tun: 'utun5' };
	await vi.advanceTimersByTimeAsync(5_000);
	flushSync();
	expect(state('tun')).toEqual(['on', 'On utun5']);
	expect(sidebarModes()).toEqual(['System proxy office', 'TUN office (utun5)', 'TPROXY Off']);

	await choose('system-proxy', '');
	expect(calls.at(-2)).toEqual({
		method: 'PUT',
		url: '/apis/configs/modes/system-proxy',
		body: { rule: '' }
	});
	expect(state('system-proxy')).toEqual(['off', 'Off']);
});

test('a switch JumpWay refuses is told, and the mode keeps what JumpWay runs', async () => {
	fail.set(
		'PUT /apis/configs/modes/system-proxy',
		'mode "system-proxy" cannot run from rule "lab"'
	);
	await render();
	await choose('system-proxy', 'lab');
	expect(toastTexts('alert')).toEqual([
		'Could not switch System proxy: mode "system-proxy" cannot run from rule "lab"'
	]);
	expect(select('system-proxy').value).toBe('office');
	expect(select('system-proxy').disabled).toBe(false);
});

test('a capture whose rule failed tells why', async () => {
	runtime.modes!.tun.rule = 'lab';
	runtime.modes!.tproxy.rule = undefined;
	runtime.rules![3] = {
		...runtime.rules![3],
		error: 'TUN denied; re-select it in the TUN menu or reload config to retry'
	};
	await render();
	expect(mode('tun').dataset.state).toBe('failed');
	expect(compact(mode('tun').querySelector('[data-mode-error]'))).toBe(
		'TUN denied; re-select it in the TUN menu or reload config to retry'
	);
});

test('the modes JumpWay does not offer here are left out, and none without modes', async () => {
	runtime.modes!.tun.supported = false;
	runtime.modes!.tproxy.supported = false;
	await render();
	expect(
		Array.from(panel()!.querySelectorAll('[data-mode]')).map((element) =>
			element.getAttribute('data-mode')
		)
	).toEqual(['system-proxy']);
	expect(sidebarModes()).toEqual(['System proxy office']);
	unmount(app!);
	app = null;
	target.remove();

	delete runtime.modes;
	await render();
	expect(panel()).toBeNull();
	expect(target.querySelector('aside [data-runtime-modes]')).toBeNull();
});
