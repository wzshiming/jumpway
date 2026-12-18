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

// The kill switch in the sidebar, beside the modes: [label, state].
const killSwitchRow = () => target.querySelector<HTMLElement>('aside [data-kill-switch]');
const killSwitchToggle = () => killSwitchRow()!.querySelector<HTMLInputElement>('[role="switch"]')!;
const killSwitchShown = () => {
	const state = killSwitchRow()!.querySelector<HTMLElement>('[data-state]')!;
	return [compact(state), state.dataset.state];
};

test('the sidebar switches the kill switch as the tray does, and tells when it blocks', async () => {
	runtime.kill_switch = { supported: true, enabled: false };
	await render();
	expect(compact(killSwitchRow()!.querySelector('label'))).toBe('Kill switch');
	expect(killSwitchShown()).toEqual(['Off', 'off']);
	expect(killSwitchToggle().checked).toBe(false);

	click(killSwitchToggle());
	await settle();
	flushSync();
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/kill-switch', body: { enabled: true } }
	]);
	expect(killSwitchToggle().checked).toBe(true);
	expect(killSwitchShown()).toEqual(['On', 'on']);

	// While TPROXY is not up, the packet filter blocks what it would capture.
	runtime.kill_switch = { ...runtime.kill_switch, blocking: true };
	await vi.advanceTimersByTimeAsync(5_000);
	flushSync();
	expect(killSwitchShown()).toEqual(['Blocking', 'blocking']);

	// One that cannot block says why, masking proxy credentials.
	runtime.kill_switch = {
		supported: true,
		enabled: true,
		error: 'start the packet filter: socks5://user:secret@host:1080 denied'
	};
	await vi.advanceTimersByTimeAsync(5_000);
	flushSync();
	expect(killSwitchShown()).toEqual(['Cannot block', 'failed']);
	const why = compact(target.querySelector('aside [data-kill-switch-error]'));
	expect(why).toContain('denied');
	expect(why).not.toContain('secret');

	click(killSwitchToggle());
	await settle();
	flushSync();
	expect(writes().at(-1)).toEqual({
		method: 'PUT',
		url: '/apis/configs/kill-switch',
		body: { enabled: false }
	});
	expect(killSwitchToggle().checked).toBe(false);
	expect(target.querySelector('aside [data-kill-switch-error]')).toBeNull();
});

test('a kill switch JumpWay refuses to switch is told and springs back', async () => {
	runtime.kill_switch = { supported: true, enabled: false };
	fail.set('PUT /apis/configs/kill-switch', 'the kill switch is not offered here');
	let release!: () => void;
	delay.set(
		'PUT /apis/configs/kill-switch',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	await render();
	click(killSwitchToggle());
	// It waits on the stored setting while the switch is saved.
	expect(killSwitchToggle().checked).toBe(false);
	expect(killSwitchToggle().disabled).toBe(true);
	expect(killSwitchToggle().getAttribute('aria-busy')).toBe('true');
	release();
	await settle();
	flushSync();
	expect(toastTexts('alert')).toEqual([
		'Could not switch the kill switch: the kill switch is not offered here'
	]);
	expect(killSwitchToggle().checked).toBe(false);
	expect(killSwitchToggle().disabled).toBe(false);
});

test('no kill switch where JumpWay does not offer it, nor from one that does not tell it', async () => {
	runtime.kill_switch = { supported: false, enabled: false };
	await render();
	expect(killSwitchRow()).toBeNull();
	unmount(app!);
	app = null;
	target.remove();

	delete runtime.kill_switch;
	await render();
	expect(killSwitchRow()).toBeNull();
});
