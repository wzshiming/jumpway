import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { modesFixture, rulesFixture, snapshotFixture, statusFixture } from '../../e2e/fixtures/api';
import App from '../App.svelte';
import { toasts } from '../lib/toast.svelte';
import { trend } from '../lib/trend.svelte';
import type { Rule, Snapshot, Status } from '../lib/types';
import {
	type Call,
	click,
	compact,
	overviewQueries,
	settle,
	stubOverviewApi
} from '../test/overviewHarness';

// The proxy modes on the rule cards and in the sidebar: what the tray shows and switches, the same.

let target: HTMLElement;
let app: ReturnType<typeof mount> | null = null;
let rules: Rule[];
let runtime: Status;
let snapshot: Snapshot;
let calls: Call[];
let fail: Map<string, string>;
let delay: Map<string, Promise<void>>;

function stubApi() {
	rules = structuredClone(rulesFixture);
	runtime = structuredClone(statusFixture);
	runtime.modes = structuredClone(modesFixture);
	snapshot = structuredClone(snapshotFixture);
	calls = [];
	fail = new Map();
	delay = new Map();
	stubOverviewApi(() => ({
		rules,
		runtime,
		snapshot,
		calls,
		fail,
		delay,
		lost: new Set()
	}));
}

const { toastTexts, card, tooltipText } = overviewQueries(() => target);
// A card's mode toggles: [mode, label, pressed, state].
const toggles = (name: string) =>
	Array.from(card(name).querySelectorAll<HTMLElement>('[data-rule-modes] button[data-mode]')).map(
		(toggle) => [
			toggle.dataset.mode,
			toggle.getAttribute('aria-label'),
			toggle.getAttribute('aria-pressed'),
			toggle.dataset.state
		]
	);
const toggle = (name: string, mode: string) =>
	card(name).querySelector<HTMLButtonElement>(`[data-rule-modes] button[data-mode="${mode}"]`)!;
const tip = (element: HTMLElement) => {
	element.dispatchEvent(new Event('pointerenter'));
	flushSync();
	return tooltipText();
};
const sidebarModes = () =>
	Array.from(target.querySelectorAll('aside [data-runtime-modes] > div')).map(compact);
const writes = () => calls.filter((call) => call.method === 'PUT');

async function press(name: string, mode: string) {
	click(toggle(name, mode));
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

// lab, enabled: a second proxy rule on this machine for the modes to move to.
function enableLab() {
	rules[3] = { ...rules[3], disabled: false };
	runtime.rules![3] = { ...runtime.rules![3], running: true };
	for (const mode of Object.values(runtime.modes!)) mode.rules = ['office', 'lab'];
}

test('a proxy rule’s card toggles its modes in its footer, pressed where they run; the sidebar sums them up', async () => {
	await render();
	expect(toggles('office')).toEqual([
		['system-proxy', 'System proxy', 'true', 'on'],
		['tun', 'TUN', 'false', 'off'],
		['tproxy', 'TPROXY', 'true', 'starting']
	]);
	// Port forwards are no proxies; a remote rule and a disabled one run none either.
	for (const name of ['mirror', 'db-tunnel', 'lab']) {
		expect(card(name).querySelector('[data-rule-modes]'), name).toBeNull();
	}
	// Before the rule's own actions, a divider between.
	const group = card('office').querySelector('footer [role="group"][data-rule-modes]')!;
	expect(group.getAttribute('aria-label')).toBe('Proxy modes');
	expect(group.nextElementSibling?.getAttribute('aria-hidden')).toBe('true');
	expect(group.nextElementSibling?.nextElementSibling?.getAttribute('aria-label')).toBe('Edit');
	// A pressed toggle's dot tells how its mode runs.
	expect(
		Array.from(group.querySelectorAll('[data-mode-dot]')).map((dot) =>
			dot.classList.contains('bg-running')
				? 'on'
				: dot.classList.contains('bg-warning')
					? 'starting'
					: '?'
		)
	).toEqual(['on', 'starting']);
	expect(sidebarModes()).toEqual(['System proxy office', 'TUN Off', 'TPROXY office']);
	// What a press does, said before it is pressed.
	expect(tip(toggle('office', 'system-proxy'))).toBe('System proxy: On. Click to turn it off.');
	expect(tip(toggle('office', 'tun'))).toBe('Turn on TUN through this rule, turning TPROXY off');
	expect(tip(toggle('office', 'tproxy'))).toBe('TPROXY: Starting. Click to turn it off.');
});

test('pressing a mode on another rule moves it there through JumpWay, which turns the other capture off; pressed again it turns off', async () => {
	enableLab();
	await render();
	expect(toggles('lab').map(([mode, , pressed]) => [mode, pressed])).toEqual([
		['system-proxy', 'false'],
		['tun', 'false'],
		['tproxy', 'false']
	]);
	await press('lab', 'tun');
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/modes/tun', body: { rule: 'lab' } }
	]);
	expect(toggle('lab', 'tun').getAttribute('aria-pressed')).toBe('true');
	expect(toggle('lab', 'tun').dataset.state).toBe('starting');
	expect(toggle('office', 'tproxy').getAttribute('aria-pressed')).toBe('false');

	// Once up, the TUN's interface is in its tooltip, as in the tray's entry.
	runtime.rules![3] = { ...runtime.rules![3], tun: 'utun5' };
	await vi.advanceTimersByTimeAsync(5_000);
	flushSync();
	expect(toggle('lab', 'tun').dataset.state).toBe('on');
	expect(tip(toggle('lab', 'tun'))).toBe('TUN: On \u00b7 utun5. Click to turn it off.');
	expect(sidebarModes()).toEqual(['System proxy office', 'TUN lab (utun5)', 'TPROXY Off']);

	await press('office', 'system-proxy');
	expect(writes().at(-1)).toEqual({
		method: 'PUT',
		url: '/apis/configs/modes/system-proxy',
		body: { rule: '' }
	});
	expect(toggle('office', 'system-proxy').getAttribute('aria-pressed')).toBe('false');
	expect(toggle('office', 'system-proxy').querySelector('[data-mode-dot]')).toBeNull();
	expect(tip(toggle('office', 'system-proxy'))).toBe('Turn on System proxy through this rule');
});

test('a toggle waits while its mode is switched, and one JumpWay refuses is told and springs back', async () => {
	enableLab();
	fail.set('PUT /apis/configs/modes/tun', 'mode "tun" cannot run from rule "lab"');
	let release!: () => void;
	delay.set(
		'PUT /apis/configs/modes/tun',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	await render();
	click(toggle('lab', 'tun'));
	expect(toggle('lab', 'tun').getAttribute('aria-pressed')).toBe('true');
	expect(toggle('lab', 'tun').disabled).toBe(true);
	expect(toggle('office', 'tun').disabled).toBe(true);
	expect(toggle('office', 'system-proxy').disabled).toBe(false);
	release();
	await settle();
	flushSync();
	expect(toastTexts('alert')).toEqual([
		'Could not switch TUN: mode "tun" cannot run from rule "lab"'
	]);
	expect(toggle('lab', 'tun').getAttribute('aria-pressed')).toBe('false');
	expect(toggle('lab', 'tun').disabled).toBe(false);
	expect(toggle('office', 'tproxy').getAttribute('aria-pressed')).toBe('true');
});

test('a capture whose rule failed shows as failed on its toggle, the card telling why', async () => {
	runtime.rules![0] = {
		...runtime.rules![0],
		error: 'TPROXY denied; re-select it in the TPROXY menu or reload config to retry'
	};
	await render();
	expect(toggle('office', 'tproxy').dataset.state).toBe('failed');
	expect(toggle('office', 'tproxy').querySelector('[data-mode-dot]')!.classList).toContain(
		'bg-danger'
	);
	expect(compact(card('office').querySelector('p.text-danger'))).toBe(
		'TPROXY denied; re-select it in the TPROXY menu or reload config to retry'
	);
	expect(tip(toggle('office', 'tproxy'))).toBe('TPROXY: Not running. Click to turn it off.');
});

test('the modes JumpWay does not offer here are left out, and none without modes', async () => {
	runtime.modes!.tun.supported = false;
	runtime.modes!.tproxy.supported = false;
	await render();
	expect(toggles('office').map(([mode]) => mode)).toEqual(['system-proxy']);
	expect(sidebarModes()).toEqual(['System proxy office']);
	unmount(app!);
	app = null;
	target.remove();

	delete runtime.modes;
	await render();
	expect(target.querySelector('main [data-rule-modes]')).toBeNull();
	expect(target.querySelector('aside [data-runtime-modes]')).toBeNull();
});

// The fuse of the entry that is on, read-only in the sidebar beside the modes.
const fuseRow = () => target.querySelector<HTMLElement>('aside [data-fuse]');
// [label, state] as it shows.
const fuseShown = () => {
	const state = fuseRow()!.querySelector<HTMLElement>('[data-state]')!;
	return [compact(state), state.dataset.state];
};
const pollStatus = async () => {
	await vi.advanceTimersByTimeAsync(5_000);
	flushSync();
};

test('the sidebar tells what the fuse of the entry that is on does', async () => {
	runtime.fuse = { block: { supported: true } };
	runtime.modes!.tproxy.fuse = { block: true };
	await render();
	expect(compact(fuseRow()!.querySelector('span'))).toBe('Fuse');
	expect(fuseShown()).toEqual(['On', 'on']);
	// No switch here: the TUN and TPROXY settings turn it on.
	expect(fuseRow()!.querySelector('input, select')).toBeNull();

	// While TPROXY is not up, its fuse blocks what it would capture.
	runtime.fuse = { block: { supported: true, blocking: true } };
	await pollStatus();
	expect(fuseShown()).toEqual(['Blocking', 'blocking']);

	// One that cannot block says why, masking proxy credentials.
	runtime.fuse = {
		block: {
			supported: true,
			error: 'start the packet filter: socks5://user:secret@host:1080 denied'
		}
	};
	await pollStatus();
	expect(fuseShown()).toEqual(['Cannot block', 'failed']);
	const why = compact(target.querySelector('aside [data-fuse-error]'));
	expect(why).toContain('denied');
	expect(why).not.toContain('secret');

	// With TPROXY off, its fuse does nothing; that of TUN, which is off, neither.
	runtime.modes!.tproxy = { ...runtime.modes!.tproxy, rule: undefined };
	runtime.modes!.tun.fuse = { block: true };
	runtime.fuse = { block: { supported: true } };
	await pollStatus();
	expect(fuseRow()).toBeNull();
	expect(target.querySelector('aside [data-fuse-error]')).toBeNull();
	expect(writes()).toEqual([]);
});

test('no fuse in the sidebar while the entry that is on leaves it off, nor where JumpWay does not offer it', async () => {
	runtime.fuse = { block: { supported: true } };
	runtime.modes!.tun.fuse = { block: true };
	await render();
	expect(fuseRow()).toBeNull();
	unmount(app!);
	app = null;
	target.remove();

	runtime.modes!.tproxy.fuse = { block: true };
	runtime.fuse = { block: { supported: false } };
	await render();
	expect(fuseRow()).toBeNull();
	unmount(app!);
	app = null;
	target.remove();

	delete runtime.fuse;
	await render();
	expect(fuseRow()).toBeNull();
});
