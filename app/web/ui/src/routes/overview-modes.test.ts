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
		['transparent-proxy', 'Transparent proxy', 'true', 'starting']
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
	expect(sidebarModes()).toEqual(['System proxy office', 'Transparent proxy office']);
	// What a press does, said before it is pressed.
	expect(tip(toggle('office', 'system-proxy'))).toBe('System proxy: On. Click to turn it off.');
	expect(tip(toggle('office', 'transparent-proxy'))).toBe(
		'Transparent proxy: Starting. Click to turn it off.'
	);
});

test('pressing a mode on another rule moves it there through JumpWay; pressed again it turns off', async () => {
	enableLab();
	await render();
	expect(toggles('lab').map(([mode, , pressed]) => [mode, pressed])).toEqual([
		['system-proxy', 'false'],
		['transparent-proxy', 'false']
	]);
	expect(tip(toggle('lab', 'transparent-proxy'))).toBe(
		'Turn on Transparent proxy through this rule'
	);
	await press('lab', 'transparent-proxy');
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/modes/transparent-proxy', body: { rule: 'lab' } }
	]);
	expect(toggle('lab', 'transparent-proxy').getAttribute('aria-pressed')).toBe('true');
	expect(toggle('lab', 'transparent-proxy').dataset.state).toBe('starting');
	expect(toggle('office', 'transparent-proxy').getAttribute('aria-pressed')).toBe('false');

	// Once up, what each entry runs on is in its tooltip, as in the tray's entry.
	runtime.rules![3] = { ...runtime.rules![3], tun: 'utun5', tproxy: 'iptables' };
	await vi.advanceTimersByTimeAsync(5_000);
	flushSync();
	expect(toggle('lab', 'transparent-proxy').dataset.state).toBe('on');
	expect(tip(toggle('lab', 'transparent-proxy'))).toBe(
		'Transparent proxy: On \u00b7 utun5 + iptables. Click to turn it off.'
	);
	expect(sidebarModes()).toEqual([
		'System proxy office',
		'Transparent proxy lab (utun5 + iptables)'
	]);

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
	fail.set(
		'PUT /apis/configs/modes/transparent-proxy',
		'mode "transparent-proxy" cannot run from rule "lab"'
	);
	let release!: () => void;
	delay.set(
		'PUT /apis/configs/modes/transparent-proxy',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	await render();
	click(toggle('lab', 'transparent-proxy'));
	expect(toggle('lab', 'transparent-proxy').getAttribute('aria-pressed')).toBe('true');
	expect(toggle('lab', 'transparent-proxy').disabled).toBe(true);
	expect(toggle('office', 'transparent-proxy').disabled).toBe(true);
	expect(toggle('office', 'system-proxy').disabled).toBe(false);
	release();
	await settle();
	flushSync();
	expect(toastTexts('alert')).toEqual([
		'Could not switch Transparent proxy: mode "transparent-proxy" cannot run from rule "lab"'
	]);
	expect(toggle('lab', 'transparent-proxy').getAttribute('aria-pressed')).toBe('false');
	expect(toggle('lab', 'transparent-proxy').disabled).toBe(false);
	expect(toggle('office', 'transparent-proxy').getAttribute('aria-pressed')).toBe('true');
});

test('a capture whose rule failed shows as failed on its toggle, the card telling why', async () => {
	runtime.rules![0] = {
		...runtime.rules![0],
		error: 'TPROXY denied; re-select it in the Transparent Proxy menu or reload config to retry'
	};
	await render();
	expect(toggle('office', 'transparent-proxy').dataset.state).toBe('failed');
	expect(
		toggle('office', 'transparent-proxy').querySelector('[data-mode-dot]')!.classList
	).toContain('bg-danger');
	expect(compact(card('office').querySelector('p.text-danger'))).toBe(
		'TPROXY denied; re-select it in the Transparent Proxy menu or reload config to retry'
	);
	expect(tip(toggle('office', 'transparent-proxy'))).toBe(
		'Transparent proxy: Not running. Click to turn it off.'
	);
});

test('the modes JumpWay does not offer here are left out, and none without modes', async () => {
	runtime.modes!.transparent_proxy.supported = false;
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
