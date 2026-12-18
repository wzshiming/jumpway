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
// A card's mode toggles: [mode, pressed, state, text].
const chips = (name: string) =>
	Array.from(card(name).querySelectorAll<HTMLElement>('[data-rule-modes] button[data-mode]')).map(
		(chip) => [
			chip.dataset.mode,
			chip.getAttribute('aria-pressed'),
			chip.dataset.state,
			compact(chip)
		]
	);
const chip = (name: string, mode: string) =>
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
	click(chip(name, mode));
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

test('a rule card toggles the modes it can carry, pressed where they run; the sidebar sums them up', async () => {
	await render();
	expect(chips('office')).toEqual([
		['system-proxy', 'true', 'on', 'System proxy'],
		['tun', 'false', 'off', 'TUN'],
		['tproxy', 'false', 'off', 'TPROXY']
	]);
	// Selected, but the packet filter does not run yet.
	expect(chips('mirror')).toEqual([
		['tun', 'false', 'off', 'TUN'],
		['tproxy', 'true', 'starting', 'TPROXY']
	]);
	// A remote rule and a disabled one carry none.
	expect(card('db-tunnel').querySelector('[data-rule-modes]')).toBeNull();
	expect(card('lab').querySelector('[data-rule-modes]')).toBeNull();
	expect(sidebarModes()).toEqual(['System proxy office', 'TUN Off', 'TPROXY mirror']);
	expect(chip('office', 'system-proxy').closest('[role="group"]')?.getAttribute('aria-label')).toBe(
		'Proxy modes'
	);
	// What a press does, said before it is pressed.
	expect(tip(chip('office', 'system-proxy'))).toBe('System proxy: On. Click to turn it off.');
	expect(tip(chip('office', 'tun'))).toBe('Turn on TUN through this rule, turning TPROXY off');
	expect(tip(chip('mirror', 'tproxy'))).toBe('TPROXY: Starting. Click to turn it off.');
	// The row explains the modes, then each one it offers.
	const help = tip(card('mirror').querySelector<HTMLElement>('[data-rule-modes] [data-help]')!);
	expect(help).toMatch(/^Proxy modes: send this machine's own traffic through this rule/);
	expect(help).toContain(' TUN: a virtual network interface');
	expect(help).toContain(' TPROXY: the system packet filter');
	expect(help).not.toContain('System proxy:');
});

test('pressing a mode on another rule moves it there through JumpWay, which turns the other capture off', async () => {
	await render();
	await press('office', 'tun');
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/modes/tun', body: { rule: 'office' } }
	]);
	expect(chips('office').map(([mode, pressed, state]) => [mode, pressed, state])).toEqual([
		['system-proxy', 'true', 'on'],
		['tun', 'true', 'starting'],
		['tproxy', 'false', 'off']
	]);
	expect(chip('mirror', 'tproxy').getAttribute('aria-pressed')).toBe('false');

	// Once up, the TUN names its interface on the toggle, as the tray's entry does.
	runtime.rules![0] = { ...runtime.rules![0], tun: 'utun5' };
	await vi.advanceTimersByTimeAsync(5_000);
	flushSync();
	expect(chips('office')[1]).toEqual(['tun', 'true', 'on', 'TUN utun5']);
	expect(sidebarModes()).toEqual(['System proxy office', 'TUN office (utun5)', 'TPROXY Off']);

	// Pressed again, it turns off.
	await press('office', 'system-proxy');
	expect(writes().at(-1)).toEqual({
		method: 'PUT',
		url: '/apis/configs/modes/system-proxy',
		body: { rule: '' }
	});
	expect(chips('office')[0]).toEqual(['system-proxy', 'false', 'off', 'System proxy']);
	expect(tip(chip('office', 'system-proxy'))).toBe('Turn on System proxy through this rule');
});

test('a toggle waits while its mode is switched, and one JumpWay refuses is told and springs back', async () => {
	fail.set('PUT /apis/configs/modes/tun', 'mode "tun" cannot run from rule "mirror"');
	let release!: () => void;
	delay.set(
		'PUT /apis/configs/modes/tun',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	await render();
	click(chip('mirror', 'tun'));
	expect(chip('mirror', 'tun').getAttribute('aria-pressed')).toBe('true');
	expect(chip('mirror', 'tun').disabled).toBe(true);
	expect(chip('office', 'tun').disabled).toBe(true);
	expect(chip('office', 'system-proxy').disabled).toBe(false);
	release();
	await settle();
	flushSync();
	expect(toastTexts('alert')).toEqual([
		'Could not switch TUN: mode "tun" cannot run from rule "mirror"'
	]);
	expect(chip('mirror', 'tun').getAttribute('aria-pressed')).toBe('false');
	expect(chip('mirror', 'tun').disabled).toBe(false);
	expect(chip('mirror', 'tproxy').getAttribute('aria-pressed')).toBe('true');
});

test('a capture whose rule failed shows as failed on its toggle, the card telling why', async () => {
	runtime.modes!.tun.rule = 'office';
	runtime.modes!.tproxy.rule = undefined;
	runtime.rules![0] = {
		...runtime.rules![0],
		error: 'TUN denied; re-select it in the TUN menu or reload config to retry'
	};
	await render();
	expect(chips('office')[1]).toEqual(['tun', 'true', 'failed', 'TUN']);
	expect(compact(card('office').querySelector('p.text-danger'))).toBe(
		'TUN denied; re-select it in the TUN menu or reload config to retry'
	);
	expect(tip(chip('office', 'tun'))).toBe('TUN: Not running. Click to turn it off.');
});

test('the modes JumpWay does not offer here are left out, and none without modes', async () => {
	runtime.modes!.tun.supported = false;
	runtime.modes!.tproxy.supported = false;
	await render();
	expect(chips('office').map(([mode]) => mode)).toEqual(['system-proxy']);
	expect(card('mirror').querySelector('[data-rule-modes]')).toBeNull();
	expect(sidebarModes()).toEqual(['System proxy office']);
	unmount(app!);
	app = null;
	target.remove();

	delete runtime.modes;
	await render();
	expect(target.querySelector('main [data-rule-modes]')).toBeNull();
	expect(target.querySelector('aside [data-runtime-modes]')).toBeNull();
});
